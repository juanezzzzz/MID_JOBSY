package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"api_MID/models"
)

// upstreamCategorias simula Tienda_APi: categorias 1 y 2 activas, la 1 con dos
// productos (10 y 11). Anota los PUT que recibe por ruta.
func upstreamCategorias(t *testing.T, conflictoAlCrear bool) (*Tienda, map[string]map[string]any) {
	t.Helper()
	var mu sync.Mutex
	puts := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		status := 200
		mensaje := ""
		switch {
		case r.Method == http.MethodPost && conflictoAlCrear:
			status, mensaje = 400, `pq: duplicate key value violates unique constraint "ux_categorias_tienda_nombre" (23505)`
		case r.Method == http.MethodPost:
			data = map[string]any{"Id": 3}
		case r.Method == http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			var fila map[string]any
			_ = json.Unmarshal(b, &fila)
			mu.Lock()
			puts[r.URL.Path] = fila
			mu.Unlock()
			data = fila
		case r.URL.Path == "/v1/categorias_tienda":
			data = []any{map[string]any{"Id": 1, "Nombre": "Aseo", "Activa": true}}
		case strings.HasPrefix(r.URL.Path, "/v1/categorias_tienda/"):
			data = map[string]any{"Id": 1, "Nombre": "Aseo", "Activa": true}
		case r.URL.Path == "/v1/productos":
			if strings.Contains(r.URL.Query().Get("query"), "IdCategoriasTienda:1") {
				data = []any{map[string]any{"Id": 10}, map[string]any{"Id": 11}}
			} else {
				data = []any{}
			}
		case strings.HasPrefix(r.URL.Path, "/v1/productos/"):
			data = map[string]any{"Id": 10, "IdCategoriasTienda": map[string]any{"Id": 1}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": status == 200, "status": status, "message": mensaje, "data": data})
	}))
	t.Cleanup(srv.Close)
	return NuevoTienda(NuevoClienteUpstream("tienda", srv.URL, 5*time.Second), nil, nil), puts
}

func TestBorrarCategoriaConProductosSinDestinoEsConflicto(t *testing.T) {
	s, puts := upstreamCategorias(t, false)
	err := s.AdminBorrarCategoria(context.Background(), "1", "")
	if e := models.Desde(err); e.Codigo != models.CodConflicto {
		t.Fatalf("esperaba 409, llego %v", err)
	}
	if len(puts) != 0 {
		t.Fatalf("no debia tocar nada: %v", puts)
	}
}

func TestBorrarCategoriaMueveLosProductosYLaDesactiva(t *testing.T) {
	s, puts := upstreamCategorias(t, false)
	if err := s.AdminBorrarCategoria(context.Background(), "1", "2"); err != nil {
		t.Fatal(err)
	}
	for _, ruta := range []string{"/v1/productos/10", "/v1/productos/11"} {
		cat, _ := puts[ruta]["IdCategoriasTienda"].(map[string]any)
		if cat["Id"] != 2.0 {
			t.Fatalf("%s quedo en la categoria %v", ruta, puts[ruta]["IdCategoriasTienda"])
		}
	}
	if puts["/v1/categorias_tienda/1"]["Activa"] != false {
		t.Fatalf("la categoria no quedo inactiva: %v", puts["/v1/categorias_tienda/1"])
	}
}

func TestBorrarCategoriaNoMueveAElMisma(t *testing.T) {
	s, _ := upstreamCategorias(t, false)
	err := s.AdminBorrarCategoria(context.Background(), "1", "1")
	if e := models.Desde(err); e.Codigo != models.CodValidacion {
		t.Fatalf("esperaba validacion, llego %v", err)
	}
}

// Dos altas a la vez pasan la comprobacion previa; la segunda choca con el
// indice unico y debe llegar como 409 con el mensaje del nombre.
func TestCrearCategoriaChocaConElIndiceUnico(t *testing.T) {
	s, _ := upstreamCategorias(t, true)
	_, err := s.AdminCrearCategoria(context.Background(), "Jardineria")
	e := models.Desde(err)
	if e.Codigo != models.CodConflicto || e.Mensaje != errNombreCategoriaOcupado {
		t.Fatalf("esperaba 409 de nombre ocupado, llego %v", err)
	}
}

func TestCrearCategoriaConNombreExistenteSinImportarMayusculas(t *testing.T) {
	s, _ := upstreamCategorias(t, false)
	_, err := s.AdminCrearCategoria(context.Background(), "  aseo ")
	if e := models.Desde(err); e.Codigo != models.CodConflicto {
		t.Fatalf("esperaba 409, llego %v", err)
	}
}
