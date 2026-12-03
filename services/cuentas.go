package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"api_MID/models"
)

// Cuentas implementa el alta, el acceso y el perfil de usuario.
//
// Todo esto vive aqui porque Jobsy_API no tiene nada de ello: no emite ni
// valida tokens, no hashea contrasenas y no consulta roles. Su tabla
// core.credenciales existe pero ningun codigo suyo la escribe.
type Cuentas struct {
	core   *ClienteUpstream
	auth   *ServicioAuth
	perfil *PerfilRegistro

	correo   *Correo
	urlFront string

	muEnvios    sync.Mutex
	ultimoEnvio map[string]time.Time

	ses      sesiones
	intentos intentosLogin
	dos      desafios
}

// ConCorreo activa el envio del enlace de recuperacion de contrasena.
func (c *Cuentas) ConCorreo(co *Correo, urlFront string) *Cuentas {
	c.correo, c.urlFront = co, urlFront
	return c
}

// ConPerfil activa el guardado de los datos opcionales del registro
// (documento, perfil de empleo). Sin el, el alta solo crea la cuenta.
func (c *Cuentas) ConPerfil(p *PerfilRegistro) *Cuentas {
	c.perfil = p
	return c
}

// NuevoCuentas crea el servicio de cuentas sobre Core_api y el servicio de
// autenticacion.
func NuevoCuentas(core *ClienteUpstream, a *ServicioAuth) *Cuentas {
	c := &Cuentas{core: core, auth: a, ses: sesiones{estado: map[int]estadoSesion{}}}
	if a != nil {
		a.ConVerificacion(c.SesionVigente)
	}
	return c
}

type filaRol struct {
	Id     int    `json:"Id"`
	Nombre string `json:"Nombre"`
}

// filaUsuarioCompleto incluye el rol, que llega anidado por ser un rel(fk).
type filaUsuarioCompleto struct {
	Id              int      `json:"Id"`
	Nombre          string   `json:"Nombre"`
	Apellido        string   `json:"Apellido"`
	Correo          string   `json:"Correo"`
	Telefono        string   `json:"Telefono"`
	Ciudad          string   `json:"Ciudad"`
	Nacionalidad    string   `json:"Nacionalidad"`
	FotoUrl         string   `json:"FotoUrl"`
	IdRolesUsuarios *filaRol `json:"IdRolesUsuarios"`
	Disponible      bool     `json:"Disponible"`
	PerfilPublico   bool     `json:"PerfilPublico"`
	Activo          bool     `json:"Activo"`
	CreadoEn        string   `json:"CreadoEn"`
}

type filaCredencial struct {
	Id         int `json:"Id"`
	IdUsuarios *struct {
		Id int `json:"Id"`
	} `json:"IdUsuarios"`
	PasswordHash     string     `json:"PasswordHash"`
	IntentosFallidos int        `json:"IntentosFallidos"`
	Bloqueado        bool       `json:"Bloqueado"`
	Activo           bool       `json:"Activo"`
	TokenExpiraEn    *time.Time `json:"TokenExpiraEn"`
	VersionSesion    int        `json:"VersionSesion"`
	// Doble factor por correo (Front#110).
	DobleFactor         bool   `json:"DobleFactor"`
	CodigosRecuperacion string `json:"CodigosRecuperacion"`
}

// rolDesdeBase traduce el nombre del rol de la base al del frontend.
//
// La base usa 'administrador'; el front tipa 'admin'. Los otros dos coinciden.
func rolDesdeBase(nombre string) models.Rol {
	switch strings.ToLower(strings.TrimSpace(nombre)) {
	case "administrador", "admin":
		return models.RolAdmin
	case "empleador":
		return models.RolEmpleador
	default:
		return models.RolEmpleado
	}
}

// rolABase traduce el rol del dominio al nombre que usa la base (admin se
// guarda como "administrador").
func rolABase(r models.Rol) string {
	if r == models.RolAdmin {
		return "administrador"
	}
	return string(r)
}

