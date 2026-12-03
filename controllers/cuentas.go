package controllers

import (
	"log/slog"
	"net/http"

	"api_MID/models"
	"api_MID/services"
)

// CuentasController atiende el acceso: login, registro y recuperacion. Es publico.
type CuentasController struct {
	BaseController
}

// Login valida las credenciales y devuelve el token y el usuario.
// POST /api/usuarios/login.
func (c *CuentasController) Login() {
	var p models.PeticionLogin
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	// El correo intentado queda en la bitacora, tambien si falla.
	c.Ctx.Input.SetData(datoAuditDetalle, detalleJSON(map[string]string{"email": p.Usuario}))
	res, err := svc.Cuentas.Login(c.Contexto(), p)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Ctx.Input.SetData(datoAuditUsuario, res.Usuario.ID)
	c.Responder(http.StatusOK, res)
}

// LoginGoogle entra con el ID token de Google Identity Services.
// POST /api/usuarios/login/google con {"credencial"}.
func (c *CuentasController) LoginGoogle() {
	var p struct {
		Credencial string `json:"credencial"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, registro, err := svc.Cuentas.LoginGoogle(c.Contexto(), svc.Cfg.GoogleClientID, p.Credencial)
	if err != nil {
		c.Fallo(err)
		return
	}
	if registro != nil {
		// Correo sin cuenta: sin sesion; el front sigue con el asistente.
		c.Responder(http.StatusOK, map[string]any{"registroGoogle": registro})
		return
	}
	c.Ctx.Input.SetData(datoAuditUsuario, res.Usuario.ID)
	c.Responder(http.StatusOK, res)
}

// ConfigGoogle dice al front si mostrar el boton de Google y con que Client
// ID (es publico por diseno). GET /api/usuarios/login/google.
func (c *CuentasController) ConfigGoogle() {
	c.Responder(http.StatusOK, map[string]string{"clientId": svc.Cfg.GoogleClientID})
}

// Registro crea una cuenta nueva y responde 201 con el usuario.
// POST /api/usuarios/registro.
func (c *CuentasController) Registro() {
	var p models.PeticionRegistro
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	// Sin las dos casillas obligatorias no hay cuenta.
	detalle, err := services.ValidarAceptaciones(p.Aceptaciones, "terminos_usuarios", "tratamiento_datos")
	if err != nil {
		c.Fallo(err)
		return
	}
	// Con Google la respuesta trae ademas la sesion: no hay contrasena con
	// la que el front pueda entrar despues.
	var u *models.Usuario
	var sesion *models.RespuestaLogin
	if p.CredencialGoogle != "" {
		sesion, err = svc.Cuentas.RegistrarConGoogle(c.Contexto(), p)
		if sesion != nil {
			u, p.Email = &sesion.Usuario, sesion.Usuario.Email
		}
	} else {
		u, err = svc.Cuentas.Registrar(c.Contexto(), p)
	}
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Ctx.Input.SetData(datoAuditUsuario, u.ID)
	c.Ctx.Input.SetData(datoAuditDetalle, detalleJSON(map[string]string{"email": p.Email}))

	// La cuenta ya existe: si la prueba no se puede guardar no se deshace el
	// registro, pero el evento completo queda en el log del proceso.
	e := eventoDesde(c.Ctx, services.AccionAceptacionLegal)
	e.Estado = http.StatusCreated
	e.Detalle = detalle
	if err := svc.Auditoria.Guardar(c.Contexto(), e); err != nil {
		slog.Error("no se pudo guardar la aceptacion del registro", "error", err, "evento", e)
	}
	if sesion != nil {
		c.Responder(http.StatusCreated, sesion)
		return
	}
	c.Responder(http.StatusCreated, u)
}

// Recuperar inicia el reinicio de contrasena para el email dado. Responde 204
// siempre (no revela si el email existe, para no filtrar cuentas).
// POST /api/usuarios/recuperar.
func (c *CuentasController) Recuperar() {
	var p struct {
		Email string `json:"email"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.Cuentas.SolicitarReinicioPassword(c.Contexto(), p.Email); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// Restablecer fija la contrasena nueva con el token del correo de
// recuperacion. POST /api/usuarios/restablecer con {"token","password"}.
func (c *CuentasController) Restablecer() {
	var p struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.Cuentas.RestablecerPassword(c.Contexto(), p.Token, p.Password); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// PerfilController atiende todo lo que el usuario gestiona de si mismo.
type PerfilController struct {
	SesionController
}

// Perfil devuelve los datos del usuario del token. GET /api/usuarios/perfil.
func (c *PerfilController) Perfil() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	u, err := svc.Cuentas.Perfil(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, u)
}

// ActualizarPerfil aplica cambios parciales al perfil (mapa de campos sueltos)
// y devuelve el usuario actualizado. PUT /api/usuarios/perfil.
func (c *PerfilController) ActualizarPerfil() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var cambios map[string]any
	if err := c.LeerJSON(&cambios); err != nil {
		c.Fallo(err)
		return
	}
	u, err := svc.Cuentas.ActualizarPerfil(c.Contexto(), id, cambios)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, u)
}

