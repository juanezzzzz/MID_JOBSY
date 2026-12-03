package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"api_MID/models"
)

// empleoHV simula Empleo_API y el catalogo con una hoja (id 1) y dos
// experiencias guardadas. falla hace fallar el POST numero N (0 = nunca).
type empleoHV struct {
	mu       sync.Mutex
	exps     map[int]map[string]any
	sig      int
	posts    int
	falla    int
	escritas int
}

func (e *empleoHV) servir(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var data any = []any{}
	switch {
	case r.URL.Path == "/v1/tipos":
		data = []any{map[string]any{"Id": 3, "Contexto": "experiencia_hv", "Nombre": "hogar_residencial"}}
	case r.URL.Path == "/v1/hojas_vida" && r.Method == http.MethodGet:
		data = []any{map[string]any{"Id": 1, "IdUsuarios": 7, "Resumen": "Antes", "EsPredeterminada": true, "Activo": true, "Educacion": "[]", "Habilidades": "[]", "ProgresoPct": 40}}
	case r.URL.Path == "/v1/hv_experiencias" && r.Method == http.MethodGet:
		var l []any
		for _, x := range e.exps {
			l = append(l, x)
		}
		data = l
	case r.URL.Path == "/v1/hv_experiencias" && r.Method == http.MethodPost:
		e.posts++
		e.escritas++
		if e.posts == e.falla {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "status": 500, "message": "caido"})
			return
		}
		var f map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &f)
		e.sig++
		f["Id"] = e.sig
		e.exps[e.sig] = f
		data = f
	case strings.HasPrefix(r.URL.Path, "/v1/hv_experiencias/") && r.Method == http.MethodDelete:
		e.escritas++
		id, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/v1/hv_experiencias/"))
		delete(e.exps, id)
		data = "ok"
	case r.Method == http.MethodPut:
		e.escritas++
		data = map[string]any{}
	case strings.HasPrefix(r.URL.Path, "/v1/hojas_vida/"):
		data = map[string]any{"Id": 1, "Resumen": "Antes", "Activo": true}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
}

func nuevoEmpleoHV(t *testing.T, falla int) (*HojasVida, *empleoHV) {
	e := &empleoHV{falla: falla, sig: 2, exps: map[int]map[string]any{
		1: {"Id": 1, "Cargo": "Aseo", "Empresa": "Casa Perez", "FechaInicio": "2020-01-01T00:00:00Z", "Activo": true},
		2: {"Id": 2, "Cargo": "Cocina", "Empresa": "Casa Gomez", "FechaInicio": "2021-03-01T00:00:00Z", "Activo": true},
	}}
	srv := httptest.NewServer(http.HandlerFunc(e.servir))
	t.Cleanup(srv.Close)
	cli := NuevoClienteUpstream("empleo", srv.URL, 5*time.Second)
	return NuevoHojasVida(cli, NuevoCatalogo(cli, time.Minute)), e
}

var previas = []models.Experiencia{
	{Cargo: "Aseo", Empresa: "Casa Perez", Desde: "2020-01"},
	{Cargo: "Cocina", Empresa: "Casa Gomez", Desde: "2021-03"},
}

// Si falla la 2.a experiencia nueva, las previas siguen y no queda media escritura.
func TestHojaVidaFalloAMitadNoPierdeExperiencias(t *testing.T) {
	s, e := nuevoEmpleoHV(t, 2)
	nuevas := append([]models.Experiencia{}, previas[0],
		models.Experiencia{Cargo: "Jardin", Empresa: "Finca Uno", Desde: "2022-01"},
		models.Experiencia{Cargo: "Ninera", Empresa: "Casa Diaz", Desde: "2023-01"})
	if _, err := s.Actualizar(context.Background(), "7", models.HojaVida{Experiencias: nuevas}); err == nil {
		t.Fatal("esperaba el error del upstream")
	}
	if len(e.exps) != 2 || e.exps[1] == nil || e.exps[2] == nil {
		t.Fatalf("se perdieron o sobran experiencias: %v", e.exps)
	}
}

func TestHojaVidaSinCambiosNoEscribeYResumenVacio(t *testing.T) {
	s, e := nuevoEmpleoHV(t, 0)
	antes := "Antes"
	if _, err := s.Actualizar(context.Background(), "7", models.HojaVida{ResumenProfesional: &antes, Experiencias: previas}); err != nil {
		t.Fatal(err)
	}
	if e.escritas != 0 {
		t.Fatalf("guardar sin cambios hizo %d escrituras", e.escritas)
	}
	vacio := ""
	if err := validarHojaVida(models.HojaVida{ResumenProfesional: &vacio}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Actualizar(context.Background(), "7", models.HojaVida{ResumenProfesional: &vacio}); err != nil {
		t.Fatal(err)
	}
	if e.escritas != 1 {
		t.Fatalf("el resumen vacio deberia escribirse una vez, escrituras=%d", e.escritas)
	}
	// Quitar una experiencia borra solo esa.
	if _, err := s.Actualizar(context.Background(), "7", models.HojaVida{Experiencias: previas[:1]}); err != nil {
		t.Fatal(err)
	}
	if len(e.exps) != 1 || e.exps[1] == nil {
		t.Fatalf("debia quedar solo la primera: %v", e.exps)
	}
}