// aDominio convierte la fila del usuario en el usuario que ve el front. Sin rol
// asignado se toma como empleado.
func (c *Cuentas) aDominio(f filaUsuarioCompleto) models.Usuario {
	rol := models.RolEmpleado
	if f.IdRolesUsuarios != nil {
		rol = rolDesdeBase(f.IdRolesUsuarios.Nombre)
	}
	return models.Usuario{
		ID:       strconv.Itoa(f.Id),
		Nombre:   f.Nombre,
		Apellido: f.Apellido,
		Email:    f.Correo,
		Telefono: f.Telefono,
		Rol:      rol,
		FotoURL:  f.FotoUrl,
		// Se completa con verificado(): sale de los documentos aprobados.
		Ciudad:        f.Ciudad,
		FechaRegistro: f.CreadoEn,
	}
}

// porCorreo busca un usuario por su correo. Devuelve nil sin error cuando no
// existe, para que quien llama decida como tratarlo.
func (c *Cuentas) porCorreo(ctx context.Context, correo string) (*filaUsuarioCompleto, error) {
	var filas []filaUsuarioCompleto
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"Correo": strings.TrimSpace(correo)}))
	o.Query.Set("limit", "1")
	if err := c.core.Get(ctx, "usuarios", o, &filas); err != nil {
		return nil, err
	}
	if len(filas) == 0 {
		return nil, nil
	}
	return &filas[0], nil
}

// porID busca un usuario por id; devuelve NoEncontrado si no existe.
func (c *Cuentas) porID(ctx context.Context, id int) (*filaUsuarioCompleto, error) {
	var filas []filaUsuarioCompleto
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"Id": strconv.Itoa(id)}))
	o.Query.Set("limit", "1")
	if err := c.core.Get(ctx, "usuarios", o, &filas); err != nil {
		return nil, err
	}
	if len(filas) == 0 {
		return nil, models.NoEncontrado("ese usuario")
	}
	return &filas[0], nil
}

// credencialDe devuelve la credencial del usuario, o nil si todavia no tiene.
func (c *Cuentas) credencialDe(ctx context.Context, idUsuario int) (*filaCredencial, error) {
	var filas []filaCredencial
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"IdUsuarios": strconv.Itoa(idUsuario)}))
	o.Query.Set("limit", "1")
	if err := c.core.Get(ctx, "credenciales", o, &filas); err != nil {
		return nil, err
	}
	if len(filas) == 0 {
		return nil, nil
	}
	return &filas[0], nil
}

// Login valida las credenciales y emite el token.
func (c *Cuentas) Login(ctx context.Context, p models.PeticionLogin) (*models.RespuestaLogin, error) {
	if err := ValidarEmail(p.Usuario); err != nil {
		return nil, err
	}
	if p.Password == "" {
		return nil, models.Validacion("La contrasena es obligatoria.").
			ConCampo("password", "Obligatoria.")
	}

	// Tras MaxIntentosLogin fallos seguidos el correo espera BloqueoLogin,
	// aunque la contrasena ahora sea la buena. Mismo trato si la cuenta no existe.
	if c.intentos.bloqueado(p.Usuario) {
		return nil, &models.Error{Codigo: models.CodLimite, Status: http.StatusTooManyRequests,
			Mensaje: "Demasiados intentos fallidos. Espera 15 minutos e intenta de nuevo."}
	}
	usuario, err := c.porCorreo(ctx, p.Usuario)
	if err != nil {
		return nil, err
	}
	if usuario == nil || !usuario.Activo {
		// Se gasta el mismo tiempo que en una comparacion real para que la
		// latencia no revele si la cuenta existe.
		c.auth.HashFalso(p.Password)
		c.intentos.fallo(p.Usuario)
		return nil, models.NoAutorizado("Correo o contrasena incorrectos.")
	}

	cred, err := c.credencialDe(ctx, usuario.Id)
	if err != nil {
		return nil, err
	}
	if cred == nil || !cred.Activo {
		c.auth.HashFalso(p.Password)
		c.intentos.fallo(p.Usuario)
		return nil, models.NoAutorizado("Correo o contrasena incorrectos.")
	}
	if err := c.auth.Verificar(cred.PasswordHash, p.Password); err != nil {
		c.intentos.fallo(p.Usuario)
		// Contador persistente, para soporte y auditoria; si falla, el bloqueo en memoria sigue.
		if e := c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), map[string]any{
			"IntentosFallidos": cred.IntentosFallidos + 1}); e != nil {
			slog.Warn("no se pudo anotar el intento fallido", "credencial", cred.Id, "error", e)
		}
		slog.Warn("login fallido", "credencial", cred.Id, "intentos", cred.IntentosFallidos+1)
		return nil, err
	}
	// El bloqueo de soporte se dice solo a quien conoce la contrasena: antes
	// de verificarla, revelaba que cuentas estaban bloqueadas.
	if cred.Bloqueado {
		return nil, models.Prohibido("Tu cuenta esta bloqueada. Contacta a soporte.")
	}
	c.intentos.acierto(p.Usuario)
	if cred.IntentosFallidos > 0 {
		_ = c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), map[string]any{"IntentosFallidos": 0})
	}

	u := c.aDominio(*usuario)
	u.Verificado = c.perfil.Verificado(ctx, usuario.Id)
	if cred.IdUsuarios == nil {
		cred.IdUsuarios = &struct {
			Id int `json:"Id"`
		}{usuario.Id}
	}
	return c.sesionODesafio(ctx, u, cred)
}

