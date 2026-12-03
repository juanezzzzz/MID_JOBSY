package services

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"api_MID/models"
)

// HojasVida gestiona la hoja de vida del usuario.
//
// El tipo Resume del frontend lleva experiencias, educacion, habilidades y
// certificaciones. Las experiencias van a empleo.hv_experiencias y las
// certificaciones a empleo.certificaciones (del perfil de empleado); educacion
// y habilidades, que no tienen tabla, se guardan como JSON en la propia hoja.
type HojasVida struct {
	empleo *ClienteUpstream
	cat    *Catalogo
}

// NuevoHojasVida crea el servicio de hojas de vida sobre el upstream de empleo.
func NuevoHojasVida(empleo *ClienteUpstream, cat *Catalogo) *HojasVida {
	return &HojasVida{empleo: empleo, cat: cat}
}

type filaHojaVida struct {
	Id               int    `json:"Id"`
	IdUsuarios       int    `json:"IdUsuarios"`
	Nombre           string `json:"Nombre"`
	Resumen          string `json:"Resumen"`
	EsPredeterminada bool   `json:"EsPredeterminada"`
	UrlPdf           string `json:"UrlPdf"`
	EsPublica        bool   `json:"EsPublica"`
	ProgresoPct      int    `json:"ProgresoPct"`
	Educacion        string `json:"Educacion"`
	Habilidades      string `json:"Habilidades"`
	Activo           bool   `json:"Activo"`
}

type filaCertificacion struct {
	Id     int    `json:"Id"`
	Nombre string `json:"Nombre"`
}

type filaExperiencia struct {
	Id          int         `json:"Id"`
	IdHojasVida *refAnidada `json:"IdHojasVida"`
	Descripcion string      `json:"Descripcion"`
	Empresa     string      `json:"Empresa"`
	Cargo       string      `json:"Cargo"`
	FechaInicio string      `json:"FechaInicio"`
	FechaFin    string      `json:"FechaFin"`
	Activo      bool        `json:"Activo"`
}

// Mia devuelve la hoja de vida del usuario, creandola vacia si no existe.
func (s *HojasVida) Mia(ctx context.Context, idUsuario string) (*models.HojaVida, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}

	hv, err := s.obtenerOCrear(ctx, id)
	if err != nil {
		return nil, err
	}

	exps, err := s.experienciasDe(ctx, hv.Id)
	if err != nil {
		// La hoja se devuelve aunque las experiencias fallen: son un anexo.
		exps = nil
	}
	certs := []string{}
	if idPerfil, _ := s.perfilDe(ctx, id); idPerfil > 0 {
		if filas, err := s.certificacionesDe(ctx, idPerfil); err == nil {
			for _, c := range filas {
				certs = append(certs, c.Nombre)
			}
		}
	}

	educacion := []models.Educacion{}
	_ = json.Unmarshal([]byte(hv.Educacion), &educacion)
	habilidades := []string{}
	_ = json.Unmarshal([]byte(hv.Habilidades), &habilidades)

	return &models.HojaVida{
		ID:                 strconv.Itoa(hv.Id),
		UsuarioID:          strconv.Itoa(hv.IdUsuarios),
		ResumenProfesional: &hv.Resumen,
		Experiencias:       exps,
		Educacion:          educacion,
		Habilidades:        habilidades,
		Certificaciones:    certs,
		ArchivoURL:         URLServible(hv.UrlPdf),
	}, nil
}

