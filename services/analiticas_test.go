package services

import (
	"testing"
	"time"
)

func TestTramosYZonaHoraria(t *testing.T) {
	// 2 de diciembre, 21:30 en Colombia = 3 de diciembre 02:30 UTC.
	ahora := time.Date(2026, 12, 3, 2, 30, 0, 0, time.UTC)
	ts, anterior, err := tramosDe("7d", ahora)
	if err != nil || len(ts) != 7 || ts[6].Etiqueta != "02/12" {
		t.Fatalf("7d: %v %v", ts, err)
	}
	// Pedido a las 20:00 de Colombia del 2/12 (01:00 UTC del 3/12): cuenta el 2/12.
	serie, actual, previo := contar([]string{"2026-12-03T01:00:00Z", "2026-11-25T12:00:00Z", "2026-11-01T00:00:00Z"}, ts, anterior)
	if serie[6] != 1 || actual != 1 || previo != 1 {
		t.Fatalf("serie=%v actual=%d previo=%d", serie, actual, previo)
	}

	ts, _, _ = tramosDe("12m", ahora)
	if len(ts) != 12 || ts[11].Etiqueta != "Dic 26" || ts[0].Etiqueta != "Ene 26" {
		t.Fatalf("12m: %v", ts)
	}
	// 30 de noviembre 22:00 Colombia (1/12 03:00 UTC) es noviembre.
	serie, _, _ = contar([]string{"2026-12-01T03:00:00Z"}, ts, ts[0].Desde)
	if serie[10] != 1 || serie[11] != 0 {
		t.Fatalf("cambio de mes mal asignado: %v", serie)
	}

	ts, _, _ = tramosDe("30d", ahora)
	dias := 0
	for _, x := range ts {
		dias += int(x.Hasta.Sub(x.Desde).Hours() / 24)
	}
	if len(ts) != 5 || dias != 30 {
		t.Fatalf("30d: %d tramos, %d dias", len(ts), dias)
	}
	if _, _, err := tramosDe("1a", ahora); err == nil {
		t.Fatal("periodo invalido deberia fallar")
	}
	if variacion(3, 0) != nil || *variacion(15, 10) != 50 {
		t.Fatal("variacion mal calculada")
	}
}
