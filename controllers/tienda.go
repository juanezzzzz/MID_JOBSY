package controllers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"api_MID/models"
	"api_MID/services"
)

// CatalogoController expone lo que se puede ver sin sesion: productos,
// categorias, metodos de pago y planes.
type CatalogoController struct {
	BaseController
}

// Productos devuelve productos paginados, filtrando por ?categoria.
// GET /api/tienda/productos.
func (c *CatalogoController) Productos() {
	pag, err := svc.Tienda.Productos(c.Contexto(), c.Ctx.Request.URL.Query().Get("categoria"), c.Entero("page"), c.Entero("pageSize"))
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, pag)
}

// DetalleProducto devuelve un producto por su :id.
// GET /api/tienda/productos/:id.
func (c *CatalogoController) DetalleProducto() {
	p, err := svc.Tienda.ProductoPorID(c.Contexto(), c.ParamID())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, p)
}

// Categorias lista las categorias de la tienda. GET /api/catalogo/categorias.
func (c *CatalogoController) Categorias() {
	cats, err := svc.Tienda.Categorias(c.Contexto())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, cats)
}

// MetodosPago lista los metodos de pago disponibles (tarjeta, PSE, saldo...).
// GET /api/tienda/metodos-pago.
func (c *CatalogoController) MetodosPago() {
	items, err := svc.Pagos.MetodosDisponibles(c.Contexto())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// Planes lista los planes de suscripcion disponibles.
// GET /api/suscripciones/planes.
func (c *CatalogoController) Planes() {
	items, err := svc.Suscripciones.Planes(c.Contexto())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// TiendaController atiende el carrito, los pedidos, los pagos y el saldo del usuario.
type TiendaController struct {
	SesionController
}

// idempotencia evita cobrar dos veces un pedido o una recarga reenviados.
var idempotencia = services.NuevaIdempotencia(24 * time.Hour)

// claveIdempotencia arma la clave por usuario y operacion a partir del header
// Idempotency-Key. Sin header devuelve "" (la operacion corre siempre).
func (c *TiendaController) claveIdempotencia(usuario, operacion string) (string, error) {
	k := strings.TrimSpace(c.Ctx.Input.Header("Idempotency-Key"))
	if k == "" {
		return "", nil
	}
	if len(k) > 100 {
		return "", models.Validacion("La clave de idempotencia es demasiado larga.")
	}
	return usuario + "|" + operacion + "|" + k, nil
}

// CrearPedido hace el checkout: crea el pedido y lo cobra con el metodo
// indicado. Responde 201 con el pedido. POST /api/tienda/pedidos.
func (c *TiendaController) CrearPedido() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p services.PeticionCheckout
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	clave, err := c.claveIdempotencia(id, "pedidos")
	if err != nil {
		c.Fallo(err)
		return
	}
	pedido, err := idempotencia.Ejecutar(clave, func() (any, error) {
		return svc.Tienda.Checkout(c.Contexto(), id, p)
	})
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, pedido)
}

// MisPedidos lista los pedidos del usuario. GET /api/tienda/pedidos/mios.
func (c *TiendaController) MisPedidos() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	items, err := svc.Tienda.MisPedidos(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// ValidarCupon comprueba un cupon contra un subtotal y devuelve el descuento
// aplicable. POST /api/tienda/cupones/validar.
func (c *TiendaController) ValidarCupon() {
	var p struct {
		Codigo   string  `json:"codigo"`
		Subtotal float64 `json:"subtotal"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Tienda.ValidarCupon(c.Contexto(), p.Codigo, p.Subtotal)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, dato)
}

// MiCarrito devuelve el carrito abierto del usuario. GET /api/tienda/carrito.
func (c *TiendaController) MiCarrito() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Carrito.Mio(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, dato)
}

// AgregarAlCarrito suma la cantidad indicada de un producto al carrito.
// POST /api/tienda/carrito.
func (c *TiendaController) AgregarAlCarrito() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		ProductoID string `json:"productoId"`
		Cantidad   int    `json:"cantidad"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Carrito.Agregar(c.Contexto(), id, p.ProductoID, p.Cantidad)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, dato)
}

// QuitarDelCarrito elimina del carrito el producto :id por completo.
// DELETE /api/tienda/carrito/:id.
func (c *TiendaController) QuitarDelCarrito() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Carrito.Quitar(c.Contexto(), id, c.ParamID())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, dato)
}

// FijarEnCarrito deja el producto :id con una cantidad exacta; cero lo quita.
// PUT /api/tienda/carrito/:id.
func (c *TiendaController) FijarEnCarrito() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Cantidad int `json:"cantidad"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Carrito.Fijar(c.Contexto(), id, c.ParamID(), p.Cantidad)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, dato)
}

// VaciarCarrito quita todas las lineas del carrito del usuario.
// DELETE /api/tienda/carrito.
func (c *TiendaController) VaciarCarrito() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	dato, err := svc.Carrito.Vaciar(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, dato)
}

// MisMetodosGuardados lista los metodos de pago que el usuario tiene guardados.
// GET /api/tienda/metodos-guardados.
func (c *TiendaController) MisMetodosGuardados() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	items, err := svc.MetodosGuardados.Mios(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// GuardarMetodoPago guarda un metodo de pago del usuario (el numero se
// almacena enmascarado). Responde 201. POST /api/tienda/metodos-guardados.
func (c *TiendaController) GuardarMetodoPago() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		MetodoID     string `json:"metodoId"`
		Alias        string `json:"alias"`
		NumeroCuenta string `json:"numeroCuenta"`
		EsPrincipal  bool   `json:"esPrincipal"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	m, err := svc.MetodosGuardados.Guardar(c.Contexto(), id, p.MetodoID, p.Alias, p.NumeroCuenta, p.EsPrincipal)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, m)
}

