package services

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"api_MID/models"
)

// ---- Resenas ----

// Resenas gestiona las valoraciones entre empleador y empleado.
//
// El frontend guardaba las resenas en localStorage, asi que solo las veia
// quien las escribia. La tabla empleo.resenas existe y ademas hay columnas
// rating_promedio y total_resenas en perfiles_empleado que nadie actualizaba:
// aqui se recalculan al publicar.
type Resenas struct {
	empleo   *ClienteUpstream
	catalogo *Catalogo
	avisos   *Notificaciones

	// cerrojos serializa las resenas de un mismo autor sobre una misma
	// contratacion: dos envios a la vez pasaban los dos la comprobacion.
	cerrojos Cerrojos
}

// NuevoResenas crea el servicio de resenas sobre el upstream de empleo y el
// catalogo.
func NuevoResenas(empleo *ClienteUpstream, cat *Catalogo) *Resenas {
	return &Resenas{empleo: empleo, catalogo: cat}
}

// ConAvisos avisa al valorado de cada resena nueva (MID#61).
func (s *Resenas) ConAvisos(n *Notificaciones) *Resenas {
	s.avisos = n
	return s
}

type filaResena struct {
	Id              int         `json:"Id"`
	IdPostulaciones *refAnidada `json:"IdPostulaciones"`
	IdReviewer      int         `json:"IdReviewer"`
	IdReviewed      int         `json:"IdReviewed"`
	Calificacion    float64     `json:"Calificacion"`
	Comentario      string      `json:"Comentario"`
	IdTipo          int         `json:"IdTipo"`
	Activo          bool        `json:"Activo"`
	CreadoEn        string      `json:"CreadoEn"`
}

// PeticionResena es lo que manda la ficha del empleado.
type PeticionResena struct {
	// SobreUsuarioID es a quien se valora.
	SobreUsuarioID string  `json:"sobreUsuarioId"`
	PostulacionID  string  `json:"postulacionId,omitempty"`
	Calificacion   float64 `json:"calificacion"`
	Comentario     string  `json:"comentario"`
}

// De devuelve las resenas recibidas por un usuario.
func (s *Resenas) De(ctx context.Context, idUsuario string) ([]models.Resena, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}

	var filas []filaResena
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdReviewed": strconv.Itoa(id),
		"Activo":     "true",
	}))
	o.Query.Set("limit", "200")
	o.Query.Set("sortby", "Id")
	o.Query.Set("order", "desc")
	if err := s.empleo.Get(ctx, "resenas", o, &filas); err != nil {
		return nil, err
	}

	out := make([]models.Resena, 0, len(filas))
	for _, f := range filas {
		out = append(out, models.Resena{
			ID:        strconv.Itoa(f.Id),
			Autor:     strconv.Itoa(f.IdReviewer),
			Estrellas: f.Calificacion,
			Texto:     f.Comentario,
			Fecha:     f.CreadoEn,
		})
	}
	return out, nil
}

// Publicar deja una resena y actualiza el promedio del valorado.
//
// Solo se puede valorar a alguien con quien se ha trabajado: sin esa
// comprobacion cualquiera podria hundir la reputacion de otro.
func (s *Resenas) Publicar(ctx context.Context, idAutor string, p PeticionResena) (*models.Resena, error) {
	autor, err := IDNumerico(idAutor)
	if err != nil {
		return nil, err
	}
	sobre, err := IDNumerico(p.SobreUsuarioID)
	if err != nil {
		return nil, models.Validacion("Identificador de usuario invalido.").
			ConCampo("sobreUsuarioId", "Invalido.")
	}
	if autor == sobre {
		return nil, models.Validacion("No puedes valorarte a ti mismo.").ConCampo("sobreUsuarioId", "Eres tu.")
	}
	if p.Calificacion < 1 || p.Calificacion > 5 {
		return nil, models.Validacion("La calificacion debe estar entre 1 y 5.").
			ConCampo("calificacion", "Entre 1 y 5.")
	}
	if err := ValidarTexto("comentario", "El comentario", p.Comentario, 0, 500); err != nil {
		return nil, err
	}
	if strings.TrimSpace(p.Comentario) == "" {
		return nil, models.Validacion("Escribe un comentario.").ConCampo("comentario", "Obligatorio.")
	}

	idPost, soyEmpleador, err := s.postulacionCompartida(ctx, autor, sobre, p.PostulacionID)
	if err != nil {
		return nil, err
	}

	// Una resena por autor y contratacion (MID#52); el indice unico de la
	// base lo respalda si dos instancias coinciden.
	l := s.cerrojos.De(strconv.Itoa(idPost) + "|" + strconv.Itoa(autor))
	l.Lock()
	defer l.Unlock()
	var previas []filaResena
	op := &OpcionesUpstream{Query: map[string][]string{}}
	op.Query.Set("query", QueryBeego(map[string]string{
		"IdPostulaciones": strconv.Itoa(idPost), "IdReviewer": strconv.Itoa(autor), "Activo": "true"}))
	op.Query.Set("limit", "1")
	if err := s.empleo.Get(ctx, "resenas", op, &previas); err != nil {
		return nil, err
	}
	if len(previas) > 0 {
		return nil, models.Conflicto("Ya dejaste una resena de este servicio.")
	}

	// El contexto 'resena' distingue quien valora a quien.
	nombreTipo := "empleador_a_empleado"
	if !soyEmpleador {
		nombreTipo = "empleado_a_empleador"
	}
	idTipo, err := s.catalogo.IDTipo(ctx, "resena", nombreTipo)
	if err != nil {
		return nil, err
	}

	cuerpo := map[string]any{
		"IdPostulaciones": map[string]any{"Id": idPost},
		"IdReviewer":      autor,
		"IdReviewed":      sobre,
		"Calificacion":    p.Calificacion,
		"Comentario":      strings.TrimSpace(p.Comentario),
		"IdTipo":          idTipo,
		"Activo":          true,
	}
	var creada filaResena
	if err := s.empleo.Post(ctx, "resenas", cuerpo, &creada); err != nil {
		return nil, err
	}

	// El promedio del perfil se recalcula: las columnas existen y nadie las
	// mantenia, asi que mostraban siempre cero.
	_ = s.recalcularPromedio(ctx, sobre)
	if s.avisos != nil {
		if err := s.avisos.Crear(ctx, sobre, EvResenaRecibida, "Recibiste una resena",
			fmt.Sprintf("Te calificaron con %g de 5 estrellas.", p.Calificacion), "/app/perfil"); err != nil {
			slog.Warn("no se pudo avisar la resena", "resena", creada.Id, "error", err)
		}
	}

	return &models.Resena{
		ID:        strconv.Itoa(creada.Id),
		Autor:     strconv.Itoa(autor),
		Estrellas: p.Calificacion,
		Texto:     strings.TrimSpace(p.Comentario),
	}, nil
}

