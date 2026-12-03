package services

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"api_MID/models"
)

// Colombia no tiene horario de verano: UTC-5 fijo. Se evita depender de la
// base de zonas horarias (tzdata), que la imagen alpine no trae.
var zonaColombia = time.FixedZone("America/Bogota", -5*3600)

// fechaLocal interpreta una fecha de Jobsy_API (RFC3339 en UTC) en hora de
// Colombia. Un pedido de las 20:00 en Yopal es de ese dia, no del siguiente.
func fechaLocal(s string) (time.Time, bool) {
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(f, strings.TrimSpace(s)); err == nil {
			return t.In(zonaColombia), true
		}
	}
	return time.Time{}, false
}

// tramo es un intervalo [Desde, Hasta) de la serie, con su etiqueta.
type tramo struct {
	Etiqueta    string
	Desde, Hasta time.Time
}

// Periodo de analiticas: 7d (7 dias, por dia), 30d (30 dias, por semana) o
// 12m (12 meses calendario, por mes). Todo en hora de Colombia, terminando hoy.
// Devuelve los tramos del periodo y el inicio del periodo anterior equivalente.
func tramosDe(periodo string, ahora time.Time) ([]tramo, time.Time, error) {
	ahora = ahora.In(zonaColombia)
	hoy := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, zonaColombia)
	manana := hoy.AddDate(0, 0, 1)
	var out []tramo
	switch periodo {
	case "7d":
		for i := 6; i >= 0; i-- {
			d := hoy.AddDate(0, 0, -i)
			out = append(out, tramo{d.Format("02/01"), d, d.AddDate(0, 0, 1)})
		}
		return out, hoy.AddDate(0, 0, -13), nil
	case "30d":
		inicio := hoy.AddDate(0, 0, -29)
		for d, n := inicio, 1; d.Before(manana); d, n = d.AddDate(0, 0, 7), n+1 {
			h := d.AddDate(0, 0, 7)
			if h.After(manana) {
				h = manana
			}
			out = append(out, tramo{fmt.Sprintf("S%d (%s)", n, d.Format("02/01")), d, h})
		}
		return out, inicio.AddDate(0, 0, -30), nil
	case "12m":
		mes := time.Date(hoy.Year(), hoy.Month(), 1, 0, 0, 0, 0, zonaColombia)
		nombres := []string{"Ene", "Feb", "Mar", "Abr", "May", "Jun", "Jul", "Ago", "Sep", "Oct", "Nov", "Dic"}
		for i := 11; i >= 0; i-- {
			m := mes.AddDate(0, -i, 0)
			out = append(out, tramo{nombres[m.Month()-1] + " " + m.Format("06"), m, m.AddDate(0, 1, 0)})
		}
		return out, mes.AddDate(0, -23, 0), nil
	}
	return nil, time.Time{}, models.Validacion("Periodo no valido: usa 7d, 30d o 12m.").ConCampo("periodo", "7d, 30d o 12m.")
}

// contar reparte fechas en los tramos y cuenta las del periodo actual y las
// del anterior equivalente (de anterior a tramos[0].Desde).
func contar(fechas []string, ts []tramo, anterior time.Time) (serie []int, actual, previo int) {
	serie = make([]int, len(ts))
	inicio, fin := ts[0].Desde, ts[len(ts)-1].Hasta
	for _, s := range fechas {
		t, ok := fechaLocal(s)
		if !ok {
			continue
		}
		switch {
		case !t.Before(inicio) && t.Before(fin):
			actual++
			for i, x := range ts {
				if !t.Before(x.Desde) && t.Before(x.Hasta) {
					serie[i]++
					break
				}
			}
		case !t.Before(anterior) && t.Before(inicio):
			previo++
		}
	}
	return serie, actual, previo
}

// variacion en porcentaje contra el periodo anterior; nil si antes no hubo nada.
func variacion(actual, previo int) *float64 {
	if previo == 0 {
		return nil
	}
	v := redondear(float64(actual-previo)/float64(previo)*100, 1)
	return &v
}

// ConEmpleo agrega el upstream de empleo, que necesitan las analiticas.
func (a *Admin) ConEmpleo(empleo *ClienteUpstream) *Admin {
	a.empleo = empleo
	return a
}