// BorrarMetodoPago elimina el metodo guardado :id del usuario. Responde 204.
// DELETE /api/tienda/metodos-guardados/:id.
func (c *TiendaController) BorrarMetodoPago() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.MetodosGuardados.Borrar(c.Contexto(), id, c.ParamID()); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// MiSaldo devuelve el saldo interno (monedero) del usuario.
// GET /api/tienda/saldo.
func (c *TiendaController) MiSaldo() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	s, err := svc.Monedero.De(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, s)
}

// MisPagos lista el historial de pagos del usuario. GET /api/tienda/pagos/mios.
func (c *TiendaController) MisPagos() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	items, err := svc.Pagos.Mios(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, items)
}

// ResenasProducto lista las opiniones de un producto. Publica.
// GET /api/tienda/productos/:id/resenas.
func (c *CatalogoController) ResenasProducto() {
	l, err := svc.ResenasProductos.DeProducto(c.Contexto(), c.ParamID())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, l)
}

// PublicarResenaProducto guarda la opinion del usuario con hasta 3 fotos.
// POST /api/tienda/productos/:id/resenas (multipart: calificacion, titulo,
// comentario, fotos).
func (c *TiendaController) PublicarResenaProducto() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	r := c.Ctx.Request
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		c.Fallo(models.Validacion("El formulario no es valido o las fotos pesan demasiado."))
		return
	}
	cal, _ := strconv.Atoi(r.FormValue("calificacion"))
	// Primero la regla (compro y no reseno aun): una resena rechazada no
	// debe dejar fotos huerfanas en disco.
	if _, err := svc.ResenasProductos.Elegible(c.Contexto(), id, c.ParamID()); err != nil {
		c.Fallo(err)
		return
	}
	fotos, err := c.recibirArchivos("fotos", "resenas", 3)
	if err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.ResenasProductos.Publicar(c.Contexto(), id, c.ParamID(), services.PeticionResenaProducto{
		Calificacion: cal, Titulo: r.FormValue("titulo"), Comentario: r.FormValue("comentario"), Fotos: fotos,
	})
	if err != nil {
		// Resena rechazada (validacion o duplicada a la vez): sus fotos sobran.
		services.BorrarSubidos(c.Contexto(), svc.Almacen, fotos...)
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, res)
}

// PuedoResenar dice si el usuario puede resenar el producto :id y, si no,
// por que. GET /api/tienda/productos/:id/resenas/puedo.
func (c *TiendaController) PuedoResenar() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	res := map[string]any{"puede": true}
	if _, err := svc.ResenasProductos.Elegible(c.Contexto(), id, c.ParamID()); err != nil {
		var e *models.Error
		if !errors.As(err, &e) || (e.Status != http.StatusForbidden && e.Status != http.StatusConflict) {
			c.Fallo(err)
			return
		}
		res = map[string]any{"puede": false, "motivo": e.Mensaje}
	}
	c.Responder(http.StatusOK, res)
}

// SuscribirBoletin agrega un correo al boletin del blog. Publica.
// POST /api/usuarios/boletin con {"correo"}.
func (c *CatalogoController) SuscribirBoletin() {
	var p struct {
		Correo string `json:"correo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	if err := svc.Boletin.Suscribir(c.Contexto(), p.Correo); err != nil {
		c.Fallo(err)
		return
	}
	c.SinContenido()
}

// CancelarPedido: el comprador anula un pedido que aun no salio (MID#55).
// POST /api/tienda/pedidos/:id/cancelar con {"motivo"}.
func (c *TiendaController) CancelarPedido() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Motivo string `json:"motivo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Tienda.CancelarPorComprador(c.Contexto(), id, c.ParamID(), p.Motivo)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// SolicitarDevolucion: retracto de un pedido entregado (MID#55).
// POST /api/tienda/pedidos/:id/devolucion con {"motivo"}.
func (c *TiendaController) SolicitarDevolucion() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Motivo string `json:"motivo"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Tienda.SolicitarDevolucion(c.Contexto(), id, c.ParamID(), p.Motivo, time.Now())
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// ConfirmarPagoDemo aprueba o rechaza un PSE desde el banco de pruebas.
// POST /api/tienda/pagos/:id/demo con {"aprobado": true|false}.
func (c *TiendaController) ConfirmarPagoDemo() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Aprobado bool `json:"aprobado"`
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	res, err := svc.Pagos.ConfirmarDemo(c.Contexto(), id, c.ParamID(), p.Aprobado)
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusOK, res)
}

// RecargarSaldo cobra con tarjeta y abona el monto al saldo Jobsy.
// POST /api/tienda/saldo/recargar con {"monto","metodoPago","titular","ultimos4"}.
func (c *TiendaController) RecargarSaldo() {
	id, err := c.UsuarioActual()
	if err != nil {
		c.Fallo(err)
		return
	}
	var p struct {
		Monto float64 `json:"monto"`
		services.DatosPago
	}
	if err := c.LeerJSON(&p); err != nil {
		c.Fallo(err)
		return
	}
	u, err := svc.Cuentas.Perfil(c.Contexto(), id)
	if err != nil {
		c.Fallo(err)
		return
	}
	uid, _ := strconv.Atoi(id)
	clave, err := c.claveIdempotencia(id, "recargar")
	if err != nil {
		c.Fallo(err)
		return
	}
	res, err := idempotencia.Ejecutar(clave, func() (any, error) {
		return svc.Pagos.Recargar(c.Contexto(), uid, u.Email, p.Monto, p.DatosPago)
	})
	if err != nil {
		c.Fallo(err)
		return
	}
	c.Responder(http.StatusCreated, res)
}
