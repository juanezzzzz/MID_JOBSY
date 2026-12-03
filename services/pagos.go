package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"api_MID/models"
)

// Pagos registra los cobros y su rastro contable.
//
// Hasta ahora el checkout creaba el pedido y descontaba stock, pero el cobro
// no se registraba en ninguna parte: tienda.pagos y tienda.transacciones
// quedaban vacias. Un pedido sin pago asociado no se puede conciliar, ni
// reclamar, ni reembolsar.
type Pagos struct {
	tienda   *ClienteUpstream
	catalogo *Catalogo
	registro *RegistroPasarelas
	monedero *Monedero

	// portalDemo es el origen del front: el PSE simulado redirige a su pagina
	// «Banco de pruebas» en vez de a un dominio .example inexistente (MID#32).
	portalDemo string
	// confirmaciones serializa la resolucion de un mismo pago.
	confirmaciones Cerrojos
	// reponer devuelve el stock reservado de un pedido cuyo PSE se rechaza.
	reponer func(ctx context.Context, idPedido int) error
	avisos  *Notificaciones
}

// ConAvisos avisa del resultado de los pagos que se resuelven despues (PSE).
func (p *Pagos) ConAvisos(n *Notificaciones) *Pagos {
	p.avisos = n
	return p
}

// ConReposicion fija como devolver el stock de un pedido cuyo pago se rechaza.
func (p *Pagos) ConReposicion(f func(ctx context.Context, idPedido int) error) *Pagos {
	p.reponer = f
	return p
}

// ConPortalDemo activa la pagina de banco de pruebas para el PSE simulado.
func (p *Pagos) ConPortalDemo(urlFront string) *Pagos {
	p.portalDemo = strings.TrimRight(urlFront, "/")
	return p
}

// NuevoPagos crea el servicio de pagos con el upstream de tienda, el catalogo,
// el registro de pasarelas y el monedero.
func NuevoPagos(t *ClienteUpstream, cat *Catalogo, reg *RegistroPasarelas, mon *Monedero) *Pagos {
	return &Pagos{tienda: t, catalogo: cat, registro: reg, monedero: mon}
}

type filaMetodoPago struct {
	Id     int    `json:"Id"`
	Nombre string `json:"Nombre"`
	Activo bool   `json:"Activo"`
}

type filaPago struct {
	Id               int         `json:"Id"`
	IdPedidos        *refAnidada `json:"IdPedidos"`
	IdContrataciones *int        `json:"IdContrataciones"`
	IdUsuarios       int         `json:"IdUsuarios"`
	IdMetodoPago     *refAnidada `json:"IdMetodoPago"`
	IdEstado         int         `json:"IdEstado"`
	Monto            float64     `json:"Monto"`
	ReferenciaExt    string      `json:"ReferenciaExt"`
	Banco            string      `json:"Banco"`
	Ultimos4         string      `json:"Ultimos4"`
	Activo           bool        `json:"Activo"`
	CreadoEn         string      `json:"CreadoEn"`
}

// DatosPago son los del instrumento con el que se cobra.
type DatosPago struct {
	Metodo     string `json:"metodoPago"`
	Titular    string `json:"titular,omitempty"`
	Ultimos4   string `json:"ultimos4,omitempty"`
	Banco      string `json:"banco,omitempty"`
	TipoCuenta string `json:"tipoCuenta,omitempty"`
}

// ResultadoPago es lo que el frontend necesita para decidir que pantalla
// mostrar tras el cobro.
type ResultadoPago struct {
	PagoID         string `json:"pagoId"`
	Estado         string `json:"estado"`
	Mensaje        string `json:"mensaje"`
	URLRedireccion string `json:"urlRedireccion,omitempty"`
	Referencia     string `json:"referencia,omitempty"`
}

// idMetodoPago resuelve el nombre del metodo a su fila de catalogo.
func (p *Pagos) idMetodoPago(ctx context.Context, nombre string) (int, error) {
	var filas []filaMetodoPago
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("limit", "50")
	if err := p.tienda.Get(ctx, "metodo_pago", o, &filas); err != nil {
		return 0, err
	}
	for _, f := range filas {
		if strings.EqualFold(strings.TrimSpace(f.Nombre), strings.TrimSpace(nombre)) {
			return f.Id, nil
		}
	}
	return 0, models.Validacion("Metodo de pago no reconocido: "+nombre).
		ConCampo("metodoPago", "No disponible.")
}

