package services

import (
	"testing"

	"api_MID/models"
)

func TestValidarAceptaciones(t *testing.T) {
	ok := []models.AceptacionLegal{{Documento: "terminos_usuarios", Version: "1.0"}, {Documento: "tratamiento_datos", Version: "1.0"}}
	if _, err := ValidarAceptaciones(ok, "terminos_usuarios", "tratamiento_datos"); err != nil {
		t.Fatalf("registro valido rechazado: %v", err)
	}
	casos := map[string][]models.AceptacionLegal{
		"falta obligatorio":   ok[:1],
		"documento inventado": {{Documento: "otro", Version: "1.0"}},
		"sin version":         {{Documento: "terminos_usuarios", Version: " "}},
		"vacio":               nil,
	}
	for nombre, lista := range casos {
		if _, err := ValidarAceptaciones(lista, "terminos_usuarios", "tratamiento_datos"); err == nil {
			t.Errorf("%s: se esperaba error", nombre)
		}
	}
	if recortar("áéíóú", 3) != "áéí" {
		t.Error("recortar parte letras")
	}
}
