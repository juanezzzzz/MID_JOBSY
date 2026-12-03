package controllers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"

	"api_MID/models"
	"api_MID/services"
)

// Claves con que un controlador deja datos para la fila de auditoria de su
// peticion (Login y Registro no tienen token, pero si saben quien entro).
const (
	datoAuditUsuario = "auditoria_usuario"
	datoAuditDetalle = "auditoria_detalle"
)

// Auditar deja en soporte.auditoria una fila por peticion: quien (usuario del
// token o el que acaba de entrar), que ruta, con que resultado, desde que IP,
// navegador y dispositivo. No guarda cuerpos: llevan contrasenas y documentos.
//
// Va despues de CORS, asi que las OPTIONS no se registran.
func Auditar(siguiente web.FilterFunc) web.FilterFunc {
	return func(ctx *beecontext.Context) {
		siguiente(ctx)
		if svc == nil || svc.Auditoria == nil {
			return
		}
		e := eventoDesde(ctx, services.AccionPeticion)
		e.Estado = ctx.ResponseWriter.Status
		if e.Estado == 0 {
			e.Estado = http.StatusOK
		}
		if omitirEnBitacora(ctx.Request, e.Estado) {
			return
		}
		if d, ok := ctx.Input.GetData(datoAuditDetalle).(string); ok {
			e.Detalle = d
		}
		svc.Auditoria.Encolar(e)
	}
}

// CabeceraRefresco la manda el front en las consultas que hace solo, sin que
// el usuario haga nada (refresco de listas, campana de avisos).
const CabeceraRefresco = "X-Jobsy-Refresco"

// omitirEnBitacora (MID#39): no se registran la salud ni los GET de refresco
// automatico que salieron bien; un admin con Reportes abierto dejaba 720
// filas por hora. Las escrituras y los fallos (401, 403, 5xx) se registran
// siempre, lleven o no la cabecera.
func omitirEnBitacora(r *http.Request, estado int) bool {
	if r.URL.Path == "/api/salud" {
		return true
	}
	return r.Method == http.MethodGet && r.Header.Get(CabeceraRefresco) == "1" && estado < 400
}

// eventoDesde arma la parte comun del evento a partir de la peticion.
//
// La MAC del equipo no viaja en HTTP: el navegador no la expone. Lo mas
// cercano es X-Dispositivo, un id aleatorio que el front guarda en el
// navegador y manda en cada peticion.
func eventoDesde(ctx *beecontext.Context, accion string) services.EventoAuditoria {
	r := ctx.Request
	ruta := r.URL.Path
	if r.URL.RawQuery != "" {
		ruta += "?" + r.URL.RawQuery
	}
	e := services.EventoAuditoria{
		Accion:        accion,
		Metodo:        r.Method,
		Ruta:          ruta,
		Ip:            clienteIP(r),
		AgenteUsuario: r.UserAgent(),
		Dispositivo:   r.Header.Get("X-Dispositivo"),
		PeticionId:    PeticionID(r.Context()),
	}
	id := ""
	if cl, ok := services.ClaimsDesdeCtx(r.Context()); ok {
		id = cl.UsuarioID
	} else if v, ok := ctx.Input.GetData(datoAuditUsuario).(string); ok {
		id = v
	}
	if n, err := strconv.Atoi(id); err == nil && n > 0 {
		e.IdUsuarios = &n
	}
	return e
}

// detalleJSON serializa un detalle pequeno para la bitacora.
func detalleJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// LegalController registra la aceptacion de documentos legales con sesion
// abierta (checkout, perfil de empleado, nueva version de terminos).
type LegalController struct {
	SesionController
}

// Aceptar guarda la aceptacion en la bitacora antes de responder: si no queda
// guardada, el front no debe seguir. Responde 204.
// POST /api/legal/aceptaciones con {"aceptaciones":[{"documento","version"}]}.
func (c *LegalController) Aceptar() {
	var p struct {
		Aceptaciones []models.AceptacionLegal `json:"aceptaciones"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	detalle, err := services.ValidarAceptaciones(p.Aceptaciones)
	if err != nil {
		c.Fallo(err)
		return
	}
	e := eventoDesde(c.Ctx, services.AccionAceptacionLegal)
	e.Estado = http.StatusNoContent
	e.Detalle = detalle
	if err := svc.Auditoria.Guardar(c.Contexto(), e); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// MisAceptaciones devuelve {documento: version} con la ultima version que el
// usuario acepto de cada documento. GET /api/legal/aceptaciones.
func (c *LegalController) MisAceptaciones() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	n, err := strconv.Atoi(id)
	if err != nil {
		c.Fallo(models.Validacion("Sesion invalida."))
		return
	}
	res, err := svc.Auditoria.MisAceptaciones(c.Contexto(), n)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// AdminAuditoriaController es la consulta de la bitacora en el panel admin.
type AdminAuditoriaController struct {
	AdminController
}

// Listar filtra por ?email, ?usuario (id), ?accion, ?ip, ?desde, ?hasta
// (RFC3339), ?page y ?pageSize. GET /api/admin/auditoria.
func (c *AdminAuditoriaController) Listar() {
	q := c.Ctx.Input.Query
	pag, err := svc.Auditoria.Listar(c.Contexto(), services.FiltroAuditoria{
		Email:     q("email"),
		UsuarioID: c.Entero("usuario"),
		Accion:    q("accion"),
		IP:        q("ip"),
		Desde:     q("desde"),
		Hasta:     q("hasta"),
		Pagina:    c.Entero("page"),
		Tamano:    c.Entero("pageSize"),
	})
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, pag)
}