// SubirFoto recibe la imagen (multipart "foto"), la guarda y fija su url en el
// perfil. Responde 201 con {url}. POST /api/usuarios/perfil/foto.
func (c *PerfilController) SubirFoto() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	antes, err := svc.Cuentas.Perfil(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	url, err := c.recibirArchivo("foto", "fotos")
	if err != nil {
		c.Fallo(err)
		return
	}
	// La url se guarda en el perfil para que persista entre sesiones. Antes,
	// en modo simulado, era un blob del navegador que moria al recargar.
	if _, err := svc.Cuentas.ActualizarPerfil(c.Contexto(), id, map[string]any{"fotoUrl": url}); err != nil {
		services.BorrarSubidos(c.Contexto(), svc.Almacen, url)
		c.Fallo(err)
		return
	}
	// Solo queda la foto nueva.
	if antes.FotoURL != url {
		services.BorrarSubidos(c.Contexto(), svc.Almacen, antes.FotoURL)
	}
	c.Responder(http.StatusCreated, map[string]string{"url": url})
}

// CambiarPassword cambia la contrasena exigiendo la actual. Responde 204.
// PUT /api/usuarios/password.
func (c *PerfilController) CambiarPassword() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Actual string `json:"passwordActual"`
		Nueva  string `json:"passwordNueva"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.Cuentas.CambiarPassword(c.Contexto(), id, p.Actual, p.Nueva); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// DarDeBaja desactiva la cuenta del usuario, confirmando con su contrasena.
// Responde 204. POST /api/usuarios/baja.
func (c *PerfilController) DarDeBaja() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Password string `json:"password"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	// Con el orquestador, la baja comprueba bloqueos y aplica sus efectos
	// (MID#62); sin el (pruebas de la capa HTTP), solo cierra la cuenta.
	baja := svc.Cuentas.DarDeBaja
	if svc.Baja != nil {
		baja = svc.Baja.Ejecutar
	}
	if err := baja(c.Contexto(), id, p.Password); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// ResumenBaja dice que pasara al dar de baja la cuenta y si algo lo impide.
// GET /api/usuarios/baja/resumen.
func (c *PerfilController) ResumenBaja() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	r, err := svc.Baja.Resumen(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, r)
}

// CerrarSesion invalida todos los tokens del usuario, en todos sus equipos.
// POST /api/usuarios/logout.
func (c *PerfilController) CerrarSesion() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.Cuentas.CerrarSesion(c.Contexto(), id); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// HojaVida devuelve la hoja de vida del usuario. GET /api/usuarios/hoja-de-vida.
func (c *PerfilController) HojaVida() {
	id, err := c.UsuarioConRol(models.RolEmpleado) // solo empleados (Front#99)
	if err != nil {
		c.Fallo(err)
		return
	}
	hv, err := svc.HojasVida.Mia(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, hv)
}

// ActualizarHojaVida guarda la hoja de vida completa y devuelve la version
// resultante. PUT /api/usuarios/hoja-de-vida.
func (c *PerfilController) ActualizarHojaVida() {
	id, err := c.UsuarioConRol(models.RolEmpleado) // solo empleados (Front#99)
	if err != nil {
		c.Fallo(err)
		return
	}
	var hv models.HojaVida
	if err := c.LeerJSON(&hv); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.HojasVida.Actualizar(c.Contexto(), id, hv)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// MiDisponibilidad lista las franjas horarias en que el empleado esta
// disponible. GET /api/usuarios/disponibilidad.
func (c *PerfilController) MiDisponibilidad() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	items, err := svc.PerfilEmpleado.Disponibilidad(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// FijarDisponibilidad reemplaza las franjas de disponibilidad del empleado por
// las recibidas. PUT /api/usuarios/disponibilidad.
func (c *PerfilController) FijarDisponibilidad() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var franjas []models.FranjaAgenda
	if err := c.LeerJSON(&franjas); err != nil {
		c.Fallo(err)
		return
	}
	items, err := svc.PerfilEmpleado.FijarDisponibilidad(c.Contexto(), id, franjas)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// MisDocumentos lista los documentos que el usuario ha subido.
// GET /api/usuarios/documentos.
func (c *PerfilController) MisDocumentos() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	items, err := svc.PerfilEmpleado.Documentos(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// SubirDocumento recibe un archivo (multipart "documento") y su "tipo", lo
// guarda y lo registra. Responde 201. POST /api/usuarios/documentos.
func (c *PerfilController) SubirDocumento() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	url, err := c.recibirArchivo("documento", "documentos")
	if err != nil {
		c.Fallo(err)
		return
	}
	d, err := svc.PerfilEmpleado.SubirDocumento(c.Contexto(), id, c.Ctx.Request.FormValue("tipo"), url)
	if err != nil {
		// No quedo registrado: nadie lo va a revisar.
		services.BorrarSubidos(c.Contexto(), svc.Almacen, url)
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, d)
}

// PublicarResena crea una resena del usuario sobre otra persona de una
// postulacion compartida. Responde 201. POST /api/usuarios/resenas.
func (c *PerfilController) PublicarResena() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p services.PeticionResena
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Resenas.Publicar(c.Contexto(), id, p)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, res)
}

