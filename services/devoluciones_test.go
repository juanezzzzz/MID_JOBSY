package services

import (
	"testing"
	"time"
)

func TestPlazoYTransicionesDeDevolucion(t *testing.T) {
	// Entregado el viernes 27/11/2026: lunes a viernes siguientes = 5 habiles.
	entrega := time.Date(2026, 11, 27, 10, 0, 0, 0, zonaColombia)
	if n := diasHabilesEntre(entrega, time.Date(2026, 12, 4, 18, 0, 0, 0, zonaColombia)); n != 5 {
		t.Fatalf("del viernes al viernes siguiente: %d habiles, esperaba 5", n)
	}
	if n := diasHabilesEntre(entrega, time.Date(2026, 12, 7, 9, 0, 0, 0, zonaColombia)); n != 6 {
		t.Fatalf("al lunes siguiente ya van 6: %d", n)
	}
	for _, c := range []struct {
		desde, hacia string
		ok           bool
	}{
		{"pagado", "cancelado", true}, {"procesando", "cancelado", true}, {"enviado", "cancelado", false},
		{"entregado", "devolucion_solicitada", true}, {"enviado", "devolucion_solicitada", false},
		{"devolucion_solicitada", "reembolsado", true}, {"devolucion_solicitada", "entregado", true},
		{"cancelado", "reembolsado", false}, {"reembolsado", "devolucion_solicitada", false},
	} {
		if puedePasar("pedido", c.desde, c.hacia) != c.ok {
			t.Errorf("pedido %s -> %s deberia ser %v", c.desde, c.hacia, c.ok)
		}
	}
}
