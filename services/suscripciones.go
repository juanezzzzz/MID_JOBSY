package services

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"api_MID/models"
)

// Suscripciones implementa los planes y el alta de suscripcion.
//
// El backend no activa, renueva ni vence nada: auto_renovar es un booleano que
// nadie lee. Aqui al menos se fija el estado, se calcula la fecha de
// renovacion y se impide tener dos suscripciones activas a la vez.
type Suscripciones struct {
	susc     *ClienteUpstream
	catalogo *Catalogo
	avisos   *Notificaciones
}

// ConAvisos avisa al activar un plan (MID#61).
func (s *Suscripciones) ConAvisos(n *Notificaciones) *Suscripciones {
	s.avisos = n
	return s
}

// NuevoSuscripciones crea el servicio de suscripciones sobre su upstream y el
// catalogo.
func NuevoSuscripciones(s *ClienteUpstream, cat *Catalogo) *Suscripciones {
	return &Suscripciones{susc: s, catalogo: cat}
}

type filaPlan struct {
	Id            int     `json:"Id"`
	Nombre        string  `json:"Nombre"`
	PrecioMensual float64 `json:"PrecioMensual"`
	PrecioAnual   float64 `json:"PrecioAnual"`
	Descripcion   string  `json:"Descripcion"`
	Activo        bool    `json:"Activo"`
}

type filaSuscripcion struct {
	Id          int         `json:"Id"`
	IdUsuarios  int         `json:"IdUsuarios"`
	IdPlanes    *refAnidada `json:"IdPlanes"`
	IdEstado    int         `json:"IdEstado"`
	InicioEn    string      `json:"InicioEn"`
	FinEn       string      `json:"FinEn"`
	AutoRenovar bool        `json:"AutoRenovar"`
	Activo      bool        `json:"Activo"`
}

// vigencia aplica la regla demo de MID#33 a una suscripcion activa: el cobro
// ficticio siempre se aprueba, asi que con auto-renovacion se corre el fin
// de mes en mes hasta pasar ahora; sin ella, vencida. cambio dice si hay que
// guardar algo.
func vigencia(fin time.Time, autoRenovar bool, ahora time.Time) (nuevoFin time.Time, vencida, cambio bool) {
	if ahora.Before(fin) {
		return fin, false, false
	}
	if !autoRenovar {
		return fin, true, true
	}
	for !ahora.Before(fin) {
		fin = fin.AddDate(0, 1, 0)
	}
	return fin, false, true
}

// tierDesdeNombre deduce el nivel del plan, que la base no guarda como tal
// pero el frontend tipa como 'gratis' | 'basico' | 'premium'.
func tierDesdeNombre(nombre string) string {
	n := strings.ToLower(nombre)
	switch {
	case strings.Contains(n, "premium"), strings.Contains(n, "pro"):
		return "premium"
	case strings.Contains(n, "basic"), strings.Contains(n, "basico"):
		return "basico"
	default:
		return "gratis"
	}
}

// Planes devuelve el catalogo de planes de suscripcion con sus beneficios.
func (s *Suscripciones) Planes(ctx context.Context) ([]models.Plan, error) {
	var filas []filaPlan
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"Activo": "true"}))
	o.Query.Set("limit", "100")
	o.Query.Set("sortby", "Id")
	o.Query.Set("order", "asc")
	if err := s.susc.Get(ctx, "planes", o, &filas); err != nil {
		return nil, err
	}

	out := make([]models.Plan, 0, len(filas))
	for _, f := range filas {
		tier := tierDesdeNombre(f.Nombre)
		out = append(out, models.Plan{
			ID:            strconv.Itoa(f.Id),
			Nombre:        f.Nombre,
			Tier:          tier,
			PrecioMensual: f.PrecioMensual,
			// plan_features existe como tabla pero sin datos de semilla; la
			// descripcion es lo unico que hay hoy.
			Beneficios: beneficiosDe(f.Descripcion),
			Destacado:  tier == "premium",
		})
	}
	return out, nil
}

// beneficiosDe parte la descripcion del plan en vinetas.
func beneficiosDe(desc string) []string {
	desc = strings.TrimSpace(desc)
	if desc == "" {
		return []string{}
	}
	var out []string
	for _, p := range strings.Split(desc, ".") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{desc}
	}
	return out
}

