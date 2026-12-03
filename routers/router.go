// Package routers declara las rutas del middleware con el prefijo /api que
// espera el frontend (environment.apiUrl acaba en /api).
//
// Quien puede llamar a cada ruta no se decide aqui sino en el tipo del
// controlador: los que embeben SesionController exigen token y los que
// embeben AdminController exigen ademas el rol. Ver controllers/base.go.
package routers

import (
	"api_MID/controllers"

	beego "github.com/beego/beego/v2/server/web"
)

// init instala los filtros globales y el manejo de errores, y registra todas
// las rutas de la API con su controlador.
func init() {
	// Filtros transversales, en orden de ejecucion. Los panicos los recoge
	// controllers.Recuperar, instalado como RecoverFunc de Beego.
	beego.InsertFilterChain("*", controllers.ConPeticionID)
	beego.InsertFilterChain("*", controllers.Registrar)
	beego.InsertFilterChain("*", controllers.CORS)
	beego.InsertFilterChain("*", controllers.Auditar)
	beego.InsertFilterChain("*", controllers.LimitarPeticiones(240, 120))
	// Mas estricto donde se adivinan contrasenas o se envian correos.
	for _, r := range []string{"/api/usuarios/login", "/api/usuarios/login/google", "/api/usuarios/login/codigo", "/api/usuarios/doble-factor/*", "/api/usuarios/recuperar", "/api/usuarios/restablecer"} {
		beego.InsertFilterChain(r, controllers.LimitarPeticiones(30, 10))
	}

	beego.BConfig.RecoverFunc = controllers.Recuperar
	controllers.RegistrarErrores()

	// ---- Publicas ----
	beego.Router("/api/salud", &controllers.SaludController{}, "get:Salud")

	beego.Router("/api/usuarios/login", &controllers.CuentasController{}, "post:Login")
	beego.Router("/api/usuarios/login/google", &controllers.CuentasController{}, "get:ConfigGoogle;post:LoginGoogle")
	beego.Router("/api/usuarios/login/codigo", &controllers.CuentasController{}, "post:LoginCodigo")
	beego.Router("/api/usuarios/registro", &controllers.CuentasController{}, "post:Registro")
	beego.Router("/api/usuarios/recuperar", &controllers.CuentasController{}, "post:Recuperar")
	beego.Router("/api/usuarios/restablecer", &controllers.CuentasController{}, "post:Restablecer")

	// El buscador de empleados y el de ofertas no exigen sesion en el front.
	// Las rutas literales ganan a las de parametro: /destacados no es un :id.
	beego.Router("/api/usuarios/empleados", &controllers.EmpleadosController{}, "get:Listar")
	beego.Router("/api/usuarios/especialidades", &controllers.EmpleadosController{}, "get:Especialidades")
	beego.Router("/api/usuarios/empleados/destacados", &controllers.EmpleadosController{}, "get:Destacados")
	beego.Router("/api/usuarios/empleados/:id", &controllers.EmpleadosController{}, "get:Detalle")
	beego.Router("/api/usuarios/empleados/:id/resenas", &controllers.EmpleadosController{}, "get:Resenas")
	beego.Router("/api/usuarios/empleados/:id/disponibilidad", &controllers.EmpleadosController{}, "get:Disponibilidad")

	beego.Router("/api/empleo/ofertas", &controllers.OfertasController{}, "get:Listar")
	beego.Router("/api/empleo/ofertas/destacadas", &controllers.OfertasController{}, "get:Destacadas")
	beego.Router("/api/empleo/ofertas/:id", &controllers.OfertasController{}, "get:Detalle")

	beego.Router("/api/tienda/productos", &controllers.CatalogoController{}, "get:Productos")
	beego.Router("/api/tienda/productos/:id", &controllers.CatalogoController{}, "get:DetalleProducto")
	// GET publico; POST exige sesion: van en controladores distintos porque la sesion la pide el tipo.
	beego.Router("/api/tienda/productos/:id/resenas", &controllers.CatalogoController{}, "get:ResenasProducto")
	beego.Router("/api/catalogo/categorias", &controllers.CatalogoController{}, "get:Categorias")
	beego.Router("/api/suscripciones/planes", &controllers.CatalogoController{}, "get:Planes")
	beego.Router("/api/tienda/metodos-pago", &controllers.CatalogoController{}, "get:MetodosPago")

	beego.Router("/archivos/*", &controllers.ArchivosController{}, "get:Servir")
	beego.Router("/api/archivos/*", &controllers.ArchivosPrivadosController{}, "get:Servir")

	// La notificacion la manda el proveedor de pago, que no trae sesion: la
	// protege la firma, no el token.
	beego.Router("/api/tienda/pagos/notificacion", &controllers.PasarelaController{}, "post:Notificacion")
	beego.Router("/api/tienda/pagos/:id/demo", &controllers.TiendaController{}, "post:ConfirmarPagoDemo")

	// ---- Con sesion ----
	beego.Router("/api/usuarios/perfil", &controllers.PerfilController{}, "get:Perfil;put:ActualizarPerfil")
	beego.Router("/api/usuarios/perfil/foto", &controllers.PerfilController{}, "post:SubirFoto")
	beego.Router("/api/usuarios/password", &controllers.PerfilController{}, "put:CambiarPassword")
	beego.Router("/api/usuarios/doble-factor", &controllers.PerfilController{}, "get:DobleFactor")
	beego.Router("/api/usuarios/doble-factor/activar", &controllers.PerfilController{}, "post:ActivarDobleFactor")
	beego.Router("/api/usuarios/doble-factor/confirmar", &controllers.PerfilController{}, "post:ConfirmarDobleFactor")
	beego.Router("/api/usuarios/doble-factor/desactivar", &controllers.PerfilController{}, "post:DesactivarDobleFactor")
	beego.Router("/api/usuarios/baja", &controllers.PerfilController{}, "post:DarDeBaja")
	beego.Router("/api/usuarios/baja/resumen", &controllers.PerfilController{}, "get:ResumenBaja")
	beego.Router("/api/usuarios/logout", &controllers.PerfilController{}, "post:CerrarSesion")
	beego.Router("/api/usuarios/hoja-de-vida", &controllers.PerfilController{}, "get:HojaVida;put:ActualizarHojaVida")
	beego.Router("/api/usuarios/disponibilidad", &controllers.PerfilController{}, "get:MiDisponibilidad;put:FijarDisponibilidad")
	beego.Router("/api/usuarios/documentos", &controllers.PerfilController{}, "get:MisDocumentos;post:SubirDocumento")
	beego.Router("/api/usuarios/resenas", &controllers.PerfilController{}, "post:PublicarResena")
	beego.Router("/api/usuarios/notificaciones", &controllers.PerfilController{}, "get:MisNotificaciones")
	beego.Router("/api/usuarios/notificaciones/leidas", &controllers.PerfilController{}, "post:MarcarTodasLeidas")
	beego.Router("/api/usuarios/notificaciones/:id/leida", &controllers.PerfilController{}, "post:MarcarNotificacionLeida")
	beego.Router("/api/usuarios/configuracion", &controllers.PerfilController{}, "get:MiConfiguracion;put:ActualizarConfiguracion")
	beego.Router("/api/usuarios/guardados", &controllers.PerfilController{}, "get:MisGuardados;post:GuardarPerfil")
	beego.Router("/api/usuarios/guardados/:id", &controllers.PerfilController{}, "delete:QuitarGuardado")
	beego.Router("/api/tienda/productos/:id/resenas", &controllers.TiendaController{}, "post:PublicarResenaProducto")
	beego.Router("/api/tienda/productos/:id/resenas/puedo", &controllers.TiendaController{}, "get:PuedoResenar")

	// GET /api/empleo/ofertas es publico (OfertasController); POST exige sesion.
	beego.Router("/api/empleo/ofertas", &controllers.EmpleoController{}, "post:CrearOferta")
	beego.Router("/api/empleo/postulaciones", &controllers.EmpleoController{}, "post:Postular")
	beego.Router("/api/empleo/postulaciones/mias", &controllers.EmpleoController{}, "get:MisPostulaciones")
	beego.Router("/api/empleo/postulaciones/:id", &controllers.EmpleoController{}, "delete:RetirarPostulacion")
	beego.Router("/api/empleo/postulaciones/:id/estado", &controllers.EmpleoController{}, "put:EstadoPostulacion")
	// Lado del empleador: sus ofertas, sus fotos y quienes se postulan.
	beego.Router("/api/empleo/ofertas/mias", &controllers.EmpleoController{}, "get:MisOfertas")
	beego.Router("/api/empleo/ofertas/:id/postulaciones", &controllers.EmpleoController{}, "get:PostulacionesRecibidas")
	beego.Router("/api/empleo/ofertas/:id/estado", &controllers.EmpleoController{}, "put:EstadoOferta")
	beego.Router("/api/empleo/ofertas/:id/fotos", &controllers.EmpleoController{}, "post:SubirFotoOferta")
	beego.Router("/api/empleo/contrataciones", &controllers.EmpleoController{}, "post:Contratar")
	beego.Router("/api/empleo/contrataciones/mias", &controllers.EmpleoController{}, "get:MisContrataciones")
	beego.Router("/api/empleo/contrataciones/directa", &controllers.EmpleoController{}, "post:ContratarDirecto")
	beego.Router("/api/empleo/contrataciones/:id", &controllers.EmpleoController{}, "get:DetalleContratacion")
	beego.Router("/api/empleo/contrataciones/:id/finalizar", &controllers.EmpleoController{}, "post:FinalizarContratacion")
	beego.Router("/api/empleo/contrataciones/:id/cancelar", &controllers.EmpleoController{}, "post:CancelarContratacion")

	beego.Router("/api/tienda/pedidos", &controllers.TiendaController{}, "post:CrearPedido")
	beego.Router("/api/tienda/pedidos/mios", &controllers.TiendaController{}, "get:MisPedidos")
	beego.Router("/api/tienda/pedidos/:id/cancelar", &controllers.TiendaController{}, "post:CancelarPedido")
	beego.Router("/api/tienda/pedidos/:id/devolucion", &controllers.TiendaController{}, "post:SolicitarDevolucion")
	beego.Router("/api/tienda/cupones/validar", &controllers.TiendaController{}, "post:ValidarCupon")
	beego.Router("/api/tienda/carrito", &controllers.TiendaController{}, "get:MiCarrito;post:AgregarAlCarrito;delete:VaciarCarrito")
	beego.Router("/api/tienda/carrito/:id", &controllers.TiendaController{}, "delete:QuitarDelCarrito;put:FijarEnCarrito")
	beego.Router("/api/tienda/metodos-guardados", &controllers.TiendaController{}, "get:MisMetodosGuardados;post:GuardarMetodoPago")
	beego.Router("/api/tienda/metodos-guardados/:id", &controllers.TiendaController{}, "delete:BorrarMetodoPago")
	beego.Router("/api/tienda/saldo", &controllers.TiendaController{}, "get:MiSaldo")
	beego.Router("/api/tienda/saldo/recargar", &controllers.TiendaController{}, "post:RecargarSaldo")
	beego.Router("/api/tienda/pagos/mios", &controllers.TiendaController{}, "get:MisPagos")

	beego.Router("/api/suscripciones/mi-suscripcion", &controllers.SuscripcionesController{}, "get:MiSuscripcion")
	beego.Router("/api/suscripciones/suscribir", &controllers.SuscripcionesController{}, "post:Suscribir")

	beego.Router("/api/legal/aceptaciones", &controllers.LegalController{}, "get:MisAceptaciones;post:Aceptar")

	beego.Router("/api/soporte/reportes", &controllers.SoporteController{}, "get:MisReportes;post:CrearReporte")
	beego.Router("/api/soporte/reportes/:id/mensajes", &controllers.SoporteController{}, "get:MensajesReporte;post:ResponderReporte")
	beego.Router("/api/soporte/reportes/:id/historial", &controllers.SoporteController{}, "get:HistorialReporte")

	// ---- Administracion ----
	beego.Router("/api/tienda/admin/estadisticas", &controllers.AdminTiendaController{}, "get:Estadisticas")
	beego.Router("/api/tienda/admin/ventas", &controllers.AdminTiendaController{}, "get:Ventas")
	beego.Router("/api/tienda/admin/analiticas", &controllers.AdminTiendaController{}, "get:Analiticas")
	beego.Router("/api/tienda/admin/productos-top", &controllers.AdminTiendaController{}, "get:ProductosTop")
	beego.Router("/api/tienda/admin/pedidos-recientes", &controllers.AdminTiendaController{}, "get:PedidosRecientes")
	beego.Router("/api/tienda/admin/productos", &controllers.AdminTiendaController{}, "get:Productos;post:CrearProducto")
	beego.Router("/api/tienda/admin/productos/:id", &controllers.AdminTiendaController{}, "put:ActualizarProducto;delete:BorrarProducto")
	beego.Router("/api/tienda/admin/productos/:id/stock", &controllers.AdminTiendaController{}, "post:AjustarStock")
	beego.Router("/api/tienda/admin/pedidos/:id/reembolsar", &controllers.AdminTiendaController{}, "post:Reembolsar")
	beego.Router("/api/tienda/admin/pedidos/:id/estado", &controllers.AdminTiendaController{}, "put:CambiarEstadoPedido")
	beego.Router("/api/tienda/admin/pedidos/:id/devolucion", &controllers.AdminTiendaController{}, "post:ResolverDevolucion")
	beego.Router("/api/tienda/admin/categorias", &controllers.AdminTiendaController{}, "post:CrearCategoria")
	beego.Router("/api/tienda/admin/categorias/:id", &controllers.AdminTiendaController{}, "put:RenombrarCategoria;delete:BorrarCategoria")

	beego.Router("/api/admin/auditoria", &controllers.AdminAuditoriaController{}, "get:Listar")
	beego.Router("/api/admin/documentos", &controllers.AdminDocumentosController{}, "get:Listar")
	beego.Router("/api/admin/documentos/:id", &controllers.AdminDocumentosController{}, "put:Revisar")
	beego.Router("/api/soporte/admin/reportes", &controllers.AdminSoporteController{}, "get:Reportes")
	beego.Router("/api/soporte/admin/reportes/:id", &controllers.AdminSoporteController{}, "delete:Retirar")
	beego.Router("/api/soporte/admin/reportes/:id/mensajes", &controllers.AdminSoporteController{}, "get:Mensajes;post:ResponderComoSoporte")
	beego.Router("/api/soporte/admin/reportes/:id/estado", &controllers.AdminSoporteController{}, "put:CambiarEstado")
	beego.Router("/api/soporte/admin/reportes/:id/historial", &controllers.AdminSoporteController{}, "get:Historial")
}
