package services

import "testing"

func TestMotivoAjusteStock(t *testing.T) {
	if _, err := MotivoAjusteStock("  "); err == nil {
		t.Fatal("sin motivo deberia fallar")
	}
	if m, err := MotivoAjusteStock(" Conteo físico "); err != nil || m != "Conteo físico" {
		t.Fatalf("motivo valido: %q %v", m, err)
	}
}
