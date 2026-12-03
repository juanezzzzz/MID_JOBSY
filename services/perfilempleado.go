package services

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"api_MID/models"
)

// PerfilEmpleado gestiona lo que un empleado ofrece: su disponibilidad
// semanal, sus especialidades y sus documentos de verificacion.
//
// La pantalla de agendar del frontend mostraba franjas horarias fijas en el
// codigo y no consultaba la disponibilidad real de nadie. Las tablas
// empleo.disponibilidad_empleado y empleo.documentos_usuario llevaban vacias.
type PerfilEmpleado struct {
	empleo   *ClienteUpstream
	catalogo *Catalogo
}

// NuevoPerfilEmpleado crea el servicio de perfil de empleado sobre el upstream
// de empleo y el catalogo.
func NuevoPerfilEmpleado(empleo *ClienteUpstream, cat *Catalogo) *PerfilEmpleado {
	return &PerfilEmpleado{empleo: empleo, catalogo: cat}
}

type filaDisponibilidad struct {
	Id                 int         `json:"Id"`
	IdPerfilesEmpleado *refAnidada `json:"IdPerfilesEmpleado"`
	IdDiaSemana        int         `json:"IdDiaSemana"`
	IdTurno            int         `json:"IdTurno"`
	HoraInicio         string      `json:"HoraInicio"`
	HoraFin            string      `json:"HoraFin"`
	Activo             bool        `json:"Activo"`
}

type filaDocumento struct {
	Id         int    `json:"Id"`
	IdUsuarios int    `json:"IdUsuarios"`
	IdTipo     int    `json:"IdTipo"`
	UrlArchivo string `json:"UrlArchivo"`
	IdEstado   int    `json:"IdEstado"`
	Notas      string `json:"Notas"`
	Activo     bool   `json:"Activo"`
	CreadoEn   string `json:"CreadoEn"`
}

// perfilDe localiza el perfil de empleado de un usuario.
func (s *PerfilEmpleado) perfilDe(ctx context.Context, idUsuario int) (*filaPerfil, error) {
	var filas []filaPerfil
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdUsuarios": strconv.Itoa(idUsuario)}))
	o.Query.Set("limit", "1")
	if err := s.empleo.Get(ctx, "perfiles_empleado", o, &filas); err != nil {
		return nil, err
	}
	if len(filas) == 0 {
		return nil, models.NoEncontrado("el perfil de ese empleado")
	}
	return &filas[0], nil
}

// Disponibilidad devuelve las franjas en que el empleado puede trabajar.
func (s *PerfilEmpleado) Disponibilidad(ctx context.Context, idUsuario string) ([]models.FranjaAgenda, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	perfil, err := s.perfilDe(ctx, id)
	if err != nil {
		// Un usuario sin perfil de empleado no tiene disponibilidad, que no
		// es lo mismo que un error.
		return []models.FranjaAgenda{}, nil
	}

	var filas []filaDisponibilidad
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdPerfilesEmpleado": strconv.Itoa(perfil.Id),
		"Activo":             "true",
	}))
	o.Query.Set("limit", "100")
	if err := s.empleo.Get(ctx, "disponibilidad_empleado", o, &filas); err != nil {
		return nil, err
	}

	out := make([]models.FranjaAgenda, 0, len(filas))
	for _, f := range filas {
		dia, _ := s.catalogo.DiaSemanaDesdeID(ctx, f.IdDiaSemana)
		out = append(out, models.FranjaAgenda{
			Dia:        dia,
			HoraInicio: f.HoraInicio,
			HoraFin:    f.HoraFin,
		})
	}
	return out, nil
}

