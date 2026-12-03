package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"api_MID/models"
)

// PerfilRegistro guarda lo que el asistente de registro pide ademas de la
// cuenta: documento de identidad y, para empleados, el perfil de empleo con
// su modalidad, experiencia y especialidades.
//
// Sin esto un empleado recien registrado no tenia fila en
// empleo.perfiles_empleado y todo lo que la busca (disponibilidad, ficha en el
// buscador) respondia 404.
type PerfilRegistro struct {
	core, empleo, catalogo *ClienteUpstream
	cat                    *Catalogo
}

// NuevoPerfilRegistro crea el servicio sobre Core, Empleo y Catalogo.
func NuevoPerfilRegistro(core, empleo, catalogo *ClienteUpstream, cat *Catalogo) *PerfilRegistro {
	return &PerfilRegistro{core: core, empleo: empleo, catalogo: catalogo, cat: cat}
}

type filaNombre struct {
	Id     int    `json:"Id"`
	Nombre string `json:"Nombre"`
}

var sinTildes = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ñ", "n", "ü", "u")

// normalizar compara nombres de catalogo sin mayusculas, tildes ni espacios
// sobrantes: el front escribe "Cuidado de ninos" y la base "Cuidado de niños".
func normalizar(s string) string {
	return strings.Join(strings.Fields(sinTildes.Replace(strings.ToLower(s))), " ")
}

// idPorNombre busca en un listado de catalogo el id cuyo nombre coincide.
func idPorNombre(ctx context.Context, cliente *ClienteUpstream, recurso, nombre string) (int, error) {
	var filas []filaNombre
	if err := cliente.Get(ctx, recurso, sinLimite(), &filas); err != nil {
		return 0, err
	}
	for _, f := range filas {
		if normalizar(f.Nombre) == normalizar(nombre) {
			return f.Id, nil
		}
	}
	return 0, models.Upstream(cliente.Servicio(), fmt.Errorf("%s no tiene la fila %q; hay que sembrarla", recurso, nombre))
}

// IDGenero traduce el genero del front al catalogo, que solo tiene Masculino,
// Femenino y Otro: "No binario" y "Prefiero no decirlo" van a Otro.
func (s *PerfilRegistro) IDGenero(ctx context.Context, genero string) (int, error) {
	nombre := "Otro"
	switch normalizar(genero) {
	case "femenino":
		nombre = "Femenino"
	case "masculino":
		nombre = "Masculino"
	}
	return idPorNombre(ctx, s.catalogo, "generos", nombre)
}

// ValidarFechaNacimiento acepta YYYY-MM-DD en el pasado y la devuelve en el
// formato que espera el backend.
func ValidarFechaNacimiento(fecha string) (string, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(fecha))
	if err != nil || !t.Before(time.Now()) {
		return "", models.Validacion("La fecha de nacimiento no es valida.").ConCampo("fechaNacimiento", "Usa el formato AAAA-MM-DD.")
	}
	hoy := hoyColombia()
	edad := hoy.Year() - t.Year()
	if hoy.YearDay() < t.YearDay() {
		edad--
	}
	if edad < EdadMin || edad > EdadMax {
		return "", invalido("fechaNacimiento", fmt.Sprintf("Para registrarte debes tener entre %d y %d anos.", EdadMin, EdadMax))
	}
	return t.Format(time.RFC3339), nil
}

// nivelPorAnios da el nivel del catalogo segun los anos de experiencia, que
// ahora son un numero aparte: la descripcion libre ya no los altera.
func nivelPorAnios(anios int) string {
	switch {
	case anios >= 5:
		return "experto"
	case anios >= 1:
		return "intermedio"
	default:
		return "sin_experiencia"
	}
}

// validarAnios exige un numero de anos de experiencia razonable.
func validarAnios(a *int) error {
	if a != nil && (*a < 0 || *a > 60) {
		return invalido("aniosExperiencia", "Los anos de experiencia van de 0 a 60.")
	}
	return nil
}

// modalidades valida todas las modalidades elegidas y devuelve la lista para
// la columna modalidades (sin repetidas, en el orden elegido) y el id de la
// primera para id_modalidad_trabajo, que la base exige. Antes se guardaba solo
// la primera y el resto se perdia.
func (s *PerfilRegistro) modalidades(ctx context.Context, elegidas []models.Modalidad) (string, int, error) {
	vistas := map[models.Modalidad]bool{}
	var lista []string
	primera := 0
	for _, m := range elegidas {
		id, err := s.cat.IDModalidad(ctx, m)
		if err != nil {
			return "", 0, err
		}
		if vistas[m] {
			continue
		}
		vistas[m] = true
		lista = append(lista, string(m))
		if primera == 0 {
			primera = id
		}
	}
	if primera == 0 {
		id, err := s.cat.IDModalidad(ctx, models.ModalidadJornadaCompl)
		return "", id, err
	}
	return strings.Join(lista, ","), primera, nil
}