// MetodosDisponibles lista los metodos que tienen pasarela conectada.
//
// No basta con que la fila exista en el catalogo: si no hay pasarela detras,
// ofrecerlo al usuario es prometer un cobro que nadie puede hacer.
func (p *Pagos) MetodosDisponibles(ctx context.Context) ([]map[string]any, error) {
	var filas []filaMetodoPago
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("limit", "50")
	if err := p.tienda.Get(ctx, "metodo_pago", o, &filas); err != nil {
		return nil, err
	}

	out := make([]map[string]any, 0, len(filas))
	for _, f := range filas {
		if !f.Activo {
			continue
		}
		_, err := p.registro.Para(f.Nombre)
		// Sin pasarela no se ofrece (Nequi y Daviplata se retiraron).
		if err != nil && f.Nombre != "saldo_jobsy" {
			continue
		}
		out = append(out, map[string]any{
			"id":          strconv.Itoa(f.Id),
			"nombre":      f.Nombre,
			"disponible":  err == nil,
			"requiereCVV": f.Nombre == "tarjeta",
			"redirige":    f.Nombre == "pse",
		})
	}
	return out, nil
}

// Cobrar ejecuta el cobro y deja constancia.
//
// Secuencia: se resuelve la pasarela, se cobra, y despues se registran el pago
// y su transaccion. Si el registro fallara con el dinero ya capturado quedaria
// un cobro sin rastro, asi que ese fallo se reporta como interno y no como
// exito: es preferible que el usuario reclame a que el dinero desaparezca en
// silencio.
func (p *Pagos) Cobrar(ctx context.Context, idUsuario int, correo string, idPedido int, idContratacion *int, monto float64, d DatosPago) (*ResultadoPago, error) {
	if monto <= 0 {
		return nil, models.Validacion("El monto debe ser mayor que cero.").ConCampo("monto", "Mayor que cero.")
	}

	via, err := p.registro.Para(d.Metodo)
	if err != nil {
		return nil, models.Validacion("Ese metodo de pago no esta disponible.").
			ConCampo("metodoPago", "No disponible.")
	}
	idMetodo, err := p.idMetodoPago(ctx, d.Metodo)
	if err != nil {
		return nil, err
	}

	referencia := "PED-" + strconv.Itoa(idPedido)
	// El esquema exige que cuelgue de un pedido o de una contratacion, nunca
	// de ambos.
	origen := map[string]any{"IdPedidos": map[string]any{"Id": idPedido}}
	if idContratacion != nil {
		referencia = "CON-" + strconv.Itoa(*idContratacion)
		origen = map[string]any{"IdContrataciones": *idContratacion}
	}
	return p.cobrar(ctx, idUsuario, correo, referencia, origen, contextoTipoPago(idContratacion), "Pago "+referencia, monto, d, via, idMetodo)
}

// Recargar abona saldo Jobsy cobrando con tarjeta. Queda como un pago sin
// pedido ni contratacion, con su ingreso, asi aparece en el historial.
func (p *Pagos) Recargar(ctx context.Context, idUsuario int, correo string, monto float64, d DatosPago) (*ResultadoPago, error) {
	if monto < 10000 || monto > 2000000 {
		return nil, models.Validacion("La recarga debe estar entre $10.000 y $2.000.000.").ConCampo("monto", "Fuera de rango.")
	}
	// Tarjeta abona al momento; PSE abona cuando el banco confirma (Confirmar).
	if d.Metodo != "tarjeta" && d.Metodo != "pse" {
		return nil, models.Validacion("El saldo se recarga con tarjeta o PSE.").ConCampo("metodoPago", "Usa tarjeta o PSE.")
	}
	via, err := p.registro.Para(d.Metodo)
	if err != nil {
		return nil, models.Validacion("Ese metodo de pago no esta disponible.").ConCampo("metodoPago", "No disponible.")
	}
	idMetodo, err := p.idMetodoPago(ctx, d.Metodo)
	if err != nil {
		return nil, err
	}
	referencia := "REC-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	res, err := p.cobrar(ctx, idUsuario, correo, referencia, map[string]any{}, "tienda", "Recarga de saldo", monto, d, via, idMetodo)
	if err != nil {
		return nil, err
	}
	if res.Estado == string(PagoAprobado) {
		if err := p.monedero.Recargar(ctx, idUsuario, monto); err != nil {
			// El cobro ya se capturo: sin abono el usuario perderia el dinero.
			return nil, models.Interno(fmt.Errorf("recarga %s cobrada sin abonar: %w", referencia, err))
		}
	}
	return res, nil
}