// Registrar da de alta un usuario y su credencial.
//
// Son dos escrituras en dos tablas y el backend no ofrece transacciones, asi
// que si la segunda falla se compensa borrando la primera. No es atomico: si
// la compensacion tambien falla queda un usuario sin credencial, y eso se
// registra para poder limpiarlo a mano.
func (c *Cuentas) Registrar(ctx context.Context, p models.PeticionRegistro) (*models.Usuario, error) {
	if err := ValidarEmail(p.Email); err != nil {
		return nil, err
	}
	if err := ValidarPassword(p.Password); err != nil {
		return nil, err
	}
	if err := validarRegistro(p); err != nil {
		return nil, err
	}
	if !p.Rol.Valido() {
		return nil, models.Validacion("Rol invalido.").ConCampo("rol", "Debe ser empleador o empleado.")
	}
	if p.Rol == models.RolAdmin {
		return nil, models.Prohibido("No puedes registrarte con ese rol.")
	}
	fechaNacimiento := "1990-01-01T00:00:00Z"
	if strings.TrimSpace(p.FechaNacimiento) != "" {
		f, err := ValidarFechaNacimiento(p.FechaNacimiento)
		if err != nil {
			return nil, err
		}
		fechaNacimiento = f
	}

	// El correo es unico en la base, pero el upstream devolveria un error
	// generico; comprobarlo antes permite dar un mensaje util.
	if existente, err := c.porCorreo(ctx, p.Email); err != nil {
		return nil, err
	} else if existente != nil {
		return nil, models.Conflicto("Ya existe una cuenta con ese correo.").
			ConCampo("email", "Ya registrado.")
	}

	if c.perfil != nil && strings.TrimSpace(p.Documento) != "" {
		if usado, err := c.perfil.DocumentoRegistrado(ctx, p.Documento); err != nil {
			return nil, err
		} else if usado {
			return nil, models.Conflicto("Ya existe una cuenta con ese numero de documento.").
				ConCampo("documento", "Ya registrado.")
		}
	}

	idRol, err := c.idRol(ctx, rolABase(p.Rol))
	if err != nil {
		return nil, err
	}

	hash, err := c.auth.Hash(p.Password)
	if err != nil {
		return nil, err
	}

	idGenero := 1
	if c.perfil != nil {
		if id, err := c.perfil.IDGenero(ctx, p.Genero); err == nil {
			idGenero = id
		}
	}

	// core.usuarios declara NOT NULL casi todo. Lo que el asistente no envio
	// se rellena con valores neutros; el usuario lo completa desde su perfil.
	nuevo := map[string]any{
		"Nombre":          strings.TrimSpace(p.Nombre),
		"Apellido":        strings.TrimSpace(p.Apellido),
		"Correo":          strings.TrimSpace(p.Email),
		"Telefono":        "",
		"Ciudad":          strings.TrimSpace(p.Ciudad),
		"FechaNacimiento": fechaNacimiento,
		"IdGenero":        idGenero,
		"Nacionalidad":    strings.TrimSpace(p.Nacionalidad),
		"FotoUrl":         "",
		"IdRolesUsuarios": map[string]any{"Id": idRol},
		"Disponible":      true,
		"PerfilPublico":   false,
		"Activo":          true,
	}

	var creado filaUsuarioCompleto
	if err := c.core.Post(ctx, "usuarios", nuevo, &creado); err != nil {
		return nil, err
	}
	if creado.Id == 0 {
		return nil, models.Upstream("core", fmt.Errorf("el alta no devolvio el id del usuario"))
	}

	cred := map[string]any{
		"IdUsuarios":       map[string]any{"Id": creado.Id},
		"PasswordHash":     hash,
		"DobleFactor":      false,
		"IntentosFallidos": 0,
		"Bloqueado":        false,
		"Activo":           true,
	}
	var credCreada map[string]any
	if err := c.core.Post(ctx, "credenciales", cred, &credCreada); err != nil {
		// Compensacion: sin credencial el usuario no podria entrar nunca y
		// ademas bloquearia el correo para un reintento.
		if errBorrado := c.core.Delete(ctx, "usuarios/"+strconv.Itoa(creado.Id)); errBorrado != nil {
			return nil, models.Interno(fmt.Errorf(
				"alta a medias: usuario %d creado sin credencial y no se pudo deshacer (%v); causa original: %w",
				creado.Id, errBorrado, err))
		}
		return nil, err
	}

	// La cuenta ya es valida: si falla el resto (documento, perfil de empleo)
	// no se deshace, se deja constancia y el usuario lo completa despues.
	if c.perfil != nil {
		if err := c.perfil.Completar(ctx, creado.Id, p); err != nil {
			slog.Warn("registro: datos del perfil sin guardar", "usuario", creado.Id, "error", err)
		}
	}

	// El alta devuelve el usuario tal como quedo, con su rol resuelto.
	completo, err := c.porID(ctx, creado.Id)
	if err != nil {
		u := c.aDominio(creado)
		u.Rol = p.Rol
		return &u, nil
	}
	u := c.aDominio(*completo)
	return &u, nil
}