// FijarDisponibilidad reemplaza la agenda semanal del empleado.
//
// Se reemplaza en bloque en vez de ir franja a franja: el frontend envia la
// semana entera y asi no quedan restos de una configuracion anterior.
func (s *PerfilEmpleado) FijarDisponibilidad(ctx context.Context, idUsuario string, franjas []models.FranjaAgenda) ([]models.FranjaAgenda, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	perfil, err := s.perfilDe(ctx, id)
	if err != nil {
		return nil, err
	}

	for i, f := range franjas {
		c := "franjas[" + strconv.Itoa(i) + "]."
		if f.HoraInicio == "" {
			return nil, invalido(c+"horaInicio", "Cada franja necesita hora de inicio y de fin.")
		}
		if f.HoraFin == "" {
			return nil, invalido(c+"horaFin", "Cada franja necesita hora de inicio y de fin.")
		}
		if err := ValidarHora(c+"horaInicio", f.HoraInicio); err != nil {
			return nil, err
		}
		if err := ValidarHora(c+"horaFin", f.HoraFin); err != nil {
			return nil, err
		}
		if err := ValidarTexto(c+"nota", "La nota", f.Nota, 0, 200); err != nil {
			return nil, err
		}
		if f.HoraFin <= f.HoraInicio {
			// Tambien descarta cruzar la medianoche: cada franja es de un solo dia.
			return nil, invalido(c+"horaFin", "La hora de fin debe ser posterior a la de inicio (sin pasar de medianoche).")
		}
		if minutos(f.HoraFin)-minutos(f.HoraInicio) < DuracionMinFranja {
			return nil, invalido(c+"horaFin", "Cada franja debe durar al menos una hora.")
		}
	}
	// Sin solapes en el mismo dia: 08:00-18:00 y 13:00-17:00 no pueden convivir.
	if err := validarSolapes(franjas); err != nil {
		return nil, err
	}

	// La tabla admite una fila por (perfil, dia, turno), y las filas viejas no se
	// borran (puede haber historico colgando): se reutiliza la del mismo dia y
	// turno y se desactivan las que ya no estan. Antes se creaban filas nuevas
	// ignorando el error, y el indice unico las rechazaba en silencio.
	type clave struct{ dia, turno int }
	nuevas := map[clave]models.FranjaAgenda{}
	for i, f := range franjas {
		c := "franjas[" + strconv.Itoa(i) + "]."
		idDia, err := s.catalogo.IDDiaSemana(ctx, f.Dia)
		if err != nil {
			return nil, invalido(c+"dia", "Dia de la semana desconocido: "+f.Dia)
		}
		k := clave{idDia, turnoDe(f.HoraInicio)}
		if _, dup := nuevas[k]; dup {
			return nil, invalido(c+"horaInicio", nombreDia(f.Dia)+": solo puedes tener una franja de manana (antes de las 12), una de tarde y una de noche (desde las 18).")
		}
		nuevas[k] = f
	}

	var todas []filaDisponibilidad
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdPerfilesEmpleado": strconv.Itoa(perfil.Id)}))
	o.Query.Set("limit", "200")
	if err := s.empleo.Get(ctx, "disponibilidad_empleado", o, &todas); err != nil {
		return nil, err
	}
	existentes := map[clave]filaDisponibilidad{}
	for _, f := range todas {
		existentes[clave{f.IdDiaSemana, f.IdTurno}] = f
	}

	// Sin transacciones: si una escritura falla despues de otras, se avisa que
	// la agenda quedo a medias en vez de un error generico.
	escritas := 0
	aMedias := func(err error) error {
		if escritas == 0 {
			return err
		}
		e := models.Upstream("empleo", err)
		e.Mensaje = "Se guardo solo una parte de tu disponibilidad. Vuelve a guardar para completarla."
		return e
	}
	for k, f := range nuevas {
		if fila, ok := existentes[k]; ok {
			if err := s.empleo.Fijar(ctx, "disponibilidad_empleado/"+strconv.Itoa(fila.Id), map[string]any{
				"HoraInicio": f.HoraInicio, "HoraFin": f.HoraFin, "Activo": true,
			}); err != nil {
				return nil, aMedias(err)
			}
			escritas++
			continue
		}
		var creada map[string]any
		if err := s.empleo.Post(ctx, "disponibilidad_empleado", map[string]any{
			"IdPerfilesEmpleado": map[string]any{"Id": perfil.Id},
			"IdDiaSemana":        k.dia,
			"IdTurno":            k.turno,
			"HoraInicio":         f.HoraInicio,
			"HoraFin":            f.HoraFin,
			"Activo":             true,
		}, &creada); err != nil {
			return nil, aMedias(err)
		}
		escritas++
	}
	for k, fila := range existentes {
		if _, sigue := nuevas[k]; !sigue && fila.Activo {
			if err := s.empleo.Fijar(ctx, "disponibilidad_empleado/"+strconv.Itoa(fila.Id), map[string]any{"Activo": false}); err != nil {
				return nil, aMedias(err)
			}
			escritas++
		}
	}

	return s.Disponibilidad(ctx, idUsuario)
}

