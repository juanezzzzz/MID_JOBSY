package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Tras dos resenas (5 y 3) el producto queda con 4.0 y 2 resenas.
func TestRecalcularCalificacionDelProducto(t *testing.T) {
	var fijado map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any = map[string]any{"Id": 8, "RatingPromedio": 0, "TotalResenas": 0}
		switch {
		case r.URL.Path == "/v1/resenas_productos":
			data = []any{map[string]any{"Id": 1, "Calificacion": 5}, map[string]any{"Id": 2, "Calificacion": 3}}
		case r.Method == http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &fijado)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
	}))
	defer srv.Close()
	s := NuevoResenasProductos(NuevoClienteUpstream("tienda", srv.URL, 5*time.Second), nil, nil)
	if err := s.recalcular(context.Background(), 8); err != nil {
		t.Fatal(err)
	}
	if fijado["RatingPromedio"] != 4.0 || fijado["TotalResenas"] != 2.0 {
		t.Fatalf("producto quedo con %v / %v", fijado["RatingPromedio"], fijado["TotalResenas"])
	}
}