// obtenerOCrear devuelve la hoja de vida vigente del usuario.
//
// La tabla admite varias hojas por persona (existe la columna
// es_predeterminada), asi que hay que elegir siempre la misma: sin orden
// explicito el backend puede devolver una distinta en cada llamada, y
// entonces una lectura y una escritura acaban en filas diferentes.
//
// Criterio: la marcada como predeterminada; si ninguna lo esta, la mas
// antigua.
func (s *HojasVida) obtenerOCrear(ctx context.Context, idUsuario int) (*filaHojaVida, error) {
	var filas []filaHojaVida
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdUsuarios": strconv.Itoa(idUsuario)}))
	o.Query.Set("limit", "50")
	o.Query.Set("sortby", "Id")
	o.Query.Set("order", "asc")
	if err := s.empleo.Get(ctx, "hojas_vida", o, &filas); err != nil {
		return nil, err
	}
	if elegida := elegirHoja(filas); elegida != nil {
		return elegida, nil
	}

	cuerpo := map[string]any{
		"IdUsuarios":       idUsuario,
		"Nombre":           "Hoja de vida",
		"Resumen":          "",
		"EsPredeterminada": true,
		"UrlPdf":           "",
		"EsPublica":        false,
		"ProgresoPct":      0,
		"Activo":           true,
	}
	var creada filaHojaVida
	if err := s.empleo.Post(ctx, "hojas_vida", cuerpo, &creada); err != nil {
		return nil, err
	}
	creada.IdUsuarios = idUsuario
	return &creada, nil
}

// elegirHoja aplica el criterio de seleccion sobre las hojas del usuario.
func elegirHoja(filas []filaHojaVida) *filaHojaVida {
	var primera *filaHojaVida
	for i := range filas {
		if !filas[i].Activo {
			continue
		}
		if filas[i].EsPredeterminada {
			return &filas[i]
		}
		if primera == nil {
			primera = &filas[i]
		}
	}
	return primera
}

// experienciasDe devuelve las experiencias laborales de una hoja de vida.
func (s *HojasVida) experienciasDe(ctx context.Context, idHV int) ([]models.Experiencia, error) {
	var filas []filaExperiencia
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdHojasVida": strconv.Itoa(idHV)}))
	o.Query.Set("limit", "100")
	if err := s.empleo.Get(ctx, "hv_experiencias", o, &filas); err != nil {
		return nil, err
	}

	out := make([]models.Experiencia, 0, len(filas))
	for _, f := range filas {
		out = append(out, models.Experiencia{
			Cargo:       f.Cargo,
			Empresa:     f.Empresa,
			Desde:       aMes(f.FechaInicio),
			Hasta:       aMes(f.FechaFin),
			Descripcion: f.Descripcion,
		})
	}
	return out, nil
}

// validarHojaVida revisa cada seccion: textos con longitud razonable, fechas
// de experiencia en el pasado y en orden, y anos de estudio reales.
func validarHojaVida(h models.HojaVida) error {
	if h.ResumenProfesional != nil {
		if err := ValidarTexto("resumenProfesional", "El resumen", *h.ResumenProfesional, 0, 2000); err != nil {
			return err
		}
	}
	for _, l := range []struct {
		campo, texto string
		n, max       int
	}{
		{"experiencias", "experiencias", len(h.Experiencias), 20}, {"educacion", "estudios", len(h.Educacion), 10},
		{"habilidades", "habilidades", len(h.Habilidades), 30}, {"certificaciones", "certificaciones", len(h.Certificaciones), 20},
	} {
		if l.n > l.max {
			return invalido(l.campo, "Puedes registrar hasta "+strconv.Itoa(l.max)+" "+l.texto+".")
		}
	}
	for i, e := range h.Experiencias {
		c := "experiencias[" + strconv.Itoa(i) + "]"
		for _, err := range []error{
			ValidarTexto(c+".cargo", "El cargo", e.Cargo, 2, 100),
			ValidarTexto(c+".empresa", "La empresa o familia", e.Empresa, 2, 150),
			ValidarTexto(c+".descripcion", "La descripcion", e.Descripcion, 0, 500),
		} {
			if err != nil {
				return err
			}
		}
		desde, err := ValidarMesPasado(c+".desde", "La fecha de inicio", e.Desde)
		if err != nil {
			return err
		}
		if strings.TrimSpace(e.Hasta) != "" {
			hasta, err := ValidarMesPasado(c+".hasta", "La fecha de fin", e.Hasta)
			if err != nil {
				return err
			}
			if hasta.Before(desde) {
				return invalido(c+".hasta", "La fecha de fin no puede ser anterior a la de inicio.")
			}
		}
	}
	for i, e := range h.Educacion {
		c := "educacion[" + strconv.Itoa(i) + "]"
		for _, err := range []error{
			ValidarTexto(c+".titulo", "El titulo", e.Titulo, 2, 150),
			ValidarTexto(c+".institucion", "La institucion", e.Institucion, 2, 150),
			ValidarAno(c+".ano", e.Ano),
		} {
			if err != nil {
				return err
			}
		}
	}
	for i, x := range h.Habilidades {
		if err := ValidarTexto("habilidades["+strconv.Itoa(i)+"]", "Cada habilidad", x, 2, 50); err != nil {
			return err
		}
	}
	for i, x := range h.Certificaciones {
		if err := ValidarTexto("certificaciones["+strconv.Itoa(i)+"]", "Cada certificacion", x, 3, 100); err != nil {
			return err
		}
	}
	return nil
}