// validarRegistro aplica las reglas a los datos del asistente. Los opcionales
// solo se validan si vienen.
func validarRegistro(p models.PeticionRegistro) error {
	errs := []error{
		ValidarNombrePersona("nombre", "El nombre", p.Nombre),
		ValidarNombrePersona("apellido", "El apellido", p.Apellido),
		ValidarTexto("barrio", "El barrio", p.Barrio, 0, 100),
		ValidarTexto("experiencia", "La experiencia", p.Experiencia, 0, 1000),
		ValidarTexto("nacionalidad", "La nacionalidad", p.Nacionalidad, 0, 60),
	}
	if strings.TrimSpace(p.Ciudad) != "" {
		errs = append(errs, ValidarCiudad("ciudad", p.Ciudad))
	}
	if strings.TrimSpace(p.Documento) != "" {
		n := normalizar(p.Nacionalidad)
		errs = append(errs, ValidarDocumento("documento", p.Documento, n == "" || n == "colombiana"))
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// idRol resuelve el id de un rol por nombre (sin distinguir mayusculas).
func (c *Cuentas) idRol(ctx context.Context, nombre string) (int, error) {
	var roles []filaRol
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("limit", "50")
	if err := c.core.Get(ctx, "roles_usuarios", o, &roles); err != nil {
		return 0, err
	}
	for _, r := range roles {
		if strings.EqualFold(r.Nombre, nombre) {
			return r.Id, nil
		}
	}
	return 0, models.Upstream("core", fmt.Errorf("core.roles_usuarios no tiene el rol %q", nombre))
}

// SolicitarReinicioPassword genera un token de un solo uso y envia por correo
// el enlace para fijar una contrasena nueva.
//
// Responde igual exista o no la cuenta: decir "ese correo no esta registrado"
// permitiria enumerar usuarios. Por lo mismo el correo sale en segundo plano,
// para que el tiempo de respuesta no delate si se envio.
func (c *Cuentas) SolicitarReinicioPassword(ctx context.Context, correo string) error {
	if err := ValidarEmail(correo); err != nil {
		return err
	}

	usuario, err := c.porCorreo(ctx, correo)
	if err != nil || usuario == nil || !usuario.Activo {
		// Un fallo de upstream tampoco se distingue: silencio en ambos casos.
		return nil
	}

	cred, err := c.credencialDe(ctx, usuario.Id)
	if err != nil || cred == nil || !cred.Activo {
		return nil
	}
	// Silencioso como el resto: el enlace anterior sigue sirviendo.
	if !c.puedeEnviarRecuperacion(strings.ToLower(usuario.Correo)) {
		return nil
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return models.Interno(err)
	}
	token := hex.EncodeToString(b)

	// En la base va el hash: quien lea la tabla no puede usar el enlace.
	if err := c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), map[string]any{
		"TokenReset":    hashTokenReset(token),
		"TokenExpiraEn": time.Now().Add(time.Hour).Format(time.RFC3339),
	}); err != nil {
		slog.Error("no se pudo guardar el token de recuperacion", "error", err, "credencial", cred.Id)
		return nil
	}

	if c.correo == nil {
		slog.Error("recuperacion de contrasena sin servicio de correo")
		return nil
	}
	enlace := c.urlFront + "/auth/recuperar?token=" + token
	para := usuario.Correo
	go func() {
		if err := c.correo.EnviarRecuperacion(para, enlace); err != nil {
			slog.Error("no se pudo enviar el correo de recuperacion", "error", err)
		}
	}()
	return nil
}