// postulacionCompartida busca una contratacion COMPLETADA entre autor y
// valorado (en cualquiera de los dos papeles) y devuelve su postulacion y si
// el autor era el empleador. Se consulta por participantes: antes se leian
// las primeras 500 contrataciones de todo el sistema y no se miraba el estado,
// asi que se podia resenar antes de terminar el servicio.
func (s *Resenas) postulacionCompartida(ctx context.Context, autor, sobre int, preferida string) (int, bool, error) {
	idCompletada, err := s.catalogo.IDEstado(ctx, "contratacion", "completada")
	if err != nil {
		return 0, false, err
	}
	deseada, _ := strconv.Atoi(strings.TrimSpace(preferida))
	encontrada, soyEmpleador, alguna := 0, false, false
	for _, par := range [][2]int{{autor, sobre}, {sobre, autor}} {
		var cs []filaContratacion
		o := &OpcionesUpstream{Query: map[string][]string{}}
		o.Query.Set("query", QueryBeego(map[string]string{
			"IdEmpleador": strconv.Itoa(par[0]), "IdEmpleado": strconv.Itoa(par[1]), "Activo": "true"}))
		o.Query.Set("limit", "1000")
		if err := s.empleo.Get(ctx, "contrataciones", o, &cs); err != nil {
			return 0, false, err
		}
		for _, c := range cs {
			if c.IdPostulaciones == nil {
				continue
			}
			alguna = true
			if c.IdEstado != idCompletada {
				continue
			}
			if deseada > 0 && c.IdPostulaciones.Id == deseada {
				return deseada, par[0] == autor, nil
			}
			if encontrada == 0 {
				encontrada, soyEmpleador = c.IdPostulaciones.Id, par[0] == autor
			}
		}
	}
	if encontrada == 0 {
		if alguna {
			return 0, false, models.Conflicto("Podras dejar la resena cuando el servicio este finalizado.")
		}
		return 0, false, models.Prohibido("Solo puedes valorar a alguien con quien hayas trabajado.")
	}
	return encontrada, soyEmpleador, nil
}

// recalcularPromedio actualiza rating_promedio y total_resenas del perfil.
func (s *Resenas) recalcularPromedio(ctx context.Context, idUsuario int) error {
	var resenas []filaResena
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdReviewed": strconv.Itoa(idUsuario),
		"Activo":     "true",
	}))
	o.Query.Set("limit", "1000")
	if err := s.empleo.Get(ctx, "resenas", o, &resenas); err != nil {
		return err
	}
	if len(resenas) == 0 {
		return nil
	}

	suma := 0.0
	for _, r := range resenas {
		suma += r.Calificacion
	}
	promedio := redondear(suma/float64(len(resenas)), 2)

	var perfiles []filaPerfil
	op := &OpcionesUpstream{Query: map[string][]string{}}
	op.Query.Set("query", QueryBeego(map[string]string{"IdUsuarios": strconv.Itoa(idUsuario)}))
	op.Query.Set("limit", "1")
	if err := s.empleo.Get(ctx, "perfiles_empleado", op, &perfiles); err != nil || len(perfiles) == 0 {
		return err
	}
	p := perfiles[0]

	return s.empleo.Fijar(ctx, "perfiles_empleado/"+strconv.Itoa(p.Id), map[string]any{
		"RatingPromedio": promedio,
		"TotalResenas":   len(resenas),
	})
}

// ---- Notificaciones ----

// Notificaciones es la bandeja de avisos del usuario.