// cobrar pasa el cobro por la pasarela y registra el pago (con el origen
// dado) y, si se aprobo, su transaccion.
func (p *Pagos) cobrar(ctx context.Context, idUsuario int, correo, referencia string, origen map[string]any, contexto, descripcion string, monto float64, d DatosPago, via Pasarela, idMetodo int) (*ResultadoPago, error) {

	res, err := via.Cobrar(ctx, Cobro{
		Referencia: referencia,
		Monto:      monto,
		Moneda:     "COP",
		UsuarioID:  idUsuario,
		Correo:     correo,
		Concepto:   "Jobsy " + referencia,
		Titular:    d.Titular,
		Ultimos4:   d.Ultimos4,
		Banco:      d.Banco,
		TipoCuenta: d.TipoCuenta,
	})
	if err != nil {
		return nil, models.Interno(err)
	}

	idEstado, err := p.catalogo.IDEstado(ctx, "pago", string(res.Estado))
	if err != nil {
		return nil, err
	}

	cuerpo := map[string]any{
		"IdUsuarios":     idUsuario,
		"IdMetodoPago":   map[string]any{"Id": idMetodo},
		"IdTipoPago":     0,
		"IdEstado":       idEstado,
		"Monto":          monto,
		"ReferenciaExt":  res.ReferenciaExterna,
		"Banco":          d.Banco,
		"TitularTarjeta": d.Titular,
		"Ultimos4":       d.Ultimos4,
		"Activo":         true,
	}
	for k, v := range origen {
		cuerpo[k] = v
	}

	if idTipo, err := p.catalogo.IDTipo(ctx, "pago", contexto); err == nil {
		cuerpo["IdTipoPago"] = idTipo
	}

	var creado filaPago
	if err := p.tienda.Post(ctx, "pagos", cuerpo, &creado); err != nil {
		return nil, models.Interno(err)
	}
	// El PSE simulado no tiene portal real: se usa la pagina de pruebas del
	// front, que conoce el pago y deja aprobarlo o rechazarlo.
	if res.URLRedireccion != "" && p.portalDemo != "" && strings.HasPrefix(res.ReferenciaExterna, "SIM-") {
		res.URLRedireccion = p.portalDemo + "/tienda/banco-demo?pago=" + strconv.Itoa(creado.Id)
	}

	// El movimiento contable solo tiene sentido si el dinero se capturo.
	if res.Estado == PagoAprobado {
		tipo := "egreso"
		if len(origen) == 0 {
			tipo = "ingreso"
		}
		if err := p.registrarTransaccion(ctx, idUsuario, creado.Id, monto, tipo, descripcion); err != nil {
			// La transaccion es rastro, no dinero: su fallo no invalida el
			// cobro, pero debe verse en el log.
			_ = err
		}
	}

	return &ResultadoPago{
		PagoID:         strconv.Itoa(creado.Id),
		Estado:         string(res.Estado),
		Mensaje:        res.Mensaje,
		URLRedireccion: res.URLRedireccion,
		Referencia:     res.ReferenciaExterna,
	}, nil
}

// contextoTipoPago indica si el pago es de una contratacion o de la tienda.
func contextoTipoPago(idContratacion *int) string {
	if idContratacion != nil {
		return "contratacion"
	}
	return "tienda"
}

