package services

import "testing"

func TestMatrizDeTransiciones(t *testing.T) {
	casos := []struct {
		entidad, desde, hacia string
		ok                    bool
	}{
		{"contratacion", "activa", "completada", true},
		{"contratacion", "activa", "cancelada", true},
		{"contratacion", "completada", "completada", false},
		{"contratacion", "completada", "cancelada", false},
		{"contratacion", "cancelada", "completada", false},
		{"postulacion", "pendiente", "revisando", true},
		{"postulacion", "revisando", "rechazado", true},
		{"postulacion", "revisando", "aceptado", true},
		{"postulacion", "pendiente", "cancelado", true},
		{"postulacion", "rechazado", "revisando", false},
		{"postulacion", "aceptado", "rechazado", false},
		{"postulacion", "aceptado", "cancelado", false},
		{"postulacion", "cancelado", "aceptado", false},
		{"postulacion", "revisando", "revisando", false},
	}
	for _, c := range casos {
		if got := puedePasar(c.entidad, c.desde, c.hacia); got != c.ok {
			t.Errorf("%s %s -> %s = %v, esperaba %v", c.entidad, c.desde, c.hacia, got, c.ok)
		}
	}
}

func TestTransicionesDePedido(t *testing.T) {
	for _, c := range []struct {
		desde, hacia string
		ok           bool
	}{
		{"pagado", "procesando", true}, {"pagado", "enviado", true}, {"procesando", "enviado", true},
		{"enviado", "entregado", true}, {"entregado", "pagado", false}, {"entregado", "enviado", false},
		{"pagado", "entregado", false}, {"reembolsado", "enviado", false}, {"cancelado", "pagado", false},
		{"pendiente", "enviado", false}, {"entregado", "reembolsado", true},
	} {
		if puedePasar("pedido", c.desde, c.hacia) != c.ok {
			t.Errorf("pedido %s -> %s deberia ser %v", c.desde, c.hacia, c.ok)
		}
	}
}