// aMes deja una fecha del backend ("2022-01-10T00:00:00Z") como la maneja el
// <input type="month"> del front: "2022-01".
func aMes(fecha string) string {
	if len(fecha) >= 7 {
		return fecha[:7]
	}
	return ""
}

// desdeMes acepta "2022-01" o "2022-01-10" y devuelve la fecha para el backend.
func desdeMes(valor, campo string) (string, error) {
	valor = strings.TrimSpace(valor)
	for _, formato := range []string{"2006-01", "2006-01-02"} {
		if t, err := time.Parse(formato, valor); err == nil {
			return t.Format(time.RFC3339), nil
		}
	}
	return "", models.Validacion("Fecha de experiencia no valida: "+valor).ConCampo(campo, "Usa el formato AAAA-MM.")
}

// perfilDe devuelve el id del perfil de empleado del usuario, o 0 si no tiene.
func (s *HojasVida) perfilDe(ctx context.Context, idUsuario int) (int, error) {
	var filas []refAnidada
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdUsuarios": strconv.Itoa(idUsuario)}))
	o.Query.Set("limit", "1")
	if err := s.empleo.Get(ctx, "perfiles_empleado", o, &filas); err != nil || len(filas) == 0 {
		return 0, err
	}
	return filas[0].Id, nil
}

func (s *HojasVida) certificacionesDe(ctx context.Context, idPerfil int) ([]filaCertificacion, error) {
	var filas []filaCertificacion
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdPerfilesEmpleado": strconv.Itoa(idPerfil)}))
	o.Query.Set("limit", "100")
	return filas, s.empleo.Get(ctx, "certificaciones", o, &filas)
}

