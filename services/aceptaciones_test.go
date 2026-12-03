package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Front#79: la ultima version aceptada de cada documento gana.
func TestMisAceptacionesUltimaVersion(t *testing.T) {
	filas := []map[string]any{ // de lo mas reciente a lo mas antiguo
		{"Id": 3, "Accion": "aceptacion_legal", "Detalle": `{"documentos":[{"documento":"terminos_usuarios","version":"2.0"}]}`},
		{"Id": 2, "Accion": "aceptacion_legal", "Detalle": `{"documentos":[{"documento":"terminos_usuarios","version":"1.0"},{"documento":"tratamiento_datos","version":"1.0"}]}`},
		{"Id": 1, "Accion": "aceptacion_legal", "Detalle": `no es json`},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": filas})
	}))
	defer srv.Close()
	a := &Auditoria{soporte: NuevoClienteUpstream("soporte", srv.URL, 5*time.Second)}
	got, err := a.MisAceptaciones(context.Background(), 4)
	if err != nil {
		t.Fatal(err)
	}
	if got["terminos_usuarios"] != "2.0" || got["tratamiento_datos"] != "1.0" {
		t.Fatalf("versiones: %v", got)
	}
}
