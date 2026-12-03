package services

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"api_MID/models"
)

// Cancelacion y devolucion por el comprador (MID#55), segun las Condiciones
// de compra publicadas.
//
// Reglas (decision registrada en MID#55):
//   - Cancelar: en pendiente, pagado o procesando (antes de enviarse). Si ya
//     se cobro, se reembolsa al mismo medio (saldo al instante; tarjeta/PSE en
//     demo) y se repone el stock. Enviado o despues: 409.
//   - Devolucion (retracto): pedido completo, desde entregado y dentro de 5
//     dias habiles; queda devolucion_solicitada y la resuelve un admin con
//     motivo: aprobada se reembolsa y repone stock, rechazada vuelve a
//     entregado. Los productos no retractables (art. 47 Ley 1480) los rechaza
//     el admin con su motivo: no hay marca por categoria en la base.
//   - Cada paso avisa al comprador; quien y cuando, en la bitacora del MID.

// DiasHabilesRetracto es el plazo de retracto tras la entrega.
const DiasHabilesRetracto = 5

// diasHabilesEntre cuenta los dias de lunes a viernes despues de desde y
// hasta hasta (sin festivos: shortcut, agregar el calendario si hace falta).
func diasHabilesEntre(desde, hasta time.Time) int {
	n := 0
	d := time.Date(desde.Year(), desde.Month(), desde.Day(), 0, 0, 0, 0, desde.Location())
	fin := time.Date(hasta.Year(), hasta.Month(), hasta.Day(), 0, 0, 0, 0, desde.Location())
	for d.Before(fin) {
		d = d.AddDate(0, 0, 1)
		if wd := d.Weekday(); wd != time.Saturday && wd != time.Sunday {
			n++
		}
	}
	return n
}

// pedidoDe lee un pedido y exige que sea del usuario.
func (s *Tienda) pedidoDe(ctx context.Context, idUsuario, idPedido string) (int, *filaPedido, string, error) {
	uid, err := IDNumerico(idUsuario)
	if err != nil {
		return 0, nil, "", err
	}
	id, err := IDNumerico(idPedido)
	if err != nil {
		return 0, nil, "", err
	}
	p, err := s.pedidoPorID(ctx, id)
	if err != nil {
		return 0, nil, "", err
	}
	if p.IdUsuarios != uid {
		return 0, nil, "", models.NoEncontrado("ese pedido")
	}
	estado, err := s.catalogo.EstadoDesdeID(ctx, p.IdEstado)
	return id, p, estado, err
}

func (s *Tienda) avisarComprador(ctx context.Context, idUsuario, id int, titulo, cuerpo string) {
	if s.avisos == nil {
		return
	}
	if err := s.avisos.Crear(ctx, idUsuario, "sistema", titulo, cuerpo, "/app/pedidos"); err != nil {
		slog.Warn("no se pudo avisar al comprador", "pedido", id, "error", err)
	}
}

// CancelarPorComprador anula un pedido que aun no salio.
func (s *Tienda) CancelarPorComprador(ctx context.Context, idUsuario, idPedido, motivo string) (*ResultadoReembolso, error) {
	id, err := IDNumerico(idPedido)
	if err != nil {
		return nil, err
	}
	l := s.reembolsos.De(strconv.Itoa(id))
	l.Lock()
	defer l.Unlock()
	id, p, estado, err := s.pedidoDe(ctx, idUsuario, idPedido)
	if err != nil {
		return nil, err
	}
	if !puedePasar("pedido", estado, "cancelado") {
		return nil, models.Conflicto("Ya no puedes cancelar este pedido (esta «" + estado + "»). Si ya lo recibiste, puedes pedir la devolucion.")
	}
	if estado == "pendiente" {
		// No hay dinero cobrado (PSE sin confirmar): se rechaza el pago
		// pendiente, que cancela el pedido y libera el stock reservado.
		pago, err := s.pagoDePedido(ctx, id)
		if err != nil {
			return nil, err
		}
		if pago != nil {
			if _, err := s.pagos.Confirmar(ctx, strconv.Itoa(pago.Id), false); err != nil {
				return nil, err
			}
		} else {
			if err := s.anularPedido(ctx, id, p.IdUsuarios, 0); err != nil {
				return nil, err
			}
			_ = s.reponerStockDe(ctx, id)
		}
		s.avisarComprador(ctx, p.IdUsuarios, id, "Pedido cancelado", "Cancelaste el pedido "+NumeroPedido(id)+". No se hizo ningun cobro.")
		return &ResultadoReembolso{PedidoID: strconv.Itoa(id), Estado: "cancelado", Mensaje: "Pedido cancelado. No se hizo ningun cobro.", StockRepuesto: true}, nil
	}
	res, err := s.reembolsarComo(ctx, id, "Cancelado por el comprador: "+strings.TrimSpace(motivo), "cancelado")
	if err != nil {
		return nil, err
	}
	s.avisarComprador(ctx, p.IdUsuarios, id, "Pedido cancelado", "Cancelaste el pedido "+NumeroPedido(id)+". "+res.Mensaje)
	return res, nil
}

