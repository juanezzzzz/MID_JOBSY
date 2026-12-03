package models

// Analiticas es la pagina Admin > Analiticas de un periodo (7d, 30d, 12m).
type Analiticas struct {
	Periodo        string              `json:"periodo"`
	Metricas       []MetricaAnalitica  `json:"metricas"`
	UsuariosNuevos []PuntoSerie        `json:"usuariosNuevos"`
	Contrataciones []PuntoSerie        `json:"contrataciones"`
	Ciudades       []CiudadAnalitica   `json:"ciudades"`
	TopEmpleados   []EmpleadoAnalitica `json:"topEmpleados"`
}

// MetricaAnalitica es una cifra del periodo con su variacion contra el
// anterior (en %, o en puntos si Unidad es "%"); nil si no hay con que comparar.
type MetricaAnalitica struct {
	Clave     string   `json:"clave"`
	Etiqueta  string   `json:"etiqueta"`
	Valor     float64  `json:"valor"`
	Unidad    string   `json:"unidad,omitempty"`
	Variacion *float64 `json:"variacion"`
}

type PuntoSerie struct {
	Etiqueta string `json:"etiqueta"`
	Valor    int    `json:"valor"`
}

type CiudadAnalitica struct {
	Nombre     string  `json:"nombre"`
	Usuarios   int     `json:"usuarios"`
	Porcentaje float64 `json:"porcentaje"`
}

type EmpleadoAnalitica struct {
	Nombre       string  `json:"nombre"`
	Servicios    int     `json:"servicios"`
	Calificacion float64 `json:"calificacion"`
	Zona         string  `json:"zona,omitempty"`
}