// Completar guarda los datos opcionales del registro. Cada parte es
// independiente: un fallo no deshace la cuenta, que ya existe y es valida, y
// se devuelve para dejar constancia en el log.
func (s *PerfilRegistro) Completar(ctx context.Context, idUsuario int, p models.PeticionRegistro) error {
	var errs []error
	if strings.TrimSpace(p.Documento) != "" {
		errs = append(errs, s.documento(ctx, idUsuario, p))
	}
	if p.Rol == models.RolEmpleado {
		errs = append(errs, s.perfilEmpleo(ctx, idUsuario, p))
	}
	return errors.Join(errs...)
}

// DocumentoRegistrado indica si el numero ya pertenece a otra cuenta. El numero
// es unico en la base: sin esta comprobacion la cuenta se creaba igual y el
// documento se descartaba, dejando dos cuentas para la misma persona.
func (s *PerfilRegistro) DocumentoRegistrado(ctx context.Context, numero string) (bool, error) {
	var filas []refAnidada
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"NumeroDocumento": strings.TrimSpace(numero)}))
	o.Query.Set("limit", "1")
	if err := s.core.Get(ctx, "documentos_identidad", o, &filas); err != nil {
		return false, err
	}
	return len(filas) > 0, nil
}

func (s *PerfilRegistro) documento(ctx context.Context, idUsuario int, p models.PeticionRegistro) error {
	tipo := "pasaporte"
	if n := normalizar(p.Nacionalidad); n == "" || n == "colombiana" {
		tipo = "cedula"
	}
	idTipo, err := idPorNombre(ctx, s.core, "tipo_documento", tipo)
	if err != nil {
		return err
	}
	var creado map[string]any
	return s.core.Post(ctx, "documentos_identidad", map[string]any{
		"IdUsuarios":      map[string]any{"Id": idUsuario},
		"IdTipoDocumento": map[string]any{"Id": idTipo},
		"NumeroDocumento": strings.TrimSpace(p.Documento),
		"Activo":          true,
	}, &creado)
}

func (s *PerfilRegistro) perfilEmpleo(ctx context.Context, idUsuario int, p models.PeticionRegistro) error {
	if err := validarAnios(p.AniosExperiencia); err != nil {
		return err
	}
	anios := 0
	if p.AniosExperiencia != nil {
		anios = *p.AniosExperiencia
	}
	idNivel, err := idPorNombre(ctx, s.catalogo, "niveles_experiencia", nivelPorAnios(anios))
	if err != nil {
		return err
	}
	lista, idModalidad, err := s.modalidades(ctx, p.Modalidades)
	if err != nil {
		return err
	}
	idTurno, err := idPorNombre(ctx, s.catalogo, "turnos", "completo")
	if err != nil {
		return err
	}

	fila := map[string]any{
		"IdUsuarios":         idUsuario,
		"IdNivelExperiencia": idNivel,
		"AniosExperiencia":   anios,
		"TarifaNegociable":   true,
		"IdModalidadTrabajo": idModalidad,
		"Modalidades":        lista,
		"IdTurnoPreferido":   idTurno,
		"HvVisible":          true,
		"AparecerBusquedas":  true,
		"Activo":             true,
	}
	if bio := strings.TrimSpace(p.Experiencia); bio != "" {
		fila["Bio"] = bio
	}
	if p.DistanciaKm > 0 {
		fila["DistanciaMaxKm"] = int(p.DistanciaKm)
	}
	if b := strings.TrimSpace(p.Barrio); b != "" {
		fila["BarrioZona"] = b
	}
	var perfil struct {
		Id int `json:"Id"`
	}
	if err := s.empleo.Post(ctx, "perfiles_empleado", fila, &perfil); err != nil {
		return err
	}
	if perfil.Id == 0 {
		return models.Upstream("empleo", fmt.Errorf("el alta del perfil no devolvio su id"))
	}
	return s.especialidades(ctx, perfil.Id, p.Especialidades)
}