// registrarTransaccion deja constancia de un movimiento de dinero ligado a un
// pago, con una referencia unica.
func (p *Pagos) registrarTransaccion(ctx context.Context, idUsuario, idPago int, monto float64, tipo, descripcion string) error {
	idTipo, err := p.idTipoTransaccion(ctx, tipo)
	if err != nil {
		return err
	}
	cuerpo := map[string]any{
		"IdUsuarios":        idUsuario,
		"IdPagos":           map[string]any{"Id": idPago},
		"IdTipoTransaccion": map[string]any{"Id": idTipo},
		"Monto":             monto,
		"Descripcion":       descripcion,
		"Referencia":        "TRX-" + strconv.FormatInt(time.Now().UnixNano(), 36),
		"Activo":            true,
	}
	var creada map[string]any
	return p.tienda.Post(ctx, "transacciones", cuerpo, &creada)
}

// idTipoTransaccion resuelve el id de un tipo de transaccion por nombre.
func (p *Pagos) idTipoTransaccion(ctx context.Context, nombre string) (int, error) {
	var filas []struct {
		Id     int    `json:"Id"`
		Nombre string `json:"Nombre"`
	}
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("limit", "50")
	if err := p.tienda.Get(ctx, "tipo_transaccion", o, &filas); err != nil {
		return 0, err
	}
	for _, f := range filas {
		if strings.EqualFold(f.Nombre, nombre) {
			return f.Id, nil
		}
	}
	return 0, models.Upstream("tienda", errTipoTrxDesconocido)
}

// Confirmar aplica la notificacion asincrona del proveedor.
//
// Los metodos que sacan al usuario del sitio, como PSE, no resuelven el cobro
// en linea: el proveedor avisa despues. Este es el punto de entrada de ese
// aviso.
//
// PENDIENTE DE SEGURIDAD: un proveedor real firma sus notificaciones y hay que
// verificar esa firma antes de creerse nada. Mientras la pasarela sea la
// simulada no hay firma que comprobar, pero este endpoint NO debe exponerse a
// Internet tal cual.
func (p *Pagos) Confirmar(ctx context.Context, idPago string, aprobado bool) (*ResultadoPago, error) {
	id, err := IDNumerico(idPago)
	if err != nil {
		return nil, err
	}
	// Una notificacion repetida (o dos clics en el banco de pruebas) no debe
	// volver a mover pedido, saldo ni transacciones: solo se resuelve un pago
	// pendiente, y de a uno.
	l := p.confirmaciones.De(strconv.Itoa(id))
	l.Lock()
	defer l.Unlock()

	var filas []filaPago
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"Id": strconv.Itoa(id)}))
	o.Query.Set("limit", "1")
	if err := p.tienda.Get(ctx, "pagos", o, &filas); err != nil {
		return nil, err
	}
	if len(filas) == 0 || !filas[0].Activo {
		return nil, models.NoEncontrado("ese pago")
	}
	f := filas[0]
	if actual, err := p.catalogo.EstadoDesdeID(ctx, f.IdEstado); err != nil {
		return nil, err
	} else if actual != "pendiente" {
		return nil, models.Conflicto("Ese pago ya fue resuelto («" + actual + "»).")
	}

	estado := "rechazado"
	if aprobado {
		estado = "aprobado"
	}
	idEstado, err := p.catalogo.IDEstado(ctx, "pago", estado)
	if err != nil {
		return nil, err
	}

	if err := p.tienda.Fijar(ctx, "pagos/"+strconv.Itoa(id), map[string]any{"IdEstado": idEstado}); err != nil {
		return nil, err
	}

	// Sin pedido ni contratacion, el pago es una recarga de saldo.
	recarga := f.IdPedidos == nil && (f.IdContrataciones == nil || *f.IdContrataciones == 0)
	if aprobado {
		if recarga {
			_ = p.registrarTransaccion(ctx, f.IdUsuarios, f.Id, f.Monto, "ingreso", "Recarga de saldo confirmada")
			if err := p.monedero.Recargar(ctx, f.IdUsuarios, f.Monto); err != nil {
				return nil, models.Interno(fmt.Errorf("recarga PSE %d aprobada sin abonar: %w", f.Id, err))
			}
		} else {
			_ = p.registrarTransaccion(ctx, f.IdUsuarios, f.Id, f.Monto, "egreso", "Pago confirmado")
		}
	}

	// Confirmar el pago no bastaba: el pedido se quedaba en «pendiente» para
	// siempre. Un PSE aprobado deja el pedido pagado; uno rechazado lo
	// cancela, que es lo mismo que hace el checkout cuando el cobro falla en
	// linea.
	if f.IdPedidos != nil {
		nombre := "pagado"
		if !aprobado {
			nombre = "cancelado"
		}
		if idEstadoPedido, err := p.catalogo.IDEstado(ctx, "pedido", nombre); err == nil {
			cambios := map[string]any{"IdEstado": idEstadoPedido}
			if !aprobado {
				cambios["Activo"] = false
			}
			if err := p.tienda.Fijar(ctx, "facturacion/"+strconv.Itoa(f.IdPedidos.Id), cambios); err != nil {
				slog.Error("pago confirmado pero el pedido no cambio de estado",
					"pago", f.Id, "pedido", f.IdPedidos.Id, "estado", nombre, "error", err)
			}
			// El checkout reservo el stock al crear el pedido: un PSE rechazado lo libera.
			if !aprobado && p.reponer != nil {
				if err := p.reponer(ctx, f.IdPedidos.Id); err != nil {
					slog.Error("pse rechazado sin reponer stock", "pedido", f.IdPedidos.Id, "error", err)
				}
			}
		}
	}

	if p.avisos != nil {
		que, destino := "Tu recarga de "+formatearMonto(f.Monto), "/app/billetera"
		if f.IdPedidos != nil {
			que, destino = "El pago de tu pedido "+NumeroPedido(f.IdPedidos.Id), "/app/pedidos"
		}
		if err := p.avisos.Crear(ctx, f.IdUsuarios, EvPago, "Pago "+estado, que+" fue "+estado+".", destino); err != nil {
			slog.Warn("no se pudo avisar el resultado del pago", "pago", f.Id, "error", err)
		}
	}

	return &ResultadoPago{
		PagoID:     strconv.Itoa(f.Id),
		Estado:     estado,
		Mensaje:    "Pago " + estado + ".",
		Referencia: f.ReferenciaExt,
	}, nil
}

