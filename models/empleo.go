package models

type Tamano string

const (
	TamanoPequeno Tamano = "pequeno"
	TamanoMediano Tamano = "mediano"
	TamanoGrande  Tamano = "grande"
)

type Modalidad string

const (
	ModalidadPresencial   Modalidad = "presencial"
	ModalidadPorHoras     Modalidad = "por_horas"
	ModalidadJornadaCompl Modalidad = "jornada_completa"
	ModalidadFinDeSemana  Modalidad = "fin_de_semana"
)

// PeriodoPago dice a que periodo corresponde el pago de una oferta.
type PeriodoPago string

const (
	PagoHora     PeriodoPago = "hora"
	PagoQuincena PeriodoPago = "quincena"
	PagoMes      PeriodoPago = "mes"
)

type Oferta struct {
	ID               string    `json:"id"`
	Titulo           string    `json:"titulo"`
	Descripcion      string    `json:"descripcion,omitempty"`
	Tamano           Tamano    `json:"tamano"`
	EsLujo           bool      `json:"esLujo,omitempty"`
	// PrecioHora es el pago por PeriodoPago; el nombre viene de cuando todo era por hora.
	PrecioHora       float64     `json:"precioHora"`
	PeriodoPago      PeriodoPago `json:"periodoPago"`
	Moneda           string    `json:"moneda"`
	Horario          string    `json:"horario"`
	Direccion        string    `json:"direccion"`
	Ciudad           string    `json:"ciudad"`
	Modalidad        Modalidad `json:"modalidad"`
	Etiquetas        []string  `json:"etiquetas"`
	ImagenURL        string    `json:"imagenUrl,omitempty"`
	EsNuevo          bool      `json:"esNuevo"`
	EmpleadorID      string    `json:"empleadorId"`
	FechaPublicacion string    `json:"fechaPublicacion"`
	// Estado: activa | pausada | cerrada. Solo las activas admiten postulaciones.
	Estado string `json:"estado,omitempty"`
}

type FiltrosOferta struct {
	// Oficio se busca en las etiquetas; Dias (lun, mar...) exige al menos uno
	// en comun con el horario de la oferta.
	Oficio    string
	Dias      []string
	Tamano    []Tamano
	Modalidad []Modalidad
	PrecioMin float64
	PrecioMax float64
	Ciudad    string
	Busqueda  string
	Pagina    int
	TamanoPag int
}

type EstadoPostulacion string

const (
	PostPendiente  EstadoPostulacion = "pendiente"
	PostEnRevision EstadoPostulacion = "en_revision"
	PostAceptada   EstadoPostulacion = "aceptada"
	PostRechazada  EstadoPostulacion = "rechazada"
)

// Postulacion incluye los campos de disponibilidad que el asistente del front
// ya captura pero hoy descarta (asistente-postulacion.ts los pide y
// application.service.ts solo manda el mensaje). La tabla empleo.postulaciones
// tiene columnas para todos ellos.
type Postulacion struct {
	ID               string            `json:"id"`
	OfertaID         string            `json:"jobId"`
	EmpleadoID       string            `json:"empleadoId"`
	Estado           EstadoPostulacion `json:"estado"`
	FechaPostulacion string            `json:"fechaPostulacion"`
	Mensaje          string            `json:"mensaje,omitempty"`
	DisponibleDesde  string            `json:"disponibleDesde,omitempty"`
	Dias             []string          `json:"dias,omitempty"`
	HoraInicio       string            `json:"horaInicio,omitempty"`
	HoraFin          string            `json:"horaFin,omitempty"`
	TarifaMin        float64           `json:"tarifaMin,omitempty"`
	TarifaMax        float64           `json:"tarifaMax,omitempty"`
}

// OfertaPropia es una oferta vista por su empleador: ademas de lo publico,
// cuantas postulaciones tiene y todas sus fotos.
type OfertaPropia struct {
	Oferta
	Postulaciones int      `json:"postulaciones"`
	Pendientes    int      `json:"pendientes"`
	Fotos         []string `json:"fotos"`
}

// PostulacionRecibida es una postulacion a una oferta propia, con la ficha de
// quien se postula y, si ya se contrato, el id de la contratacion.
type PostulacionRecibida struct {
	Postulacion
	Empleado       *Empleado `json:"empleado,omitempty"`
	ContratacionID string    `json:"contratacionId,omitempty"`
}

// Empleado es la vista plana que pinta el front. En la base son tres tablas:
// core.usuarios + empleo.perfiles_empleado + el agregado de empleo.resenas.
// Este tipo es el ejemplo canonico de lo que pediste: el front pide una cosa,
// el mid lee varias y las une.
type Empleado struct {
	ID             string   `json:"id"`
	UsuarioID      string   `json:"usuarioId"`
	Nombre         string   `json:"nombre"`
	FotoURL        string   `json:"fotoUrl,omitempty"`
	Descripcion    string   `json:"descripcion"`
	Calificacion   float64  `json:"calificacion"`
	TotalServicios int      `json:"totalServicios"`
	Verificado     bool     `json:"verificado"`
	Especialidades []string `json:"especialidades"`
	Experiencia    string   `json:"experiencia"`
	Ciudad         string   `json:"ciudad"`
	Disponible     bool     `json:"disponible"`

	// TarifaHora es lo que esa persona cobra. La pantalla de contratacion la
	// necesita para proponer un precio; antes partia de una cifra fija
	// escrita en el codigo.
	TarifaHora float64 `json:"tarifaHora,omitempty"`

	// Modalidades en que trabaja (todas las elegidas) y anos de experiencia.
	Modalidades      []string `json:"modalidades"`
	AniosExperiencia int      `json:"aniosExperiencia"`
}

type Resena struct {
	ID        string  `json:"id"`
	Autor     string  `json:"autor"`
	Estrellas float64 `json:"estrellas"`
	Texto     string  `json:"texto"`
	Fecha     string  `json:"fecha"`
}