// ActualizarBio cambia la descripcion publica del empleado. Quien no tiene
// perfil de empleo (un empleador) no tiene descripcion: no se hace nada.
func (s *PerfilRegistro) ActualizarBio(ctx context.Context, idUsuario int, bio string) error {
	idPerfil, err := s.idPerfilEmpleo(ctx, idUsuario)
	if err != nil || idPerfil == 0 {
		return err
	}
	_, err = s.empleo.Parchear(ctx, "perfiles_empleado/"+strconv.Itoa(idPerfil), func(f map[string]any) error {
		f["Bio"] = bio
		return nil
	})
	return err
}

// idPerfilEmpleo devuelve el id del perfil de empleo del usuario, o 0 si no tiene.
func (s *PerfilRegistro) idPerfilEmpleo(ctx context.Context, idUsuario int) (int, error) {
	var filas []filaPerfil
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdUsuarios": strconv.Itoa(idUsuario)}))
	o.Query.Set("limit", "1")
	if err := s.empleo.Get(ctx, "perfiles_empleado", o, &filas); err != nil || len(filas) == 0 {
		return 0, err
	}
	return filas[0].Id, nil
}

// FijarEspecialidades deja enlazadas exactamente las elegidas: borra las que
// sobran y crea las que faltan. Los nombres se validan antes de tocar nada.
func (s *PerfilRegistro) FijarEspecialidades(ctx context.Context, idUsuario int, elegidas []string) error {
	idPerfil, err := s.idPerfilEmpleo(ctx, idUsuario)
	if err != nil || idPerfil == 0 {
		return err
	}
	var catalogo []filaNombre
	if err := s.empleo.Get(ctx, "especialidades", sinLimite(), &catalogo); err != nil {
		return err
	}
	quiero := map[int]bool{}
	for _, e := range elegidas {
		id := idEspecialidad(catalogo, e)
		if id == 0 {
			return models.Validacion(fmt.Sprintf("La especialidad %q no existe.", e)).ConCampo("especialidades", "No existe.")
		}
		quiero[id] = true
	}

	var enlaces []filaPerfilEspecialidad
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdPerfilesEmpleado": strconv.Itoa(idPerfil)}))
	o.Query.Set("limit", "100")
	if err := s.empleo.Get(ctx, "tr_perfil_especialidades", o, &enlaces); err != nil {
		return err
	}
	var errs []error
	for _, e := range enlaces {
		if quiero[e.IdEspecialidades.Id] {
			delete(quiero, e.IdEspecialidades.Id) // ya enlazada
			continue
		}
		errs = append(errs, s.empleo.Delete(ctx, "tr_perfil_especialidades/"+strconv.Itoa(e.Id)))
	}
	for id := range quiero {
		var enlace map[string]any
		errs = append(errs, s.empleo.Post(ctx, "tr_perfil_especialidades", map[string]any{
			"IdPerfilesEmpleado": map[string]any{"Id": idPerfil},
			"IdEspecialidades":   map[string]any{"Id": id},
			"Activo":             true,
		}, &enlace))
	}
	return errors.Join(errs...)
}

// idEspecialidad busca una especialidad del catalogo por el nombre que usa el
// front: igual sin tildes ni mayusculas, o como comienzo del nombre de la base
// ("Cocina" -> "Cocina y alimentacion"). Devuelve 0 si no existe.
func idEspecialidad(catalogo []filaNombre, nombre string) int {
	id := 0
	for _, c := range catalogo {
		if normalizar(c.Nombre) == normalizar(nombre) {
			return c.Id
		}
		if id == 0 && strings.HasPrefix(normalizar(c.Nombre), normalizar(nombre)+" ") {
			id = c.Id
		}
	}
	return id
}

// especialidades enlaza las elegidas con el catalogo de empleo. Se acepta que
// el nombre del front sea el comienzo del de la base ("Cocina" -> "Cocina y
// alimentacion"); las que no existen se informan.
func (s *PerfilRegistro) especialidades(ctx context.Context, idPerfil int, elegidas []string) error {
	if len(elegidas) == 0 {
		return nil
	}
	var catalogo []filaNombre
	if err := s.empleo.Get(ctx, "especialidades", sinLimite(), &catalogo); err != nil {
		return err
	}
	var errs []error
	for _, e := range elegidas {
		id := idEspecialidad(catalogo, e)
		if id == 0 {
			errs = append(errs, fmt.Errorf("especialidad %q no existe en empleo.especialidades", e))
			continue
		}
		var enlace map[string]any
		errs = append(errs, s.empleo.Post(ctx, "tr_perfil_especialidades", map[string]any{
			"IdPerfilesEmpleado": map[string]any{"Id": idPerfil},
			"IdEspecialidades":   map[string]any{"Id": id},
			"Activo":             true,
		}, &enlace))
	}
	return errors.Join(errs...)
}