// MisNotificaciones lista una pagina de las notificaciones del usuario.
// GET /api/usuarios/notificaciones?desde=0&limite=50.
func (c *PerfilController) MisNotificaciones() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	items, err := svc.Notificaciones.Mias(c.Contexto(), id, c.Entero("desde"), c.Entero("limite"))
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// MarcarNotificacionLeida marca como leida la notificacion :id del usuario.
// Responde 204. POST /api/usuarios/notificaciones/:id/leida.
func (c *PerfilController) MarcarNotificacionLeida() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.Notificaciones.MarcarLeida(c.Contexto(), id, c.ParamID()); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// MarcarTodasLeidas marca como leidos todos los avisos del usuario.
// POST /api/usuarios/notificaciones/leidas -> {"marcadas": n}.
func (c *PerfilController) MarcarTodasLeidas() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	n, err := svc.Notificaciones.MarcarTodasLeidas(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, map[string]int{"marcadas": n})
}

// MiConfiguracion devuelve las preferencias del usuario (notificaciones,
// privacidad, etc.). GET /api/usuarios/configuracion.
func (c *PerfilController) MiConfiguracion() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Configuraciones.Mias(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, dato)
}

// ActualizarConfiguracion guarda las preferencias del usuario y devuelve la
// version resultante. PUT /api/usuarios/configuracion.
func (c *PerfilController) ActualizarConfiguracion() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var dato models.Configuracion
	if err := c.LeerJSON(&dato); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Configuraciones.Actualizar(c.Contexto(), id, dato)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// MisGuardados lista los perfiles de empleados que el usuario guardo.
// GET /api/usuarios/guardados.
func (c *PerfilController) MisGuardados() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	lista, err := svc.Guardados.Mios(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, lista)
}

// GuardarPerfil agrega un empleado a los guardados del usuario.
// POST /api/usuarios/guardados con {"empleadoId"}.
func (c *PerfilController) GuardarPerfil() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		EmpleadoID string `json:"empleadoId"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	emp, err := svc.Guardados.Guardar(c.Contexto(), id, p.EmpleadoID)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, emp)
}

// QuitarGuardado saca un empleado de los guardados; :id es el del empleado.
// DELETE /api/usuarios/guardados/:id.
func (c *PerfilController) QuitarGuardado() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.Guardados.Quitar(c.Contexto(), id, c.ParamID()); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// LoginCodigo completa el login en dos fases (Front#110).
// POST /api/usuarios/login/codigo con {"desafio","codigo"}; el codigo puede
// ser el del correo o uno de recuperacion.
func (c *CuentasController) LoginCodigo() {
	var p struct {
		Desafio string `json:"desafio"`
		Codigo  string `json:"codigo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Cuentas.LoginCodigo(c.Contexto(), p.Desafio, p.Codigo)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Ctx.Input.SetData(datoAuditUsuario, res.Usuario.ID)
	c.Responder(http.StatusOK, res)
}

// DobleFactor dice si la verificacion en dos pasos esta activa.
// GET /api/usuarios/doble-factor.
func (c *PerfilController) DobleFactor() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Cuentas.EstadoDobleFactor(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// ActivarDobleFactor envia el codigo de confirmacion y responde {"desafio"}.
// POST /api/usuarios/doble-factor/activar.
func (c *PerfilController) ActivarDobleFactor() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	desafio, err := svc.Cuentas.SolicitarActivacion(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, map[string]string{"desafio": desafio})
}

// ConfirmarDobleFactor activa con el codigo y devuelve los codigos de
// recuperacion y un token nuevo. POST /api/usuarios/doble-factor/confirmar.
func (c *PerfilController) ConfirmarDobleFactor() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Desafio string `json:"desafio"`
		Codigo  string `json:"codigo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Cuentas.ConfirmarActivacion(c.Contexto(), id, p.Desafio, p.Codigo)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// DesactivarDobleFactor exige la contrasena y devuelve un token nuevo.
// POST /api/usuarios/doble-factor/desactivar con {"password"}.
func (c *PerfilController) DesactivarDobleFactor() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Password string `json:"password"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Cuentas.DesactivarDobleFactor(c.Contexto(), id, p.Password)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}
