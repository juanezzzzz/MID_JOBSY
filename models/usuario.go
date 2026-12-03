package models

type Rol string

const (
	RolEmpleador Rol = "empleador"
	RolEmpleado  Rol = "empleado"
	RolAdmin     Rol = "admin"
)

// Valido indica si el rol es uno de los que maneja la aplicacion.
func (r Rol) Valido() bool {
	return r == RolEmpleador || r == RolEmpleado || r == RolAdmin
}

type Usuario struct {
	ID            string `json:"id"`
	Nombre        string `json:"nombre"`
	Apellido      string `json:"apellido"`
	Email         string `json:"email"`
	Telefono      string `json:"telefono,omitempty"`
	Rol           Rol    `json:"rol"`
	FotoURL       string `json:"fotoUrl,omitempty"`
	Verificado    bool   `json:"verificado"`
	Ciudad        string `json:"ciudad,omitempty"`
	Departamento  string `json:"departamento,omitempty"`
	FechaRegistro string `json:"fechaRegistro"`
}

// PeticionLogin usa "usuario" y no "email" porque asi lo manda el front
// (LoginRequest en user.model.ts).
type PeticionLogin struct {
	Usuario  string `json:"usuario"`
	Password string `json:"password"`
}

type RespuestaLogin struct {
	Token   string  `json:"token,omitempty"`
	Usuario Usuario `json:"user"`
	// Desafio llega en lugar del token cuando la cuenta tiene la verificacion
	// en dos pasos: el front pide el codigo y llama a /login/codigo (Front#110).
	Desafio string `json:"desafio,omitempty"`
}

// EstadoDobleFactor es GET /api/usuarios/doble-factor.
type EstadoDobleFactor struct {
	Activo           bool `json:"activo"`
	CodigosRestantes int  `json:"codigosRestantes"`
}

// ActivacionDobleFactor trae la sesion renovada y los codigos de
// recuperacion, que solo se muestran esta vez.
type ActivacionDobleFactor struct {
	RespuestaLogin
	Codigos []string `json:"codigosRecuperacion"`
}

// RegistroGoogle es la respuesta del login con Google cuando el correo no
// tiene cuenta: el front sigue con el asistente y manda Token como
// PeticionRegistro.CredencialGoogle.
type RegistroGoogle struct {
	Token    string `json:"token"`
	Email    string `json:"email"`
	Nombre   string `json:"nombre"`
	Apellido string `json:"apellido"`
}

type PeticionRegistro struct {
	Nombre   string `json:"nombre"`
	Apellido string `json:"apellido"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Rol      Rol    `json:"rol"`
	// CredencialGoogle reemplaza correo y contrasena en el alta con Google.
	CredencialGoogle string `json:"credencialGoogle,omitempty"`

	// Opcionales: lo que el asistente de registro del front pide en sus pasos.
	// Antes se descartaban y el usuario tenia que volver a escribirlos.
	Nacionalidad    string `json:"nacionalidad,omitempty"`
	Genero          string `json:"genero,omitempty"`
	FechaNacimiento string `json:"fechaNacimiento,omitempty"` // YYYY-MM-DD
	Documento       string `json:"documento,omitempty"`
	Ciudad          string `json:"ciudad,omitempty"`
	Barrio          string `json:"barrio,omitempty"`
	// DistanciaKm se retiro (Jobsy_Front#93): se acepta para no romper clientes
	// viejos con DisallowUnknownFields, y se descarta.
	DistanciaKm float64     `json:"distanciaKm,omitempty"`
	Modalidades []Modalidad `json:"modalidades,omitempty"`
	Experiencia string      `json:"experiencia,omitempty"`
	// AniosExperiencia es un dato aparte (0-60): antes se deducia del primer
	// numero de Experiencia, y «Trabaje en 2 casas» daba 2 anos.
	AniosExperiencia *int     `json:"aniosExperiencia,omitempty"`
	Especialidades   []string `json:"especialidades,omitempty"`

	// Documentos que acepto con las casillas del registro; se guardan en la
	// bitacora como prueba del consentimiento.
	Aceptaciones []AceptacionLegal `json:"aceptaciones"`
}

// DocumentoUsuario es un documento subido para verificar la identidad.
type DocumentoUsuario struct {
	ID         string `json:"id"`
	Tipo       string `json:"tipo"`
	ArchivoURL string `json:"archivoUrl"`
	Estado     string `json:"estado"`
	Notas      string `json:"notas,omitempty"`
	Fecha      string `json:"fecha,omitempty"`
}

// DocumentoRevision es un documento en la cola del administrador (MID#37).
type DocumentoRevision struct {
	DocumentoUsuario
	UsuarioID string `json:"usuarioId"`
	Nombre    string `json:"nombre,omitempty"`
	Email     string `json:"email,omitempty"`
}