// ---- Documentos de verificacion ----

// Documentos devuelve los documentos que el usuario ha subido.
func (s *PerfilEmpleado) Documentos(ctx context.Context, idUsuario string) ([]models.DocumentoUsuario, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}

	var filas []filaDocumento
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdUsuarios": strconv.Itoa(id),
		"Activo":     "true",
	}))
	o.Query.Set("limit", "50")
	o.Query.Set("sortby", "Id")
	o.Query.Set("order", "desc")
	if err := s.empleo.Get(ctx, "documentos_usuario", o, &filas); err != nil {
		return nil, err
	}

	out := make([]models.DocumentoUsuario, 0, len(filas))
	for _, f := range filas {
		estado := "pendiente"
		if n, err := s.catalogo.EstadoDesdeID(ctx, f.IdEstado); err == nil {
			estado = n
		}
		out = append(out, models.DocumentoUsuario{
			ID:         strconv.Itoa(f.Id),
			Tipo:       s.nombreTipoDocumento(ctx, f.IdTipo),
			ArchivoURL: URLServible(f.UrlArchivo),
			Estado:     estado,
			Notas:      f.Notas,
			Fecha:      f.CreadoEn,
		})
	}
	return out, nil
}

// nombreTipoDocumento resuelve el nombre legible del tipo de documento a
// partir de su id, usando el catalogo.
func (s *PerfilEmpleado) nombreTipoDocumento(ctx context.Context, idTipo int) string {
	// El catalogo de tipos es polimorfico y no expone la busqueda inversa por
	// contexto, asi que se prueban los del contexto de documentos.
	for _, n := range []string{"foto", "antecedentes", "hoja_vida"} {
		if id, err := s.catalogo.IDTipo(ctx, "documento_usuario", n); err == nil && id == idTipo {
			return n
		}
	}
	return "documento"
}

// SubirDocumento registra un documento de verificacion ya almacenado.
//
// El archivo se sube por el endpoint de archivos; aqui solo se registra su
// url y queda pendiente de revision. La verificacion la hace una persona:
// marcar el documento como valido automaticamente vaciaria de sentido el
// distintivo de perfil verificado.
func (s *PerfilEmpleado) SubirDocumento(ctx context.Context, idUsuario, tipo, url string) (*models.DocumentoUsuario, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	tipo = strings.ToLower(strings.TrimSpace(tipo))
	if tipo == "" {
		tipo = "foto"
	}
	// Solo identidad y antecedentes: la hoja de vida la genera el sistema
	// (Front#99) y ya no se sube como documento.
	if tipo != "foto" && tipo != "antecedentes" {
		return nil, models.Validacion("Tipo de documento no admitido: "+tipo).
			ConCampo("tipo", "Usa foto o antecedentes.")
	}
	if strings.TrimSpace(url) == "" {
		return nil, models.Validacion("Falta la url del documento.").ConCampo("url", "Obligatoria.")
	}

	idTipo, err := s.catalogo.IDTipo(ctx, "documento_usuario", tipo)
	if err != nil {
		return nil, models.Validacion("Tipo de documento no reconocido: "+tipo).
			ConCampo("tipo", "No valido.")
	}
	idEstado, err := s.catalogo.IDEstado(ctx, "documento", "pendiente")
	if err != nil {
		return nil, err
	}

	var creado filaDocumento
	if err := s.empleo.Post(ctx, "documentos_usuario", map[string]any{
		"IdUsuarios": id,
		"IdTipo":     idTipo,
		"UrlArchivo": strings.TrimSpace(url),
		"IdEstado":   idEstado,
		"Notas":      "",
		"Activo":     true,
	}, &creado); err != nil {
		return nil, err
	}

	// Segunda carga del mismo tipo: reemplaza a la pendiente o rechazada, para
	// que la cola no tenga dos del mismo tipo. Una ya verificada se conserva
	// (la cuenta sigue verificada mientras se revisa la nueva).
	s.retirarAnteriores(ctx, id, idTipo, creado.Id)

	return &models.DocumentoUsuario{
		ID:         strconv.Itoa(creado.Id),
		Tipo:       tipo,
		ArchivoURL: url,
		Estado:     "pendiente",
	}, nil
}