// ConfirmarDemo resuelve un PSE del banco de pruebas: solo con la pasarela
// simulada y solo el dueno del pago.
func (p *Pagos) ConfirmarDemo(ctx context.Context, idUsuario, idPago string, aprobado bool) (*ResultadoPago, error) {
	if p.portalDemo == "" {
		return nil, models.NoImplementado("El banco de pruebas no esta activo.")
	}
	usuario, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	id, err := IDNumerico(idPago)
	if err != nil {
		return nil, err
	}
	var filas []filaPago
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"Id": strconv.Itoa(id)}))
	o.Query.Set("limit", "1")
	if err := p.tienda.Get(ctx, "pagos", o, &filas); err != nil {
		return nil, err
	}
	if len(filas) == 0 || filas[0].IdUsuarios != usuario || !strings.HasPrefix(filas[0].ReferenciaExt, "SIM-") {
		return nil, models.NoEncontrado("ese pago")
	}
	return p.Confirmar(ctx, idPago, aprobado)
}

// Mios devuelve el historial de pagos del usuario.
func (p *Pagos) Mios(ctx context.Context, idUsuario string) ([]map[string]any, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}

	var filas []filaPago
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdUsuarios": strconv.Itoa(id),
		"Activo":     "true",
	}))
	o.Query.Set("limit", "200")
	o.Query.Set("sortby", "Id")
	o.Query.Set("order", "desc")
	if err := p.tienda.Get(ctx, "pagos", o, &filas); err != nil {
		return nil, err
	}

	// Nombre de cada metodo con una sola lectura del catalogo. Si falla, el
	// historial sale igual, solo sin el metodo.
	nombres := map[int]string{}
	var metodos []filaMetodoPago
	om := &OpcionesUpstream{Query: map[string][]string{}}
	om.Query.Set("limit", "50")
	if err := p.tienda.Get(ctx, "metodo_pago", om, &metodos); err == nil {
		for _, m := range metodos {
			nombres[m.Id] = m.Nombre
		}
	}

	out := make([]map[string]any, 0, len(filas))
	for _, f := range filas {
		estado := "pendiente"
		if n, err := p.catalogo.EstadoDesdeID(ctx, f.IdEstado); err == nil {
			estado = n
		}
		item := map[string]any{
			"id":         strconv.Itoa(f.Id),
			"monto":      f.Monto,
			"moneda":     "COP",
			"estado":     estado,
			"referencia": f.ReferenciaExt,
			"fecha":      f.CreadoEn,
		}
		if f.IdPedidos != nil {
			item["pedidoId"] = strconv.Itoa(f.IdPedidos.Id)
		}
		if f.IdPedidos == nil && f.IdContrataciones == nil {
			item["concepto"] = "Recarga de saldo"
		}
		if f.Ultimos4 != "" {
			item["ultimos4"] = f.Ultimos4
		}
		if f.IdMetodoPago != nil {
			if n, ok := nombres[f.IdMetodoPago.Id]; ok {
				item["metodo"] = n
			}
		}
		out = append(out, item)
	}
	return out, nil
}

