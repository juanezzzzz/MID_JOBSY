package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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

	// respaldo es un archivo JSONL donde va lo que no se pudo escribir en
	// Soporte_API (caida, cola llena o apagado sin tiempo). Se reinyecta al
	// arrancar. Vacio: sin respaldo, solo el log.
	respaldo string
	mu       sync.Mutex // protege cerrada y el archivo de respaldo
	cerrada  bool
	// sinTiempo hace que el escritor mande lo que queda al respaldo en vez
	// de a Soporte_API: el apagado se quedo sin tiempo.
	sinTiempo atomic.Bool
	terminado chan struct{}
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
	"uso_imagen":              true,
}

// NuevaAuditoria arranca el escritor en segundo plano. respaldo es la ruta
// del JSONL de eventos pendientes; lo que haya de una ejecucion anterior se
// reinyecta en segundo plano.
func NuevaAuditoria(soporte *ClienteUpstream, cuentas *Cuentas, respaldo string) *Auditoria {
	a := &Auditoria{
		soporte: soporte, cuentas: cuentas, respaldo: respaldo,
		cola: make(chan EventoAuditoria, 2000), terminado: make(chan struct{}),
	}
	go a.escribir()
	go func() {
		if n, err := a.Reinyectar(context.Background()); err != nil {
			slog.Error("no se pudo reinyectar la auditoria pendiente", "error", err)
		} else if n > 0 {
			slog.Info("auditoria pendiente reinyectada", "eventos", n)
		}
	}()
	return a
}

// shortcut: si el proceso muere de golpe (SIGKILL, corte de luz) lo que esta
// en la cola se pierde; el apagado ordenado y las caidas de Soporte_API no.
func (a *Auditoria) escribir() {
	defer close(a.terminado)
	for e := range a.cola {
		if a.sinTiempo.Load() {
			a.respaldar(e)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := a.Guardar(ctx, e); err != nil {
			slog.Error("no se pudo guardar la auditoria; va al respaldo", "error", err)
			a.respaldar(e)
		}
		cancel()
	}
}

// Encolar registra una peticion sin esperar. Si la cola esta llena, o ya se
// esta apagando, el evento va directo al respaldo.
func (a *Auditoria) Encolar(e EventoAuditoria) {
	a.mu.Lock()
	cerrada := a.cerrada
	if !cerrada {
		select {
		case a.cola <- e:
			a.mu.Unlock()
			return
		default:
		}
	}
	a.mu.Unlock()
	slog.Warn("cola de auditoria llena o cerrada; evento al respaldo")
	a.respaldar(e)
}

// Cerrar deja de aceptar eventos en la cola y espera a que se escriban los
// pendientes. Si ctx vence antes, lo que queda va al respaldo.
func (a *Auditoria) Cerrar(ctx context.Context) {
	a.mu.Lock()
	if !a.cerrada {
		a.cerrada = true
		close(a.cola)
	}
	a.mu.Unlock()
	select {
	case <-a.terminado:
	case <-ctx.Done():
		a.sinTiempo.Store(true)
		<-a.terminado // escribir en disco es rapido
	}
}

// respaldar agrega el evento al JSONL de pendientes. Sin respaldo
// configurado, o si falla, queda al menos en el log del proceso.
func (a *Auditoria) respaldar(e EventoAuditoria) {
	if a.respaldo == "" {
		slog.Warn("evento de auditoria sin respaldo; solo en el log", "evento", e)
		return
	}
	linea, _ := json.Marshal(e)
	a.mu.Lock()
	defer a.mu.Unlock()
	err := os.MkdirAll(filepath.Dir(a.respaldo), 0o700)
	var f *os.File
	if err == nil {
		f, err = os.OpenFile(a.respaldo, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	}
	if err == nil {
		_, err = f.Write(append(linea, '\n'))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		slog.Error("no se pudo respaldar el evento de auditoria; solo en el log", "error", err, "evento", e)
	}
}

// Reinyectar escribe en Soporte_API los eventos del respaldo y devuelve
// cuantos entraron. Los que vuelven a fallar quedan en el respaldo.
func (a *Auditoria) Reinyectar(ctx context.Context) (int, error) {
	if a.respaldo == "" {
		return 0, nil
	}
	// Se aparta el archivo para que lo que llegue mientras tanto no se mezcle.
	procesando := a.respaldo + ".procesando"
	a.mu.Lock()
	err := os.Rename(a.respaldo, procesando)
	a.mu.Unlock()
	if errors.Is(err, fs.ErrNotExist) {
		// Puede quedar uno de una reinyeccion interrumpida.
		if _, e := os.Stat(procesando); e != nil {
			return 0, nil
		}
	} else if err != nil {
		return 0, err
	}
	datos, err := os.ReadFile(procesando)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, linea := range bytes.Split(datos, []byte("\n")) {
		if len(bytes.TrimSpace(linea)) == 0 {
			continue
		}
		var e EventoAuditoria
		if err := json.Unmarshal(linea, &e); err != nil {
			slog.Error("linea de auditoria pendiente ilegible", "linea", string(linea))
			continue
		}
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := a.Guardar(c, e)
		cancel()
		if err != nil {
			a.respaldar(e)
			continue
		}
		n++
	}
	return n, os.Remove(procesando)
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

// MisAceptaciones devuelve, por documento, la ultima version que acepto el
// usuario segun la bitacora. El front la compara con la vigente para pedir
// de nuevo la aceptacion cuando cambia (Front#79).
func (a *Auditoria) MisAceptaciones(ctx context.Context, usuarioID int) (map[string]string, error) {
	pag, err := a.Listar(ctx, FiltroAuditoria{Accion: AccionAceptacionLegal, UsuarioID: usuarioID, Pagina: 1, Tamano: 200})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range pag.Items { // de lo mas reciente a lo mas antiguo
		var d struct {
			Documentos []models.AceptacionLegal `json:"documentos"`
		}
		if json.Unmarshal([]byte(e.Detalle), &d) != nil {
			continue
		}
		for _, x := range d.Documentos {
			if _, ya := out[x.Documento]; !ya {
				out[x.Documento] = x.Version
			}
		}
	}
	return out, nil
}
