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

// MID#57: buscar empleados por parte del nombre o del apellido.
func TestCoincideNombre(t *testing.T) {
	for _, b := range []string{"", "valentina", "VALEN", "ospina", "valen osp", "Valentína"} {
		if !coincideNombre("Valentina Ospina", normalizar(b)) {
			t.Fatalf("%q deberia encontrar a Valentina Ospina", b)
		}
	}
	if coincideNombre("Valentina Ospina", normalizar("laura")) {
		t.Fatal("laura no deberia encontrar a Valentina")
	}
}
