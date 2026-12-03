package services

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"api_MID/models"
)

// Auditoria guarda la bitacora de lo que hace cada usuario en
// soporte.auditoria (tabla de solo insercion). Sirve de prueba ante un
// reclamo o una demanda: quien hizo que, cuando, desde que IP y navegador.
//
// Las filas de cada peticion se escriben en segundo plano para no frenar la
// respuesta; las aceptaciones de documentos legales se escriben en linea
// (Guardar), porque esa prueba no se puede perder.
type Auditoria struct {
	soporte *ClienteUpstream
	cuentas *Cuentas
	cola    chan EventoAuditoria
}

// EventoAuditoria es la fila tal como la espera Soporte_API (PascalCase).
type EventoAuditoria struct {
	IdUsuarios    *int
	Accion        string
	Metodo        string
	Ruta          string
	Estado        int
	Ip            string
	AgenteUsuario string
	Dispositivo   string
	PeticionId    string
	Detalle       string
}

type filaAuditoria struct {
	EventoAuditoria
	Id       int64
	CreadoEn string
}

// Acciones de la bitacora.
const (
	AccionPeticion        = "peticion"
	AccionAceptacionLegal = "aceptacion_legal"
)

// DocumentosLegales son los documentos que un usuario puede aceptar. La
// version la manda el front, que es quien muestra el texto.
var DocumentosLegales = map[string]bool{
	"terminos_usuarios":       true, // T&C para usuarios registrados
	"tratamiento_datos":       true, // autorizacion de tratamiento de datos
	"condiciones_compra":      true, // tienda, planes y saldo
	"autorizacion_perfil":     true, // empleado: verificar documento y mostrar hoja de vida
	"referencias_consentidas": true, // empleado: sus referencias aceptaron ser contactadas
	"boletin":                 true,
	"uso_imagen":              true,
}

// NuevaAuditoria arranca el escritor en segundo plano.
func NuevaAuditoria(soporte *ClienteUpstream, cuentas *Cuentas) *Auditoria {
	a := &Auditoria{soporte: soporte, cuentas: cuentas, cola: make(chan EventoAuditoria, 2000)}
	go a.escribir()
	return a
}

// shortcut: la cola vive en memoria; lo encolado se pierde si el proceso muere
// antes de escribirlo. Si eso importa, escribir en linea o usar una cola durable.
func (a *Auditoria) escribir() {
	for e := range a.cola {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := a.Guardar(ctx, e); err != nil {
			slog.Error("no se pudo guardar la auditoria", "error", err, "evento", e)
		}
		cancel()
	}
}

// Encolar registra una peticion sin esperar. Si la cola esta llena el evento
// va al log del proceso, que tambien se conserva.
func (a *Auditoria) Encolar(e EventoAuditoria) {
	select {
	case a.cola <- e:
	default:
		slog.Warn("cola de auditoria llena; evento solo en el log", "evento", e)
	}
}

// Guardar escribe el evento y espera la confirmacion de la base.
func (a *Auditoria) Guardar(ctx context.Context, e EventoAuditoria) error {
	e.Accion = recortar(e.Accion, 40)
	e.Metodo = recortar(e.Metodo, 10)
	e.Ruta = recortar(e.Ruta, 300)
	e.Ip = recortar(e.Ip, 64)
	e.AgenteUsuario = recortar(e.AgenteUsuario, 400)
	e.Dispositivo = recortar(e.Dispositivo, 64)
	e.PeticionId = recortar(e.PeticionId, 64)
	return a.soporte.Post(ctx, "auditoria", e, nil)
}