// retirarAnteriores desactiva los documentos pendientes o rechazados del mismo
// tipo que el recien subido. Un fallo solo deja el viejo en la cola.
func (s *PerfilEmpleado) retirarAnteriores(ctx context.Context, idUsuario, idTipo, nuevo int) {
	var filas []filaDocumento
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdUsuarios": strconv.Itoa(idUsuario), "IdTipo": strconv.Itoa(idTipo), "Activo": "true"}))
	o.Query.Set("limit", "50")
	if err := s.empleo.Get(ctx, "documentos_usuario", o, &filas); err != nil {
		slog.Warn("no se pudieron leer los documentos anteriores", "usuario", idUsuario, "error", err)
		return
	}
	for _, f := range filas {
		if f.Id == nuevo {
			continue
		}
		if e, _ := s.catalogo.EstadoDesdeID(ctx, f.IdEstado); e == "verificado" {
			continue
		}
		if err := s.empleo.Fijar(ctx, "documentos_usuario/"+strconv.Itoa(f.Id), map[string]any{"Activo": false}); err != nil {
			slog.Warn("no se pudo retirar el documento anterior", "documento", f.Id, "error", err)
		}
	}
}

// ---- Revision administrativa (MID#37) ----

var estadosDocumento = map[string]bool{"pendiente": true, "verificado": true, "rechazado": true}

// DocumentosPorEstado es la cola del administrador: documentos activos en el
// estado pedido (por defecto pendiente), del mas antiguo al mas reciente.
func (s *PerfilEmpleado) DocumentosPorEstado(ctx context.Context, estado string) ([]models.DocumentoRevision, error) {
	if estado == "" {
		estado = "pendiente"
	}
	if !estadosDocumento[estado] {
		return nil, models.Validacion("Estado de documento invalido.").ConCampo("estado", "pendiente, verificado o rechazado.")
	}
	idEstado, err := s.catalogo.IDEstado(ctx, "documento", estado)
	if err != nil {
		return nil, err
	}
	var filas []filaDocumento
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdEstado": strconv.Itoa(idEstado), "Activo": "true"}))
	o.Query.Set("limit", "100")
	o.Query.Set("sortby", "Id")
	o.Query.Set("order", "asc")
	if err := s.empleo.Get(ctx, "documentos_usuario", o, &filas); err != nil {
		return nil, err
	}
	out := make([]models.DocumentoRevision, 0, len(filas))
	for _, f := range filas {
		out = append(out, s.revision(ctx, f, estado))
	}
	return out, nil
}

func (s *PerfilEmpleado) revision(ctx context.Context, f filaDocumento, estado string) models.DocumentoRevision {
	return models.DocumentoRevision{
		DocumentoUsuario: models.DocumentoUsuario{
			ID: strconv.Itoa(f.Id), Tipo: s.nombreTipoDocumento(ctx, f.IdTipo), ArchivoURL: URLServible(f.UrlArchivo),
			Estado: estado, Notas: f.Notas, Fecha: f.CreadoEn,
		},
		UsuarioID: strconv.Itoa(f.IdUsuarios),
	}
}

