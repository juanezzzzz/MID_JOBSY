package services

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"

	"api_MID/models"
)

// Baja reune las consecuencias de cerrar una cuenta (MID#62). Antes la baja
// solo desactivaba la credencial y el usuario: sus ofertas seguian
// publicadas, sus postulaciones vivas, la renovacion activa y el saldo
// recargado sin devolver, aunque los textos legales lo prometian.
//
// Reglas (decision registrada en MID#62):
//   - Se bloquea (409) con contrataciones activas o pedidos sin cerrar: hay
//     otra persona o un envio esperando.
//   - Al confirmar: se cierran sus ofertas (rechazando, con aviso, las
//     postulaciones que tenian pendientes), se retiran sus postulaciones
//     pendientes, se cancela la renovacion de su plan, se vacia el carrito y,
//     si tiene saldo, se abre un caso de soporte para devolverlo.
//   - Se conservan pedidos, pagos, contrataciones, resenas y auditoria
//     (obligacion legal y contable); ver docs/baja-de-cuenta.md.
type Baja struct {
	Cuentas        *Cuentas
	Contrataciones *Contrataciones
	Empleador      *Empleador
	Postulaciones  *Postulaciones
	Suscripciones  *Suscripciones
	Carrito        *Carrito
	Monedero       *Monedero
	Soporte        *Soporte
	Tienda         *Tienda
}

// ResumenBaja es lo que el usuario ve antes de confirmar.
type ResumenBaja struct {
	ContratacionesActivas  int      `json:"contratacionesActivas"`
	PedidosEnCurso         int      `json:"pedidosEnCurso"`
	OfertasAbiertas        int      `json:"ofertasAbiertas"`
	PostulacionesAbiertas  int      `json:"postulacionesAbiertas"`
	Saldo                  float64  `json:"saldo"`
	SuscripcionActiva      bool     `json:"suscripcionActiva"`
	Bloqueos               []string `json:"bloqueos"`
	PuedeDarseDeBaja       bool     `json:"puedeDarseDeBaja"`
	ofertas, postulaciones []string
	suscripcion            string
}

var pedidoEnCurso = map[string]bool{"pendiente": true, "pagado": true, "procesando": true, "enviado": true}

// Resumen cuenta lo que la baja afecta y dice si hay algo que la impide.
func (b *Baja) Resumen(ctx context.Context, idUsuario string) (*ResumenBaja, error) {
	r := &ResumenBaja{Bloqueos: []string{}}
	var (
		contrs []models.Contratacion
		peds   []models.Pedido
		ofs    []models.OfertaPropia
		posts  []models.Postulacion
		saldo  *Saldo
		susc   *models.Suscripcion
	)
	// Leer, no escribir: si una lectura falla no se puede asegurar nada.
	err := EnParalelo(
		func() (err error) { contrs, err = b.Contrataciones.Mias(ctx, idUsuario); return },
		func() (err error) { peds, err = b.Tienda.MisPedidos(ctx, idUsuario); return },
		func() (err error) { ofs, err = b.Empleador.MisOfertas(ctx, idUsuario); return },
		func() (err error) { posts, err = b.Postulaciones.Mias(ctx, idUsuario); return },
		func() (err error) { saldo, err = b.Monedero.De(ctx, idUsuario); return },
		func() error { susc, _ = b.Suscripciones.Mia(ctx, idUsuario); return nil }, // sin plan no es error
	)
	if err != nil {
		return nil, err
	}
	for _, c := range contrs {
		if c.Estado == "activa" {
			r.ContratacionesActivas++
		}
	}
	for _, p := range peds {
		if pedidoEnCurso[p.Estado] {
			r.PedidosEnCurso++
		}
	}
	for _, o := range ofs {
		if o.Estado != "cerrada" {
			r.OfertasAbiertas++
			r.ofertas = append(r.ofertas, o.ID)
		}
	}
	for _, p := range posts {
		if p.Estado == models.PostPendiente || p.Estado == models.PostEnRevision {
			r.PostulacionesAbiertas++
			r.postulaciones = append(r.postulaciones, p.ID)
		}
	}
	if saldo != nil {
		r.Saldo = saldo.Disponible
	}
	if susc != nil && susc.Activa {
		r.SuscripcionActiva, r.suscripcion = true, susc.ID
	}
	if r.ContratacionesActivas > 0 {
		r.Bloqueos = append(r.Bloqueos, fmt.Sprintf("Tienes %d contratacion(es) activa(s): finalizalas o cancelalas primero.", r.ContratacionesActivas))
	}
	if r.PedidosEnCurso > 0 {
		r.Bloqueos = append(r.Bloqueos, fmt.Sprintf("Tienes %d pedido(s) sin entregar: espera a recibirlos o pide su reembolso.", r.PedidosEnCurso))
	}
	r.PuedeDarseDeBaja = len(r.Bloqueos) == 0
	return r, nil
}

// Ejecutar comprueba los bloqueos, da de baja la cuenta (exige la contrasena)
// y aplica las consecuencias. La cuenta ya cerrada no se reabre si un efecto
// falla: queda en el log para completarlo a mano (no hay transacciones).
func (b *Baja) Ejecutar(ctx context.Context, idUsuario, password string) error {
	r, err := b.Resumen(ctx, idUsuario)
	if err != nil {
		return err
	}
	if !r.PuedeDarseDeBaja {
		return models.Conflicto("No puedes dar de baja tu cuenta todavia. " + r.Bloqueos[0])
	}
	if err := b.Cuentas.DarDeBaja(ctx, idUsuario, password); err != nil {
		return err
	}
	falla := func(que string, err error) {
		if err != nil {
			slog.Error("baja de cuenta: efecto sin aplicar", "usuario", idUsuario, "efecto", que, "error", err)
		}
	}
	for _, id := range r.ofertas {
		// Primero se cierran las postulaciones de otros (se les avisa) y luego la oferta.
		if recibidas, err := b.Empleador.Recibidas(ctx, idUsuario, id); err == nil {
			for _, p := range recibidas {
				if p.Estado == models.PostPendiente || p.Estado == models.PostEnRevision {
					_, err := b.Empleador.CambiarEstadoPostulacion(ctx, idUsuario, p.ID, string(models.PostRechazada))
					falla("cerrar postulacion recibida "+p.ID, err)
				}
			}
		} else {
			falla("leer postulaciones de la oferta "+id, err)
		}
		_, err := b.Empleador.CambiarEstadoOferta(ctx, idUsuario, id, "cerrada")
		falla("cerrar oferta "+id, err)
	}
	for _, id := range r.postulaciones {
		falla("retirar postulacion "+id, b.Postulaciones.Retirar(ctx, idUsuario, id))
	}
	if r.suscripcion != "" {
		id, _ := strconv.Atoi(r.suscripcion)
		falla("cancelar suscripcion", b.Suscripciones.terminar(ctx, id, "cancelada"))
	}
	_, err = b.Carrito.Vaciar(ctx, idUsuario)
	falla("vaciar carrito", err)
	if r.Saldo > 0 {
		_, err := b.Soporte.Crear(ctx, idUsuario, "pago", "Devolucion de saldo por baja de cuenta",
			fmt.Sprintf("La cuenta se dio de baja con %s de saldo Jobsy. Hay que devolverlo al titular (Condiciones de uso).", formatearMonto(r.Saldo)))
		falla("registrar devolucion de saldo", err)
	}
	return nil
}