// esperaEntreCorreos es el minimo entre dos correos de recuperacion a la misma
// cuenta. El limite por IP no basta: desde varias IPs se podria inundar un buzon.
const esperaEntreCorreos = 2 * time.Minute

// puedeEnviarRecuperacion registra el envio y dice si toca mandarlo.
// shortcut: en memoria, por proceso; con varias replicas del mid habria que llevarlo a la base.
func (c *Cuentas) puedeEnviarRecuperacion(correo string) bool {
	ahora := time.Now()
	c.muEnvios.Lock()
	defer c.muEnvios.Unlock()
	if c.ultimoEnvio == nil {
		c.ultimoEnvio = map[string]time.Time{}
	}
	for k, t := range c.ultimoEnvio {
		if ahora.Sub(t) >= esperaEntreCorreos {
			delete(c.ultimoEnvio, k)
		}
	}
	if _, reciente := c.ultimoEnvio[correo]; reciente {
		return false
	}
	c.ultimoEnvio[correo] = ahora
	return true
}

// RestablecerPassword fija una contrasena nueva con el token del correo de
// recuperacion. El token sirve una sola vez y vence a la hora.
func (c *Cuentas) RestablecerPassword(ctx context.Context, token, nueva string) error {
	invalido := models.Validacion("El enlace no es valido o ya vencio. Solicita uno nuevo.").
		ConCampo("token", "Invalido o vencido.")
	if len(token) != 64 {
		return invalido
	}
	if err := ValidarPassword(nueva); err != nil {
		return err
	}

	var filas []filaCredencial
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"TokenReset": hashTokenReset(token)}))
	o.Query.Set("limit", "1")
	if err := c.core.Get(ctx, "credenciales", o, &filas); err != nil {
		return err
	}
	if len(filas) == 0 {
		return invalido
	}
	cred := filas[0]
	if !cred.Activo || cred.TokenExpiraEn == nil || time.Now().After(*cred.TokenExpiraEn) {
		return invalido
	}

	hash, err := c.auth.Hash(nueva)
	if err != nil {
		return err
	}
	if cred.IdUsuarios != nil {
		defer c.olvidarSesion(cred.IdUsuarios.Id)
	}
	return c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), revocando(&cred, map[string]any{
		"PasswordHash":     hash,
		"TokenReset":       "",
		"IntentosFallidos": 0,
	}))
}

// CorreoDe devuelve el correo de una cuenta activa (para los avisos por correo).
func (c *Cuentas) CorreoDe(ctx context.Context, idUsuario int) (string, error) {
	f, err := c.porID(ctx, idUsuario)
	if err != nil || f == nil || !f.Activo {
		return "", err
	}
	return f.Correo, nil
}

