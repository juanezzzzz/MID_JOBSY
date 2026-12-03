package services

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// Jobsy_API#31: el arranque detecta los estados que faltan en la base.
func TestEstadosFaltantes(t *testing.T) {
	c := NuevoCatalogo(nil, time.Hour)
	c.cargadoEn, c.modalidades = time.Now(), map[string]int{}
	c.estados = map[string]map[string]int{}
	for ctx, nombres := range EstadosRequeridos {
		c.estados[ctx] = map[string]int{}
		for i, n := range nombres {
			c.estados[ctx][n] = i + 1
		}
	}
	if f, _ := c.EstadosFaltantes(context.Background()); len(f) != 0 {
		t.Fatalf("con todos no deberia faltar nada: %v", f)
	}
	delete(c.estados["pedido"], "procesando")
	delete(c.estados, "reporte")
	f, _ := c.EstadosFaltantes(context.Background())
	quiero := []string{"pedido/procesando", "reporte/abierto", "reporte/cerrado", "reporte/en_revision", "reporte/respondido", "reporte/resuelto"}
	if !reflect.DeepEqual(f, quiero) {
		t.Fatalf("faltan %v, quiero %v", f, quiero)
	}
}