// ValidarAceptaciones revisa los documentos aceptados y exige los obligatorios.
// Devuelve el detalle en JSON para guardarlo en la bitacora.
func ValidarAceptaciones(lista []models.AceptacionLegal, obligatorios ...string) (string, error) {
	vistos := map[string]bool{}
	for _, d := range lista {
		v := strings.TrimSpace(d.Version)
		if !DocumentosLegales[d.Documento] || v == "" || len(v) > 20 {
			return "", models.Validacion("Documento legal invalido.").ConCampo("aceptaciones", "Documento o version desconocidos.")
		}
		vistos[d.Documento] = true
	}
	for _, o := range obligatorios {
		if !vistos[o] {
			return "", models.Validacion("Debes aceptar los terminos y la autorizacion de datos.").ConCampo("aceptaciones", "Falta "+o+".")
		}
	}
	if len(lista) == 0 {
		return "", models.Validacion("No hay documentos que aceptar.").ConCampo("aceptaciones", "Obligatorias.")
	}
	b, _ := json.Marshal(map[string]any{"documentos": lista})
	return string(b), nil
}

// FiltroAuditoria son los criterios del panel admin.
type FiltroAuditoria struct {
	Email, Accion, IP string
	UsuarioID         int
	Desde, Hasta      string // RFC3339
	Pagina, Tamano    int
}

// Listar devuelve la bitacora filtrada, de lo mas reciente a lo mas antiguo.
// Total es una cota inferior: el upstream no cuenta, solo dice si hay mas.
func (a *Auditoria) Listar(ctx context.Context, f FiltroAuditoria) (models.Pagina[models.EventoAuditoria], error) {
	if f.Pagina < 1 {
		f.Pagina = 1
	}
	if f.Tamano < 1 || f.Tamano > 200 {
		f.Tamano = 50
	}
	vacia := models.NuevaPagina([]models.EventoAuditoria{}, f.Pagina, f.Tamano, 0, false)

	q := map[string]string{}
	if f.Email != "" {
		u, err := a.cuentas.porCorreo(ctx, f.Email)
		if err != nil {
			return vacia, err
		}
		if u == nil {
			return vacia, nil
		}
		f.UsuarioID = u.Id
	}
	if f.UsuarioID > 0 {
		q["IdUsuarios"] = strconv.Itoa(f.UsuarioID)
	}
	if f.Accion != "" {
		q["Accion"] = f.Accion
	}
	if f.IP != "" {
		q["Ip"] = f.IP
	}
	o := &OpcionesUpstream{Query: map[string][]string{}}
	if len(q) > 0 {
		o.Query.Set("query", QueryBeego(q))
	}
	for clave, v := range map[string]string{"desde": f.Desde, "hasta": f.Hasta} {
		if v == "" {
			continue
		}
		if _, err := time.Parse(time.RFC3339, v); err != nil {
			return vacia, models.Validacion("Fecha invalida.").ConCampo(clave, "Usa el formato RFC3339.")
		}
		o.Query.Set(clave, v)
	}
	o.Query.Set("limit", strconv.Itoa(f.Tamano+1))
	o.Query.Set("offset", strconv.Itoa((f.Pagina-1)*f.Tamano))

	var filas []filaAuditoria
	if err := a.soporte.Get(ctx, "auditoria", o, &filas); err != nil {
		return vacia, err
	}
	hayMas := len(filas) > f.Tamano
	if hayMas {
		filas = filas[:f.Tamano]
	}
	items := make([]models.EventoAuditoria, 0, len(filas))
	for _, r := range filas {
		ev := models.EventoAuditoria{
			ID: strconv.FormatInt(r.Id, 10), Fecha: r.CreadoEn,
			Accion: r.Accion, Metodo: r.Metodo, Ruta: r.Ruta, Estado: r.Estado, IP: r.Ip,
			AgenteUsuario: r.AgenteUsuario, Dispositivo: r.Dispositivo, PeticionID: r.PeticionId, Detalle: r.Detalle,
		}
		if r.IdUsuarios != nil {
			ev.UsuarioID = strconv.Itoa(*r.IdUsuarios)
		}
		items = append(items, ev)
	}
	total := (f.Pagina-1)*f.Tamano + len(items)
	if hayMas {
		total++
	}
	return models.NuevaPagina(items, f.Pagina, f.Tamano, total, hayMas), nil
}

// recortar corta a n caracteres sin partir una letra (VARCHAR cuenta caracteres).
func recortar(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