// hashTokenReset es lo que se guarda y se busca en credenciales.token_reset.
func hashTokenReset(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// DarDeBaja desactiva la cuenta del usuario.
//
// La pantalla de configuracion tiene el boton y advierte de que la accion no
// se puede deshacer, pero no hacia nada.
//
// No se borra nada: las ofertas, contrataciones, pedidos y resenas cuelgan del
// usuario por clave foranea, y el DELETE de este backend es fisico, asi que
// borrarlo romperia el historial de las personas con las que trato. Se
// desactivan la cuenta y su credencial, con lo que deja de poder entrar y de
// aparecer en los listados. Un administrador puede revertirlo.
func (c *Cuentas) DarDeBaja(ctx context.Context, idUsuario, password string) error {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return err
	}
	if password == "" {
		return models.Validacion("Escribe tu contrasena para confirmar.").
			ConCampo("password", "Obligatoria.")
	}

	cred, err := c.credencialDe(ctx, id)
	if err != nil {
		return err
	}
	if cred == nil || !cred.Activo {
		return models.NoEncontrado("esa cuenta")
	}
	// Se exige la contrasena: es una accion destructiva y un equipo prestado
	// con la sesion abierta no debe bastar.
	if err := c.auth.Verificar(cred.PasswordHash, password); err != nil {
		return models.Validacion("La contrasena no es correcta.").
			ConCampo("password", "No coincide.")
	}

	defer c.olvidarSesion(id)
	if err := c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), revocando(cred, map[string]any{
		"Activo":     false,
		"TokenReset": "",
	})); err != nil {
		return err
	}
	if err := c.core.Fijar(ctx, "usuarios/"+strconv.Itoa(id), map[string]any{
		"Activo":        false,
		"Disponible":    false,
		"PerfilPublico": false,
	}); err != nil {
		// La credencial ya esta desactivada: no puede entrar, pero seguiria
		// saliendo en los listados. Se deshace para no dejarlo a medias.
		_ = c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), map[string]any{"Activo": true})
		return err
	}
	return nil
}

// CambiarPassword sustituye la contrasena del usuario autenticado.
//
// La pantalla de configuracion tenia el formulario y su validacion, pero al
// enviarlo solo encendia el indicador de guardado: la contrasena no cambiaba.
//
// Exige la actual aunque haya sesion: un token robado, o un equipo que alguien
// dejo abierto, no debe bastar para quedarse con la cuenta.
func (c *Cuentas) CambiarPassword(ctx context.Context, idUsuario, actual, nueva string) error {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return err
	}
	if actual == "" {
		return models.Validacion("Escribe tu contrasena actual.").
			ConCampo("passwordActual", "Obligatoria.")
	}
	if err := ValidarPassword(nueva); err != nil {
		return err
	}
	if actual == nueva {
		return models.Validacion("La nueva contrasena debe ser distinta de la actual.").
			ConCampo("passwordNueva", "Debe ser distinta.")
	}

	cred, err := c.credencialDe(ctx, id)
	if err != nil {
		return err
	}
	if cred == nil || !cred.Activo {
		return models.NoEncontrado("esa cuenta")
	}
	if err := c.auth.Verificar(cred.PasswordHash, actual); err != nil {
		return models.Validacion("La contrasena actual no es correcta.").
			ConCampo("passwordActual", "No coincide.")
	}

	hash, err := c.auth.Hash(nueva)
	if err != nil {
		return err
	}
	// Se limpia el token de recuperacion: si habia uno pendiente, dejar de
	// aceptarlo es parte de cambiar la contrasena. Y se revocan las sesiones:
	// la de este equipo incluida, que el front renueva con un nuevo login.
	defer c.olvidarSesion(id)
	return c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), revocando(cred, map[string]any{
		"PasswordHash":     hash,
		"TokenReset":       "",
		"IntentosFallidos": 0,
	}))
}

// Perfil devuelve el usuario autenticado.
func (c *Cuentas) Perfil(ctx context.Context, idUsuario string) (*models.Usuario, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	f, err := c.porID(ctx, id)
	if err != nil {
		return nil, err
	}
	u := c.aDominio(*f)
	u.Verificado = c.perfil.Verificado(ctx, id)
	return &u, nil
}

