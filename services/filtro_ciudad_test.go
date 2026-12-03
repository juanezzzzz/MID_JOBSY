package services

import (
	"testing"

	"api_MID/models"
)

// MID#57: la ciudad no exige tildes, mayusculas ni el nombre completo.
func TestFiltroCiudadSinTildesNiMayusculas(t *testing.T) {
	o := models.Oferta{Ciudad: "Medellín"}
	for _, c := range []string{"medellin", "MEDELLÍN", " Medell "} {
		if !coincide(o, models.FiltrosOferta{Ciudad: c}) {
			t.Fatalf("%q deberia coincidir con Medellín", c)
		}
	}
	if coincide(o, models.FiltrosOferta{Ciudad: "Bogotá"}) {
		t.Fatal("Bogotá no deberia coincidir con Medellín")
	}
}
