package controllers

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"api_MID/services"
)

// AdminTiendaController es el panel de la tienda.
type AdminTiendaController struct {
	AdminController
}

// Estadisticas devuelve las metricas del panel (ventas, ingresos, etc.).
// GET /api/tienda/admin/estadisticas.
func (c *AdminTiendaController) Estadisticas() {
	est, err := svc.Admin.Estadisticas(c.Contexto())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, est)
}

// Analiticas devuelve las metricas del periodo ?periodo=7d|30d|12m (por
// defecto 30d). GET /api/tienda/admin/analiticas.
func (c *AdminTiendaController) Analiticas() {
	p := c.GetString("periodo")
	if p == "" {
		p = "30d"
	}
	res, err := svc.Admin.Analiticas(c.Contexto(), p, time.Now())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// Ventas devuelve la serie de ventas del ano indicado en ?ano.
// GET /api/tienda/admin/ventas.
func (c *AdminTiendaController) Ventas() {
	items, err := svc.Admin.Ventas(c.Contexto(), c.Entero("ano"))
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// ProductosTop devuelve los productos mas vendidos (acotado por ?limit).
// GET /api/tienda/admin/productos-top.
func (c *AdminTiendaController) ProductosTop() {
	items, err := svc.Admin.ProductosTop(c.Contexto(), c.Entero("limit"))
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// PedidosRecientes devuelve los ultimos pedidos (acotado por ?limit).
// GET /api/tienda/admin/pedidos-recientes.
func (c *AdminTiendaController) PedidosRecientes() {
	items, err := svc.Admin.PedidosRecientes(c.Contexto(), c.Entero("limit"))
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// Productos lista todos los productos para administrarlos (incluye inactivos).
// GET /api/tienda/admin/productos.
func (c *AdminTiendaController) Productos() {
	items, err := svc.Tienda.AdminProductos(c.Contexto())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// CrearProducto da de alta un producto. Responde 201.
// POST /api/tienda/admin/productos.
func (c *AdminTiendaController) CrearProducto() {
	var p services.PeticionProducto
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	prod, err := svc.Tienda.AdminCrearProducto(c.Contexto(), p)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, prod)
}

// ActualizarProducto modifica el producto :id. PUT /api/tienda/admin/productos/:id.
func (c *AdminTiendaController) ActualizarProducto() {
	var p services.PeticionProducto
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	prod, err := svc.Tienda.AdminActualizarProducto(c.Contexto(), c.ParamID(), p)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, prod)
}

// BorrarProducto elimina (o desactiva) el producto :id. Responde 204.
// DELETE /api/tienda/admin/productos/:id.
func (c *AdminTiendaController) BorrarProducto() {
	if err := svc.Tienda.AdminBorrarProducto(c.Contexto(), c.ParamID()); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// AjustarStock suma (o resta, si es negativo) el delta al stock del producto
// :id, con un motivo que queda en la bitacora (Front#103).
// POST /api/tienda/admin/productos/:id/stock con {"delta","motivo"}.
func (c *AdminTiendaController) AjustarStock() {
	var p struct {
		Delta  int    `json:"delta"`
		Motivo string `json:"motivo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	motivo, err := services.MotivoAjusteStock(p.Motivo)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Ctx.Input.SetData(datoAuditDetalle, detalleJSON(map[string]any{"producto": c.ParamID(), "delta": p.Delta, "motivo": motivo}))
	prod, err := svc.Tienda.AdminAjustarStock(c.Contexto(), c.ParamID(), p.Delta)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, prod)
}

// CambiarEstadoPedido mueve el pedido :id por el ciclo de envio.
// PUT /api/tienda/admin/pedidos/:id/estado con {"estado": "procesando|enviado|entregado"}.
func (c *AdminTiendaController) CambiarEstadoPedido() {
	var p struct {
		Estado string `json:"estado"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Tienda.CambiarEstadoPedido(c.Contexto(), c.ParamID(), p.Estado)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// ResolverDevolucion aprueba o rechaza la devolucion solicitada de :id.
// POST /api/tienda/admin/pedidos/:id/devolucion con {"aprobar", "motivo"}.
func (c *AdminTiendaController) ResolverDevolucion() {
	var p struct {
		Aprobar bool   `json:"aprobar"`
		Motivo  string `json:"motivo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Tienda.ResolverDevolucion(c.Contexto(), c.ParamID(), p.Aprobar, p.Motivo)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// Reembolsar deshace un pedido ya cobrado: devuelve el dinero y repone stock.
// POST /api/tienda/admin/pedidos/:id/reembolsar.
func (c *AdminTiendaController) Reembolsar() {
	var p struct {
		Motivo string `json:"motivo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Tienda.Reembolsar(c.Contexto(), c.ParamID(), p.Motivo)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// CrearCategoria crea una categoria de tienda. Responde 201.
// POST /api/tienda/admin/categorias.
func (c *AdminTiendaController) CrearCategoria() {
	var p struct {
		Nombre string `json:"nombre"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Tienda.AdminCrearCategoria(c.Contexto(), p.Nombre)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, dato)
}

// RenombrarCategoria cambia el nombre de la categoria :id.
// PUT /api/tienda/admin/categorias/:id.
func (c *AdminTiendaController) RenombrarCategoria() {
	var p struct {
		Nombre string `json:"nombre"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Tienda.AdminRenombrarCategoria(c.Contexto(), c.ParamID(), p.Nombre)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, dato)
}

// BorrarCategoria elimina la categoria :id. Responde 204. Con ?moverA=<id>
// sus productos pasan antes a esa categoria.
// DELETE /api/tienda/admin/categorias/:id[?moverA=:id].
func (c *AdminTiendaController) BorrarCategoria() {
	if err := svc.Tienda.AdminBorrarCategoria(c.Contexto(), c.ParamID(), c.GetString("moverA")); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// AdminSoporteController atiende los reportes de todos los usuarios.
type AdminSoporteController struct {
	AdminController
}

// Reportes lista los reportes de todos los usuarios.
// GET /api/soporte/admin/reportes.
func (c *AdminSoporteController) Reportes() {
	asignado := 0
	if c.GetString("asignado") == "yo" {
		id, _ := c.UsuarioActual()
		asignado, _ = strconv.Atoi(id)
	}
	items, err := svc.Soporte.Todos(c.Contexto(), asignado)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// Mensajes devuelve la conversacion del reporte :id (vista de soporte, sin
// exigir que sea propio). GET /api/soporte/admin/reportes/:id/mensajes.
func (c *AdminSoporteController) Mensajes() {
	items, err := svc.Soporte.MensajesAdmin(c.Contexto(), c.ParamID())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// ResponderComoSoporte agrega un mensaje al reporte :id firmado como el agente
// de soporte del token. Responde 201.
// POST /api/soporte/admin/reportes/:id/mensajes.
func (c *AdminSoporteController) ResponderComoSoporte() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Texto string `json:"texto"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	m, err := svc.Soporte.ResponderComoSoporte(c.Contexto(), id, c.ParamID(), p.Texto)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, m)
}

// CambiarEstado mueve el reporte :id a otro estado segun la maquina de
// estados; volver atras o cerrar sin responder exige motivo (MID#64).
// PUT /api/soporte/admin/reportes/:id/estado con {"estado","motivo"}.
func (c *AdminSoporteController) CambiarEstado() {
	agente, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Estado string `json:"estado"`
		Motivo string `json:"motivo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	rep, err := svc.Soporte.CambiarEstado(c.Contexto(), agente, c.ParamID(), p.Estado, p.Motivo)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, rep)
}

// Retirar oculta el reporte :id con motivo obligatorio. Responde 204.
// DELETE /api/soporte/admin/reportes/:id?motivo=...
func (c *AdminSoporteController) Retirar() {
	agente, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.Soporte.Retirar(c.Contexto(), agente, c.ParamID(), c.GetString("motivo")); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// Historial devuelve los cambios de estado del reporte :id.
// GET /api/soporte/admin/reportes/:id/historial.
func (c *AdminSoporteController) Historial() {
	items, err := svc.Soporte.Historial(c.Contexto(), "", true, c.ParamID())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// AdminDocumentosController revisa los documentos de verificacion (MID#37).
type AdminDocumentosController struct {
	AdminController
}

// Listar devuelve la cola de documentos en ?estado (por defecto pendiente),
// con el nombre y correo del titular. GET /api/admin/documentos.
func (c *AdminDocumentosController) Listar() {
	items, err := svc.PerfilEmpleado.DocumentosPorEstado(c.Contexto(), c.GetString("estado"))
	if err != nil {
		c.Fallo(err)
		return
	}
	for i := range items {
		if u, err := svc.Cuentas.Perfil(c.Contexto(), items[i].UsuarioID); err == nil {
			items[i].Nombre, items[i].Email = strings.TrimSpace(u.Nombre+" "+u.Apellido), u.Email
		}
	}
	c.Responder(http.StatusOK, items)
}

// Revisar aprueba o rechaza un documento pendiente y avisa al titular.
// PUT /api/admin/documentos/:id con {"estado":"verificado"|"rechazado","motivo"}.
func (c *AdminDocumentosController) Revisar() {
	var p struct {
		Estado string `json:"estado"`
		Motivo string `json:"motivo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	d, err := svc.PerfilEmpleado.RevisarDocumento(c.Contexto(), c.Ctx.Input.Param(":id"), p.Estado, p.Motivo)
	if err != nil {
		c.Fallo(err)
		return
	}
	// La decision queda en la bitacora con quien la tomo (el admin del token).
	c.Ctx.Input.SetData(datoAuditDetalle, detalleJSON(map[string]string{
		"documento": d.ID, "titular": d.UsuarioID, "decision": p.Estado, "motivo": d.Notas}))

	titulo, cuerpo := "Documento verificado", "Revisamos tu documento ("+d.Tipo+") y quedo verificado."
	if p.Estado == "rechazado" {
		titulo, cuerpo = "Documento rechazado", "Revisamos tu documento ("+d.Tipo+") y no lo pudimos aprobar: "+d.Notas+" Puedes subir uno nuevo desde tu perfil."
	}
	if titular, err := strconv.Atoi(d.UsuarioID); err == nil {
		if err := svc.Notificaciones.Crear(c.Contexto(), titular, services.EvDocumento, titulo, cuerpo, "/app/perfil"); err != nil {
			slog.Warn("no se pudo avisar la revision del documento", "documento", d.ID, "error", err)
		}
	}
	c.Responder(http.StatusOK, d)
}