// RevisarDocumento aprueba (verificado) o rechaza un documento pendiente. El
// rechazo exige motivo, que el titular ve en sus documentos. Solo se decide
// sobre pendientes: un documento ya revisado da 409.
func (s *PerfilEmpleado) RevisarDocumento(ctx context.Context, idDocumento, decision, motivo string) (*models.DocumentoRevision, error) {
	id, err := IDNumerico(idDocumento)
	if err != nil {
		return nil, err
	}
	motivo = strings.TrimSpace(motivo)
	switch decision {
	case "verificado":
		if err := ValidarTexto("motivo", "El comentario", motivo, 0, 500); err != nil {
			return nil, err
		}
	case "rechazado":
		if err := ValidarTexto("motivo", "El motivo del rechazo", motivo, 5, 500); err != nil {
			return nil, err
		}
	default:
		return nil, models.Validacion("Decision invalida.").ConCampo("estado", "verificado o rechazado.")
	}
	var f filaDocumento
	if err := s.empleo.Get(ctx, "documentos_usuario/"+strconv.Itoa(id), nil, &f); err != nil {
		return nil, err
	}
	if f.Id == 0 || !f.Activo {
		return nil, models.NoEncontrado("ese documento")
	}
	if actual, _ := s.catalogo.EstadoDesdeID(ctx, f.IdEstado); actual != "pendiente" {
		return nil, models.Conflicto("Ese documento ya fue revisado (" + actual + ").")
	}
	idEstado, err := s.catalogo.IDEstado(ctx, "documento", decision)
	if err != nil {
		return nil, err
	}
	cambios := map[string]any{"IdEstado": idEstado, "Notas": motivo}
	if decision == "verificado" {
		cambios["VerificadoEn"] = time.Now().Format(time.RFC3339)
	}
	if err := s.empleo.Fijar(ctx, "documentos_usuario/"+strconv.Itoa(id), cambios); err != nil {
		return nil, err
	}
	f.Notas = motivo
	r := s.revision(ctx, f, decision)
	return &r, nil
}

// turnoDe ubica una franja en el turno del catalogo por su hora de inicio:
// 1 manana (antes de las 12), 2 tarde (antes de las 18), 3 noche.
func turnoDe(horaInicio string) int {
	switch {
	case horaInicio < "12:00":
		return 1
	case horaInicio < "18:00":
		return 2
	default:
		return 3
	}
}

// DuracionMinFranja es la franja mas corta que se acepta, en minutos.
const DuracionMinFranja = 60

// nombresDia para los mensajes: «Martes: la franja ... se cruza con ...».
var nombresDia = map[string]string{"lun": "Lunes", "mar": "Martes", "mie": "Miercoles", "jue": "Jueves", "vie": "Viernes", "sab": "Sabado", "dom": "Domingo"}

func nombreDia(d string) string {
	if n, ok := nombresDia[normalizar(d)]; ok {
		return n
	}
	return d
}

// validarSolapes rechaza dos franjas del mismo dia que se cruzan y senala la
// segunda (franjas[i].horaInicio). Las horas ya estan validadas.
func validarSolapes(franjas []models.FranjaAgenda) error {
	for i, b := range franjas {
		for j := 0; j < i; j++ {
			a := franjas[j]
			if normalizar(a.Dia) != normalizar(b.Dia) {
				continue
			}
			if a.HoraInicio < b.HoraFin && b.HoraInicio < a.HoraFin {
				return invalido("franjas["+strconv.Itoa(i)+"].horaInicio",
					nombreDia(b.Dia)+": la franja "+b.HoraInicio+"-"+b.HoraFin+" se cruza con "+a.HoraInicio+"-"+a.HoraFin+".")
			}
		}
	}
	return nil
}