// Mia devuelve la suscripcion vigente del usuario, o nil si no tiene.
func (s *Suscripciones) Mia(ctx context.Context, idUsuario string) (*models.Suscripcion, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}

	var filas []filaSuscripcion
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdUsuarios": strconv.Itoa(id),
		"Activo":     "true",
	}))
	o.Query.Set("limit", "1")
	o.Query.Set("sortby", "Id")
	o.Query.Set("order", "desc")
	if err := s.susc.Get(ctx, "usuarios_suscripciones", o, &filas); err != nil {
		return nil, err
	}
	if len(filas) == 0 {
		return nil, nil
	}

	f := filas[0]
	// Activo no basta: un plan con FinEn pasado se renueva o vence al leerlo,
	// para que el perfil y el cobro vean el mismo estado.
	if fin, err := time.Parse(time.RFC3339, f.FinEn); err == nil {
		nuevoFin, vencida, cambio := vigencia(fin, f.AutoRenovar, time.Now().UTC())
		switch {
		case vencida:
			if err := s.terminar(ctx, f.Id, "expirada"); err != nil {
				return nil, err
			}
			return nil, nil
		case cambio:
			f.FinEn = nuevoFin.Format(time.RFC3339)
			if err := s.susc.Fijar(ctx, "usuarios_suscripciones/"+strconv.Itoa(f.Id), map[string]any{"FinEn": f.FinEn}); err != nil {
				return nil, err
			}
		}
	}
	idPlan := ""
	if f.IdPlanes != nil {
		idPlan = strconv.Itoa(f.IdPlanes.Id)
	}
	return &models.Suscripcion{
		ID:              strconv.Itoa(f.Id),
		UsuarioID:       strconv.Itoa(f.IdUsuarios),
		PlanID:          idPlan,
		Activa:          f.Activo,
		FechaInicio:     f.InicioEn,
		FechaRenovacion: f.FinEn,
		AutoRenovar:     f.AutoRenovar,
		Demo:            true,
	}, nil
}

// Suscribir da de alta una suscripcion mensual.
//
// Modo demo: no hay cobro real y el ficticio siempre se aprueba. Se renueva
// sola cada mes (ver vigencia). Cambiar de plan crea la nueva y despues
// cierra la anterior; si el cierre falla se deshace la nueva, asi que nunca
// quedan dos activas ni se pierde la anterior.
func (s *Suscripciones) Suscribir(ctx context.Context, idUsuario, idPlan string) (*models.Suscripcion, error) {
	usuario, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	plan, err := IDNumerico(idPlan)
	if err != nil {
		return nil, models.Validacion("Identificador de plan invalido.").ConCampo("planId", "Invalido.")
	}

	var planes []filaPlan
	op := &OpcionesUpstream{Query: map[string][]string{}}
	op.Query.Set("query", QueryBeego(map[string]string{"Id": strconv.Itoa(plan)}))
	op.Query.Set("limit", "1")
	if err := s.susc.Get(ctx, "planes", op, &planes); err != nil {
		return nil, err
	}
	if len(planes) == 0 || !planes[0].Activo {
		return nil, models.NoEncontrado("ese plan")
	}

	// Sin saber cual es la vigente no se puede garantizar una sola activa.
	previa, err := s.Mia(ctx, idUsuario)
	if err != nil {
		return nil, err
	}
	if previa != nil && previa.PlanID == strconv.Itoa(plan) {
		return previa, nil // reintento o doble clic: ya tiene ese plan
	}

	idEstado, err := s.catalogo.IDEstado(ctx, "suscripcion", "activa")
	if err != nil {
		return nil, err
	}

	ahora := time.Now().UTC()
	cuerpo := map[string]any{
		"IdUsuarios":             usuario,
		"IdPlanes":               map[string]any{"Id": plan},
		"IdModalidadSuscripcion": 1,
		"IdEstado":               idEstado,
		"InicioEn":               ahora.Format(time.RFC3339),
		"FinEn":                  ahora.AddDate(0, 1, 0).Format(time.RFC3339),
		"AutoRenovar":            true,
		"Activo":                 true,
	}
	var creada filaSuscripcion
	if err := s.susc.Post(ctx, "usuarios_suscripciones", cuerpo, &creada); err != nil {
		return nil, err // la anterior sigue intacta
	}
	if previa != nil {
		idPrevia, _ := strconv.Atoi(previa.ID)
		if err := s.terminar(ctx, idPrevia, "cancelada"); err != nil {
			if errDeshacer := s.terminar(ctx, creada.Id, "cancelada"); errDeshacer != nil {
				slog.Error("cambio de plan a medias: dos suscripciones activas", "usuario", usuario, "nueva", creada.Id, "error", errDeshacer)
			}
			return nil, models.Upstream("suscripciones", fmt.Errorf("no se pudo cerrar el plan anterior: %w", err))
		}
	}

	if s.avisos != nil {
		if err := s.avisos.Crear(ctx, usuario, EvSuscripcion, "Plan activado",
			"Tu plan "+planes[0].Nombre+" esta activo (cobro de demostracion).", "/app/planes"); err != nil {
			slog.Warn("no se pudo avisar la suscripcion", "usuario", usuario, "error", err)
		}
	}
	return &models.Suscripcion{
		ID:              strconv.Itoa(creada.Id),
		UsuarioID:       idUsuario,
		PlanID:          idPlan,
		Activa:          true,
		FechaInicio:     ahora.Format(time.RFC3339),
		FechaRenovacion: ahora.AddDate(0, 1, 0).Format(time.RFC3339),
		AutoRenovar:     true,
		Demo:            true,
	}, nil
}

// terminar deja inactiva una suscripcion con el estado dado (cancelada o
// expirada).
func (s *Suscripciones) terminar(ctx context.Context, id int, estado string) error {
	idEstado, err := s.catalogo.IDEstado(ctx, "suscripcion", estado)
	if err != nil {
		return err
	}
	return s.susc.Fijar(ctx, "usuarios_suscripciones/"+strconv.Itoa(id), map[string]any{
		"IdEstado":    idEstado,
		"AutoRenovar": false,
		"Activo":      false,
	})
}

// ---- Soporte ----

// Soporte expone los reportes del usuario.