// Analiticas arma la pagina Admin > Analiticas con datos reales del periodo.
//
// Formulas (decision registrada en Jobsy_Front#102):
//   - usuarios nuevos, ofertas publicadas y contrataciones: altas en el periodo;
//   - conversion: contrataciones / postulaciones del periodo, en %;
//   - variacion: contra el periodo anterior de la misma duracion;
//   - ciudades: usuarios activos por ciudad (todos, no solo los del periodo);
//   - top empleados: mas servicios completados y, a igualdad, mejor calificacion.
func (a *Admin) Analiticas(ctx context.Context, periodo string, ahora time.Time) (*models.Analiticas, error) {
	ts, anterior, err := tramosDe(periodo, ahora)
	if err != nil {
		return nil, err
	}
	var (
		usuarios []filaUsuario
		ofertas  []filaOferta
		contrs   []filaContratacion
		posts    []filaPostulacion
		perfiles []filaPerfil
	)
	todos := func(c *ClienteUpstream, ruta string, destino any) func() error {
		return func() error {
			o := &OpcionesUpstream{Query: map[string][]string{}}
			o.Query.Set("limit", "10000")
			return c.Get(ctx, ruta, o, destino)
		}
	}
	if err := EnParalelo(
		todos(a.core, "usuarios", &usuarios),
		todos(a.empleo, "ofertas", &ofertas),
		todos(a.empleo, "contrataciones", &contrs),
		todos(a.empleo, "postulaciones", &posts),
		todos(a.empleo, "perfiles_empleado", &perfiles),
	); err != nil {
		return nil, err
	}

	fechas := func(n int, f func(i int) string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = f(i)
		}
		return out
	}
	serieU, nU, pU := contar(fechas(len(usuarios), func(i int) string { return usuarios[i].CreadoEn }), ts, anterior)
	_, nO, pO := contar(fechas(len(ofertas), func(i int) string { return ofertas[i].CreadoEn }), ts, anterior)
	serieC, nC, pC := contar(fechas(len(contrs), func(i int) string { return contrs[i].CreadoEn }), ts, anterior)
	_, nP, pP := contar(fechas(len(posts), func(i int) string { return posts[i].PostuladoEn }), ts, anterior)

	res := &models.Analiticas{Periodo: periodo}
	conv := func(c, p int) float64 {
		if p == 0 {
			return 0
		}
		return redondear(float64(c)/float64(p)*100, 1)
	}
	res.Metricas = []models.MetricaAnalitica{
		{Clave: "usuarios", Etiqueta: "Usuarios nuevos", Valor: float64(nU), Variacion: variacion(nU, pU)},
		{Clave: "ofertas", Etiqueta: "Ofertas publicadas", Valor: float64(nO), Variacion: variacion(nO, pO)},
		{Clave: "contrataciones", Etiqueta: "Contrataciones", Valor: float64(nC), Variacion: variacion(nC, pC)},
		{Clave: "conversion", Etiqueta: "Tasa de conversion", Valor: conv(nC, nP), Unidad: "%"},
	}
	if c, p := conv(nC, nP), conv(pC, pP); p > 0 {
		v := redondear(c-p, 1) // puntos porcentuales
		res.Metricas[3].Variacion = &v
	}
	for i, t := range ts {
		res.UsuariosNuevos = append(res.UsuariosNuevos, models.PuntoSerie{Etiqueta: t.Etiqueta, Valor: serieU[i]})
		res.Contrataciones = append(res.Contrataciones, models.PuntoSerie{Etiqueta: t.Etiqueta, Valor: serieC[i]})
	}

	porCiudad := map[string]int{}
	activos := 0
	nombres := map[int]filaUsuario{}
	for _, u := range usuarios {
		nombres[u.Id] = u
		if !u.Activo {
			continue
		}
		activos++
		c := strings.TrimSpace(u.Ciudad)
		if c == "" {
			c = "Sin ciudad"
		}
		porCiudad[c]++
	}
	for c, n := range porCiudad {
		res.Ciudades = append(res.Ciudades, models.CiudadAnalitica{Nombre: c, Usuarios: n, Porcentaje: redondear(float64(n)/float64(activos)*100, 1)})
	}
	sort.Slice(res.Ciudades, func(i, j int) bool {
		if res.Ciudades[i].Usuarios != res.Ciudades[j].Usuarios {
			return res.Ciudades[i].Usuarios > res.Ciudades[j].Usuarios
		}
		return res.Ciudades[i].Nombre < res.Ciudades[j].Nombre
	})
	if len(res.Ciudades) > 5 {
		res.Ciudades = res.Ciudades[:5]
	}

	sort.Slice(perfiles, func(i, j int) bool {
		if perfiles[i].TotalTrabajos != perfiles[j].TotalTrabajos {
			return perfiles[i].TotalTrabajos > perfiles[j].TotalTrabajos
		}
		return perfiles[i].RatingPromedio > perfiles[j].RatingPromedio
	})
	for _, p := range perfiles {
		u, ok := nombres[p.IdUsuarios]
		if !ok || !u.Activo || p.TotalTrabajos == 0 {
			continue
		}
		nombre := strings.TrimSpace(u.Nombre)
		if ap := strings.TrimSpace(u.Apellido); ap != "" {
			nombre += " " + string([]rune(ap)[0]) + "."
		}
		res.TopEmpleados = append(res.TopEmpleados, models.EmpleadoAnalitica{
			Nombre: nombre, Servicios: p.TotalTrabajos, Calificacion: p.RatingPromedio, Zona: p.BarrioZona})
		if len(res.TopEmpleados) == 5 {
			break
		}
	}
	return res, nil
}