// guardarExperiencias sincroniza por diferencia, sin perder datos ante un
// fallo: primero crea las nuevas, y solo si todas se crearon borra las que el
// usuario retiro. Las que no cambian no se tocan (guardar sin cambios no
// escribe). Si una creacion falla, deshace las creadas en este intento y la
// hoja queda como estaba. El backend no tiene transacciones.
func (s *HojasVida) guardarExperiencias(ctx context.Context, idHV int, exps []models.Experiencia) error {
	var actuales []filaExperiencia
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdHojasVida": strconv.Itoa(idHV)}))
	o.Query.Set("limit", "100")
	if err := s.empleo.Get(ctx, "hv_experiencias", o, &actuales); err != nil {
		return err
	}
	// Ids de las filas actuales por contenido; se consumen al emparejar.
	porClave := map[string][]int{}
	for _, a := range actuales {
		k := claveExperiencia(a.Cargo, a.Empresa, a.FechaInicio, a.FechaFin, a.Descripcion)
		porClave[k] = append(porClave[k], a.Id)
	}

	var nuevas []map[string]any
	for i, e := range exps {
		k := claveExperiencia(e.Cargo, e.Empresa, e.Desde, e.Hasta, e.Descripcion)
		if ids := porClave[k]; len(ids) > 0 {
			porClave[k] = ids[1:] // sigue igual: se conserva
			continue
		}
		desde, err := desdeMes(e.Desde, "experiencias["+strconv.Itoa(i)+"].desde")
		if err != nil {
			return err
		}
		fila := map[string]any{
			"IdHojasVida": map[string]any{"Id": idHV},
			"Cargo":       strings.TrimSpace(e.Cargo),
			"Empresa":     strings.TrimSpace(e.Empresa),
			"Descripcion": strings.TrimSpace(e.Descripcion),
			"FechaInicio": desde,
			"Activo":      true,
		}
		if strings.TrimSpace(e.Hasta) != "" {
			hasta, err := desdeMes(e.Hasta, "experiencias["+strconv.Itoa(i)+"].hasta")
			if err != nil {
				return err
			}
			fila["FechaFin"] = hasta
		}
		nuevas = append(nuevas, fila)
	}

	if len(nuevas) > 0 {
		idTipo, err := s.cat.IDTipo(ctx, "experiencia_hv", "hogar_residencial")
		if err != nil {
			return err
		}
		var creadas []int
		for _, f := range nuevas {
			f["IdTipo"] = idTipo
			var creada refAnidada
			if err := s.empleo.Post(ctx, "hv_experiencias", f, &creada); err != nil {
				for _, id := range creadas {
					_ = s.empleo.Delete(ctx, "hv_experiencias/"+strconv.Itoa(id))
				}
				return err
			}
			creadas = append(creadas, creada.Id)
		}
	}

	// Al final, las retiradas. Si alguna no se borra, sobra una: no se pierde nada.
	var errs []error
	for _, ids := range porClave {
		for _, id := range ids {
			errs = append(errs, s.empleo.Delete(ctx, "hv_experiencias/"+strconv.Itoa(id)))
		}
	}
	return errors.Join(errs...)
}

// claveExperiencia identifica una experiencia por su contenido; las fechas
// se comparan por mes, como las maneja el formulario.
func claveExperiencia(cargo, empresa, desde, hasta, descripcion string) string {
	return strings.Join([]string{normalizar(strings.TrimSpace(cargo)), normalizar(strings.TrimSpace(empresa)),
		aMes(strings.TrimSpace(desde)), aMes(strings.TrimSpace(hasta)), strings.TrimSpace(descripcion)}, "|")
}

// guardarCertificaciones sincroniza por nombre: conserva las que siguen (con
// su estado de validacion), crea las nuevas como pendientes y retira las que
// el usuario quito. Solo los empleados tienen perfil donde colgarlas.
func (s *HojasVida) guardarCertificaciones(ctx context.Context, idUsuario int, nombres []string) error {
	idPerfil, err := s.perfilDe(ctx, idUsuario)
	if err != nil {
		return err
	}
	if idPerfil == 0 {
		if len(nombres) > 0 {
			return models.Validacion("Solo los empleados pueden registrar certificaciones.").ConCampo("certificaciones", "Sin perfil de empleado.")
		}
		return nil
	}
	actuales, err := s.certificacionesDe(ctx, idPerfil)
	if err != nil {
		return err
	}
	pedidas := map[string]string{}
	for _, n := range nombres {
		if t := strings.TrimSpace(n); t != "" {
			pedidas[normalizar(t)] = t
		}
	}
	var errs []error
	for _, a := range actuales {
		if _, sigue := pedidas[normalizar(a.Nombre)]; sigue {
			delete(pedidas, normalizar(a.Nombre))
			continue
		}
		errs = append(errs, s.empleo.Delete(ctx, "certificaciones/"+strconv.Itoa(a.Id)))
	}
	if len(pedidas) > 0 {
		idEstado, err := s.cat.IDEstado(ctx, "certificacion", "pendiente")
		if err != nil {
			return err
		}
		for _, nombre := range pedidas {
			var creada map[string]any
			errs = append(errs, s.empleo.Post(ctx, "certificaciones", map[string]any{
				"IdPerfilesEmpleado": map[string]any{"Id": idPerfil},
				"Nombre":             nombre,
				"IdEstado":           idEstado,
				"Activo":             true,
			}, &creada))
		}
	}
	return errors.Join(errs...)
}