// FijarDocumento guarda el documento del usuario desde su perfil. Si el numero
// ya es suyo no hace nada (el asistente se puede repetir); si es de otra
// cuenta responde conflicto.
func (s *PerfilRegistro) FijarDocumento(ctx context.Context, idUsuario int, nacionalidad, numero string) error {
	var filas []struct {
		IdUsuarios *refAnidada `json:"IdUsuarios"`
	}
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"NumeroDocumento": strings.TrimSpace(numero)}))
	o.Query.Set("limit", "1")
	if err := s.core.Get(ctx, "documentos_identidad", o, &filas); err != nil {
		return err
	}
	if len(filas) > 0 {
		if filas[0].IdUsuarios != nil && filas[0].IdUsuarios.Id == idUsuario {
			return nil
		}
		return models.Conflicto("Ya existe una cuenta con ese numero de documento.").ConCampo("documento", "Ya registrado.")
	}
	return s.documento(ctx, idUsuario, models.PeticionRegistro{Nacionalidad: nacionalidad, Documento: numero})
}

// ActualizarEmpleo aplica al perfil de empleo lo que el asistente pide despues
// de crear la cuenta (experiencia, modalidad, distancia, barrio). Si el
// empleado aun no tiene perfil se crea; un empleador no tiene y no se toca.
func (s *PerfilRegistro) ActualizarEmpleo(ctx context.Context, idUsuario int, rol models.Rol, p models.PeticionRegistro) error {
	idPerfil, err := s.idPerfilEmpleo(ctx, idUsuario)
	if err != nil {
		return err
	}
	if idPerfil == 0 {
		if rol != models.RolEmpleado {
			return nil
		}
		return s.perfilEmpleo(ctx, idUsuario, p)
	}
	cambios := map[string]any{}
	if err := validarAnios(p.AniosExperiencia); err != nil {
		return err
	}
	if strings.TrimSpace(p.Experiencia) != "" {
		cambios["Bio"] = strings.TrimSpace(p.Experiencia)
	}
	if p.AniosExperiencia != nil {
		idNivel, err := idPorNombre(ctx, s.catalogo, "niveles_experiencia", nivelPorAnios(*p.AniosExperiencia))
		if err != nil {
			return err
		}
		cambios["IdNivelExperiencia"] = idNivel
		cambios["AniosExperiencia"] = *p.AniosExperiencia
	}
	if len(p.Modalidades) > 0 {
		lista, idModalidad, err := s.modalidades(ctx, p.Modalidades)
		if err != nil {
			return err
		}
		cambios["IdModalidadTrabajo"] = idModalidad
		cambios["Modalidades"] = lista
	}
	if p.DistanciaKm > 0 {
		cambios["DistanciaMaxKm"] = int(p.DistanciaKm)
	}
	if b := strings.TrimSpace(p.Barrio); b != "" {
		cambios["BarrioZona"] = b
	}
	if len(cambios) == 0 {
		return nil
	}
	return s.empleo.Fijar(ctx, "perfiles_empleado/"+strconv.Itoa(idPerfil), cambios)
}

// empleoDesdeCambios lee del PUT de perfil (JSON suelto) los campos del perfil
// de empleo. Devuelve false si no viene ninguno.
func empleoDesdeCambios(cambios map[string]any) (models.PeticionRegistro, bool) {
	var p models.PeticionRegistro
	hay := false
	if v, ok := cambios["experiencia"].(string); ok {
		p.Experiencia, hay = v, true
	}
	if v, ok := cambios["barrio"].(string); ok {
		p.Barrio, hay = v, true
	}
	if v, ok := cambios["distanciaKm"].(float64); ok {
		p.DistanciaKm, hay = v, true
	}
	if v, ok := cambios["aniosExperiencia"].(float64); ok {
		a := int(v)
		p.AniosExperiencia, hay = &a, true
	}
	if lista, ok := cambios["modalidades"].([]any); ok {
		hay = true
		for _, m := range lista {
			if s, ok := m.(string); ok {
				p.Modalidades = append(p.Modalidades, models.Modalidad(s))
			}
		}
	}
	return p, hay
}
