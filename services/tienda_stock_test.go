package services

import (
	"context"
	"testing"
)

// La edicion general no acepta stock: lo cambia solo el ajuste por diferencia.
func TestEditarProductoNoTocaElStock(t *testing.T) {
	s := &Tienda{}
	diez := 10
	if _, err := s.AdminActualizarProducto(context.Background(), "3", PeticionProducto{Stock: &diez}); err == nil {
		t.Fatal("editar con stock deberia rechazarse")
	}
}
