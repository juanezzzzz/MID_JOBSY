package services

import (
	"context"
	"sort"
	"strings"
)

// Filtros de los buscadores (MID#57). Antes el Front pedia 50 resultados y
// filtraba en el navegador: con mas datos se perdian coincidencias y la
// paginacion mentia. Ahora se filtra aqui y se pagina despues.
//
// Reglas de coincidencia (decision registrada en MID#57):
//   - oficio: la especialidad (empleados) o etiqueta (ofertas) contiene el
//     oficio, o al reves, sin tildes ni mayusculas.
//   - empleados por semana: disponibilidad activa TODOS los dias elegidos, con
//     al menos `horas` horas ese dia (sumando sus franjas).
//   - ofertas por semana: la oferta trabaja AL MENOS UNO de los dias elegidos
//     (igual que el calculo del pago de la semana en el Front).

// FiltroEmpleados son los filtros del buscador de empleados.
type FiltroEmpleados struct {
	Busqueda string
	Oficio   string
	Dias     []string // lun, mar, ...
	Horas    int      // horas por dia; 0 = cualquiera
}

// DiasValidos limpia una lista "lun,mar" y descarta lo que no es un dia.
func DiasValidos(lista string) []string {
	var out []string
	for _, d := range strings.Split(lista, ",") {
		d = strings.ToLower(strings.TrimSpace(d))
		if contiene(DiasHorario, d) && !contiene(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// coincideOficio compara un oficio con una lista de especialidades o etiquetas.
func coincideOficio(lista []string, oficio string) bool {
	k := normalizar(oficio)
	if k == "" || k == "todos" {
		return true
	}
	for _, t := range lista {
		if n := normalizar(t); n != "" && (strings.Contains(n, k) || strings.Contains(k, n)) {
			return true
		}
	}
	return false
}

// cubreSemana: el perfil tiene al menos `horas` horas cada uno de los dias.
func cubreSemana(minutosPorDia map[string]int, dias []string, horas int) bool {
	for _, d := range dias {
		m, ok := minutosPorDia[d]
		if !ok || m < horas*60 {
			return false
		}
	}
	return true
}

// diasDeHorario lee los dias de un horario de oferta ("Lun, Mie · 08:00 a 12:00").
func diasDeHorario(horario string) []string {
	m := reHorario.FindStringSubmatch(normalizar(horario))
	if m == nil {
		return nil
	}
	return DiasValidos(m[1])
}

// algunDia: las listas comparten al menos un dia.
func algunDia(a, b []string) bool {
	for _, x := range a {
		if contiene(b, x) {
			return true
		}
	}
	return false
}

// especialidadesPorPerfil lee de una vez los enlaces perfil-especialidad y el
// catalogo, y devuelve los nombres por id de perfil.
func (s *Empleados) especialidadesPorPerfil(ctx context.Context) (map[int][]string, error) {
	var enlaces []filaPerfilEspecialidad
	var todas []filaEspecialidad
	err := EnParalelo(
		func() error {
			o := &OpcionesUpstream{Query: map[string][]string{}}
			o.Query.Set("limit", "20000")
			return s.empleo.Get(ctx, "tr_perfil_especialidades", o, &enlaces)
		},
		func() error {
			o := &OpcionesUpstream{Query: map[string][]string{}}
			o.Query.Set("limit", "500")
			return s.empleo.Get(ctx, "especialidades", o, &todas)
		},
	)
	if err != nil {
		return nil, err
	}
	nombre := make(map[int]string, len(todas))
	for _, e := range todas {
		nombre[e.Id] = e.Nombre
	}
	out := map[int][]string{}
	for _, e := range enlaces {
		if n, ok := nombre[e.IdEspecialidades.Id]; ok {
			out[e.IdPerfilesEmpleado.Id] = append(out[e.IdPerfilesEmpleado.Id], n)
		}
	}
	return out, nil
}

// minutosDisponibles suma, por perfil y dia, los minutos de franjas activas.
func (s *Empleados) minutosDisponibles(ctx context.Context) (map[int]map[string]int, error) {
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"Activo": "true"}))
	o.Query.Set("limit", "20000")
	var filas []filaDisponibilidad
	if err := s.empleo.Get(ctx, "disponibilidad_empleado", o, &filas); err != nil {
		return nil, err
	}
	out := map[int]map[string]int{}
	for _, f := range filas {
		if f.IdPerfilesEmpleado == nil || !reHora.MatchString(hhmm(f.HoraInicio)) || !reHora.MatchString(hhmm(f.HoraFin)) {
			continue
		}
		dia, err := s.catalogo.DiaSemanaDesdeID(ctx, f.IdDiaSemana)
		if err != nil {
			continue
		}
		dur := minutos(hhmm(f.HoraFin)) - minutos(hhmm(f.HoraInicio))
		if dur <= 0 {
			continue
		}
		p := f.IdPerfilesEmpleado.Id
		if out[p] == nil {
			out[p] = map[string]int{}
		}
		out[p][dia] += dur
	}
	return out, nil
}

// hhmm recorta "08:00:00" a "08:00".
func hhmm(h string) string {
	h = strings.TrimSpace(h)
	if len(h) > 5 {
		return h[:5]
	}
	return h
}

// Especialidades devuelve el catalogo de oficios para los filtros del Front,
// en orden alfabetico. Antes se armaba con los primeros 50 resultados.
func (s *Empleados) Especialidades(ctx context.Context) ([]string, error) {
	var todas []filaEspecialidad
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("limit", "500")
	if err := s.empleo.Get(ctx, "especialidades", o, &todas); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(todas))
	for _, e := range todas {
		if n := strings.TrimSpace(e.Nombre); n != "" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}