// ActualizarPerfil aplica cambios parciales sobre el usuario.
//
// El PUT del backend reemplaza todas las columnas, asi que hay que leer,
// fusionar y reenviar el objeto completo: mandar solo los campos cambiados
// vaciaria el resto.
func (c *Cuentas) ActualizarPerfil(ctx context.Context, idUsuario string, cambios map[string]any) (*models.Usuario, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}

	actual, err := c.porID(ctx, id)
	if err != nil {
		return nil, err
	}

	texto := func(clave, porDefecto string) string {
		if v, ok := cambios[clave]; ok {
			if s, ok := v.(string); ok {
				return strings.TrimSpace(s)
			}
		}
		return porDefecto
	}
	viene := func(clave string) bool { _, ok := cambios[clave]; return ok }

	// Solo se valida lo que llega. Telefono y ciudad se pueden dejar vacios,
	// pero si se escriben tienen que ser validos.
	if viene("nombre") {
		if err := ValidarNombrePersona("nombre", "El nombre", texto("nombre", "")); err != nil {
			return nil, err
		}
	}
	if viene("apellido") {
		if err := ValidarNombrePersona("apellido", "El apellido", texto("apellido", "")); err != nil {
			return nil, err
		}
	}
	if tel := texto("telefono", ""); viene("telefono") && tel != "" {
		limpio, err := ValidarTelefono("telefono", tel)
		if err != nil {
			return nil, err
		}
		cambios["telefono"] = limpio
	}
	if ciudad := texto("ciudad", ""); viene("ciudad") && ciudad != "" {
		if err := ValidarCiudad("ciudad", ciudad); err != nil {
			return nil, err
		}
	}
	if err := ValidarTexto("nacionalidad", "La nacionalidad", texto("nacionalidad", ""), 0, 60); err != nil {
		return nil, err
	}
	if err := ValidarTexto("descripcion", "La descripcion", texto("descripcion", ""), 0, 1000); err != nil {
		return nil, err
	}
	// Campos del asistente de registro, que ahora se completa con la cuenta ya
	// creada. Se valida todo antes de escribir nada.
	fila := map[string]any{
		"Nombre":       texto("nombre", actual.Nombre),
		"Apellido":     texto("apellido", actual.Apellido),
		"Telefono":     texto("telefono", actual.Telefono),
		"Ciudad":       texto("ciudad", actual.Ciudad),
		"Nacionalidad": texto("nacionalidad", actual.Nacionalidad),
		"FotoUrl":      texto("fotoUrl", actual.FotoUrl),
	}
	if viene("fechaNacimiento") {
		f, err := ValidarFechaNacimiento(texto("fechaNacimiento", ""))
		if err != nil {
			return nil, err
		}
		fila["FechaNacimiento"] = f
	}
	documento := texto("documento", "")
	if documento != "" {
		n := normalizar(fila["Nacionalidad"].(string))
		if err := ValidarDocumento("documento", documento, n == "" || n == "colombiana"); err != nil {
			return nil, err
		}
	}
	empleo, hayEmpleo := empleoDesdeCambios(cambios)
	if hayEmpleo {
		errs := []error{
			ValidarTexto("barrio", "El barrio", empleo.Barrio, 0, 100),
			ValidarTexto("experiencia", "La experiencia", empleo.Experiencia, 0, 1000),
		}
		for _, err := range errs {
			if err != nil {
				return nil, err
			}
		}
	}
	if c.perfil != nil {
		if g := texto("genero", ""); g != "" {
			id, err := c.perfil.IDGenero(ctx, g)
			if err != nil {
				return nil, err
			}
			fila["IdGenero"] = id
		}
		if documento != "" {
			if err := c.perfil.FijarDocumento(ctx, id, fila["Nacionalidad"].(string), documento); err != nil {
				return nil, err
			}
		}
		if hayEmpleo {
			rol := models.RolEmpleado
			if actual.IdRolesUsuarios != nil {
				rol = rolDesdeBase(actual.IdRolesUsuarios.Nombre)
			}
			if err := c.perfil.ActualizarEmpleo(ctx, id, rol, empleo); err != nil {
				return nil, err
			}
		}
	}

	// La descripcion vive en el perfil de empleo, no en el usuario.
	if viene("descripcion") && c.perfil != nil {
		if err := c.perfil.ActualizarBio(ctx, id, texto("descripcion", "")); err != nil {
			return nil, err
		}
	}
	if lista, ok := cambios["especialidades"].([]any); ok && c.perfil != nil {
		nombres := make([]string, 0, len(lista))
		for _, v := range lista {
			if s, ok := v.(string); ok {
				nombres = append(nombres, s)
			}
		}
		if err := c.perfil.FijarEspecialidades(ctx, id, nombres); err != nil {
			return nil, err
		}
	}

	// El correo no se cambia desde aqui: es la identidad de acceso y
	// cambiarlo sin verificacion permitiria secuestrar la cuenta.
	if err := c.core.Fijar(ctx, "usuarios/"+strconv.Itoa(id), fila); err != nil {
		return nil, err
	}

	// La respuesta del PUT no siempre trae el rol resuelto; se relee.
	completo, err := c.porID(ctx, id)
	if err != nil {
		return nil, err
	}
	u := c.aDominio(*completo)
	u.Verificado = c.perfil.Verificado(ctx, id)
	return &u, nil
}