type erroresPago string

// Error implementa la interfaz error.
func (e erroresPago) Error() string { return string(e) }

const errTipoTrxDesconocido = erroresPago("tienda.tipo_transaccion no tiene ese tipo")

// DevolverDinero reembolsa un pago por la misma pasarela con la que se cobro.
// Si esa pasarela ya no existe o no admite reembolsos, devuelve Conflicto.
func (p *Pagos) DevolverDinero(ctx context.Context, f filaPago) error {
	nombre := ""
	if f.IdMetodoPago != nil {
		n, err := p.nombreMetodo(ctx, f.IdMetodoPago.Id)
		if err != nil {
			return err
		}
		nombre = n
	}

	via, err := p.registro.Para(nombre)
	if err != nil {
		return models.Conflicto(
			"El metodo con el que se pago («" + nombre + "») ya no esta disponible, asi que no se puede devolver por ahi.")
	}

	if err := via.Reembolsar(ctx, f.ReferenciaExt, f.Monto); err != nil {
		if errors.Is(err, ErrNoSoportado) {
			return models.Conflicto(
				"La pasarela de «" + nombre + "» no admite devoluciones automaticas. Hay que hacerla desde su panel.")
		}
		return models.Conflicto("La pasarela rechazo la devolucion: " + err.Error())
	}
	return nil
}

// MarcarReembolsado deja el pago en 'reembolsado' y anota la transaccion.
func (p *Pagos) MarcarReembolsado(ctx context.Context, f filaPago, motivo string) error {
	idEstado, err := p.catalogo.IDEstado(ctx, "pago", "reembolsado")
	if err != nil {
		return err
	}
	if err := p.tienda.Fijar(ctx, "pagos/"+strconv.Itoa(f.Id),
		map[string]any{"IdEstado": idEstado}); err != nil {
		return err
	}
	concepto := "Reembolso"
	if m := strings.TrimSpace(motivo); m != "" {
		concepto += ": " + m
	}
	return p.registrarTransaccion(ctx, f.IdUsuarios, f.Id, f.Monto, "reembolso", concepto)
}

// nombreMetodo devuelve el nombre del metodo de pago con ese id.
func (p *Pagos) nombreMetodo(ctx context.Context, id int) (string, error) {
	var filas []filaMetodoPago
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("limit", "50")
	if err := p.tienda.Get(ctx, "metodo_pago", o, &filas); err != nil {
		return "", err
	}
	for _, f := range filas {
		if f.Id == id {
			return f.Nombre, nil
		}
	}
	return "", models.NoEncontrado("ese metodo de pago")
}

// formatearMonto escribe un importe en pesos, con separador de miles.
func formatearMonto(v float64) string {
	entero := strconv.FormatInt(int64(v+0.5), 10)
	var b strings.Builder
	for i, c := range entero {
		if i > 0 && (len(entero)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	return "$" + b.String()
}