// SolicitarDevolucion ejerce el retracto sobre un pedido entregado.
func (s *Tienda) SolicitarDevolucion(ctx context.Context, idUsuario, idPedido, motivo string, ahora time.Time) (*models.Pedido, error) {
	motivo = strings.TrimSpace(motivo)
	if err := ValidarTexto("motivo", "El motivo", motivo, 5, 300); err != nil {
		return nil, err
	}
	id, err := IDNumerico(idPedido)
	if err != nil {
		return nil, err
	}
	l := s.reembolsos.De(strconv.Itoa(id))
	l.Lock()
	defer l.Unlock()
	id, p, estado, err := s.pedidoDe(ctx, idUsuario, idPedido)
	if err != nil {
		return nil, err
	}
	if !puedePasar("pedido", estado, "devolucion_solicitada") {
		return nil, models.Conflicto("Solo puedes pedir la devolucion de un pedido entregado (este esta «" + estado + "»).")
	}
	// shortcut: la entrega se fecha con actualizado_en, que no cambia despues
	// de marcarlo entregado; agregar fecha_entrega si el pedido se edita luego.
	if entregado, ok := fechaLocal(p.ActualizadoEn); ok && diasHabilesEntre(entregado, ahora.In(zonaColombia)) > DiasHabilesRetracto {
		return nil, models.Conflicto("El plazo de retracto (5 dias habiles desde la entrega) ya vencio.")
	}
	idEstado, err := s.catalogo.IDEstado(ctx, "pedido", "devolucion_solicitada")
	if err != nil {
		return nil, err
	}
	if err := s.tienda.Fijar(ctx, "facturacion/"+strconv.Itoa(id), map[string]any{"IdEstado": idEstado}); err != nil {
		return nil, err
	}
	slog.Info("devolucion solicitada", "pedido", id, "motivo", motivo)
	s.avisarComprador(ctx, p.IdUsuarios, id, "Devolucion solicitada",
		"Recibimos tu solicitud de devolucion del pedido "+NumeroPedido(id)+". Te avisaremos cuando la revisemos.")
	p.IdEstado = idEstado
	out, err := s.PedidosADominio(ctx, []filaPedido{*p})
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return &out[0], nil
}

// ResolverDevolucion: el admin aprueba (reembolsa y repone stock) o rechaza
// (vuelve a entregado) una devolucion solicitada, con motivo.
func (s *Tienda) ResolverDevolucion(ctx context.Context, idPedido string, aprobar bool, motivo string) (*ResultadoReembolso, error) {
	motivo = strings.TrimSpace(motivo)
	if err := ValidarTexto("motivo", "El motivo", motivo, 3, 300); err != nil {
		return nil, err
	}
	id, err := IDNumerico(idPedido)
	if err != nil {
		return nil, err
	}
	l := s.reembolsos.De(strconv.Itoa(id))
	l.Lock()
	defer l.Unlock()
	p, err := s.pedidoPorID(ctx, id)
	if err != nil {
		return nil, err
	}
	estado, err := s.catalogo.EstadoDesdeID(ctx, p.IdEstado)
	if err != nil {
		return nil, err
	}
	if estado != "devolucion_solicitada" {
		return nil, models.Conflicto("Ese pedido no tiene una devolucion pendiente (esta «" + estado + "»).")
	}
	if aprobar {
		res, err := s.reembolsarComo(ctx, id, "Devolucion aprobada: "+motivo, "reembolsado")
		if err != nil {
			return nil, err
		}
		s.avisarComprador(ctx, p.IdUsuarios, id, "Devolucion aprobada", "Aprobamos la devolucion del pedido "+NumeroPedido(id)+". "+res.Mensaje)
		return res, nil
	}
	idEstado, err := s.catalogo.IDEstado(ctx, "pedido", "entregado")
	if err != nil {
		return nil, err
	}
	if err := s.tienda.Fijar(ctx, "facturacion/"+strconv.Itoa(id), map[string]any{"IdEstado": idEstado}); err != nil {
		return nil, err
	}
	s.avisarComprador(ctx, p.IdUsuarios, id, "Devolucion rechazada", "No aprobamos la devolucion del pedido "+NumeroPedido(id)+": "+motivo)
	return &ResultadoReembolso{PedidoID: strconv.Itoa(id), Estado: "entregado", Mensaje: "Devolucion rechazada: " + motivo}, nil
}