// Actualizar guarda los cambios de la hoja de vida.
//
// Las listas que no vienen en la peticion (nil) se conservan: la subida del CV
// solo manda archivoUrl. Una lista vacia si significa "borrar todo". El
// progreso se recalcula aqui porque la columna progreso_pct nadie la actualiza.
func (s *HojasVida) Actualizar(ctx context.Context, idUsuario string, cambios models.HojaVida) (*models.HojaVida, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	// Todo se valida antes de escribir: un error a mitad dejaria la hoja de
	// vida guardada a medias.
	if err := validarHojaVida(cambios); err != nil {
		return nil, err
	}

	hv, err := s.obtenerOCrear(ctx, id)
	if err != nil {
		return nil, err
	}

	resumen := hv.Resumen
	if cambios.ResumenProfesional != nil {
		resumen = strings.TrimSpace(*cambios.ResumenProfesional)
	}
	archivo := strings.TrimSpace(cambios.ArchivoURL)
	if archivo == "" {
		archivo = hv.UrlPdf
	}

	// Para el progreso cuenta lo que quedara guardado, no solo lo que llego.
	anterior, err := s.Mia(ctx, idUsuario)
	if err != nil {
		return nil, err
	}
	final := *anterior
	fijar := map[string]any{"Resumen": resumen, "UrlPdf": archivo}
	if cambios.Educacion != nil {
		b, _ := json.Marshal(cambios.Educacion)
		fijar["Educacion"] = string(b)
		final.Educacion = cambios.Educacion
	}
	if cambios.Habilidades != nil {
		b, _ := json.Marshal(cambios.Habilidades)
		fijar["Habilidades"] = string(b)
		final.Habilidades = cambios.Habilidades
	}
	if cambios.Experiencias != nil {
		if err := s.guardarExperiencias(ctx, hv.Id, cambios.Experiencias); err != nil {
			return nil, err
		}
		final.Experiencias = cambios.Experiencias
	}
	if cambios.Certificaciones != nil {
		if err := s.guardarCertificaciones(ctx, id, cambios.Certificaciones); err != nil {
			return nil, err
		}
	}
	fijar["ProgresoPct"] = progresoDe(resumen, archivo, final)

	// Sin cambios no se escribe la hoja.
	actual := map[string]any{"Resumen": hv.Resumen, "UrlPdf": hv.UrlPdf, "Educacion": hv.Educacion,
		"Habilidades": hv.Habilidades, "ProgresoPct": hv.ProgresoPct}
	cambia := false
	for k, v := range fijar {
		if actual[k] != v {
			cambia = true
		}
	}
	if cambia {
		if err := s.empleo.Fijar(ctx, "hojas_vida/"+strconv.Itoa(hv.Id), fijar); err != nil {
			return nil, err
		}
	}

	return s.Mia(ctx, idUsuario)
}

// progresoDe estima cuanto falta por completar. Cinco secciones, veinte puntos
// cada una.
func progresoDe(resumen, archivo string, hv models.HojaVida) int {
	p := 0
	if resumen != "" {
		p += 20
	}
	if archivo != "" {
		p += 20
	}
	if len(hv.Experiencias) > 0 {
		p += 20
	}
	if len(hv.Educacion) > 0 {
		p += 20
	}
	if len(hv.Habilidades) > 0 {
		p += 20
	}
	return p
}
