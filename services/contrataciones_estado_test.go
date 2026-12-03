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

// empleoContr simula una contratacion (id 1, empleador 9, empleado 4) y el
// perfil del empleado con su contador de trabajos.
type empleoContr struct {
	mu       sync.Mutex
	estado   int // 1 activa, 2 completada, 3 cancelada
	trabajos int
}

func (e *empleoContr) servir(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var data any = []any{}
	cuerpo := map[string]any{}
	if r.Method == http.MethodPut {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &cuerpo)
	}
	switch {
	case r.URL.Path == "/v1/estados":
		data = []any{
			map[string]any{"Id": 1, "Contexto": "contratacion", "Nombre": "activa"},
			map[string]any{"Id": 2, "Contexto": "contratacion", "Nombre": "completada"},
			map[string]any{"Id": 3, "Contexto": "contratacion", "Nombre": "cancelada"},
		}
	case r.URL.Path == "/v1/contrataciones":
		time.Sleep(5 * time.Millisecond) // ensancha la ventana de carrera
		data = []any{map[string]any{"Id": 1, "IdEmpleador": 9, "IdEmpleado": 4, "IdEstado": e.estado, "Activo": true}}
	case strings.HasPrefix(r.URL.Path, "/v1/contrataciones/"):
		if r.Method == http.MethodPut {
			e.estado = int(cuerpo["IdEstado"].(float64))
		}
		data = map[string]any{"Id": 1, "IdEstado": e.estado, "Activo": true}
	case r.URL.Path == "/v1/perfiles_empleado":
		data = []any{map[string]any{"Id": 5, "IdUsuarios": 4}}
	case strings.HasPrefix(r.URL.Path, "/v1/perfiles_empleado/"):
		if r.Method == http.MethodPut {
			e.trabajos = int(cuerpo["TotalTrabajos"].(float64))
		}
		data = map[string]any{"Id": 5, "TotalTrabajos": e.trabajos}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
}

func nuevasContrataciones(t *testing.T) (*Contrataciones, *empleoContr) {
	e := &empleoContr{estado: 1}
	srv := httptest.NewServer(http.HandlerFunc(e.servir))
	t.Cleanup(srv.Close)
	cli := NuevoClienteUpstream("empleo", srv.URL, 5*time.Second)
	return NuevoContrataciones(cli, NuevoCatalogo(cli, time.Minute), nil), e
}

// Dos «finalizar» a la vez: uno 200, el otro 409, y un solo trabajo sumado.
func TestFinalizarDobleYConcurrenteSumaUnaVez(t *testing.T) {
	s, e := nuevasContrataciones(t)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = s.Finalizar(context.Background(), "9", "1")
		}(i)
	}
	wg.Wait()
	ok, conflictos := 0, 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if me, _ := err.(*models.Error); me != nil && me.Status == http.StatusConflict {
			conflictos++
		}
	}
	if ok != 1 || conflictos != 3 || e.trabajos != 1 {
		t.Fatalf("ok=%d conflictos=%d trabajos=%d (esperaba 1, 3, 1)", ok, conflictos, e.trabajos)
	}
	// Una completada tampoco se cancela.
	if _, err := s.Cancelar(context.Background(), "4", "1", "Ya no la necesito"); err == nil {
		t.Fatal("no deberia cancelarse una contratacion completada")
	}
}

func TestCancelarSoloLasPartesYConMotivo(t *testing.T) {
	s, e := nuevasContrataciones(t)
	ctx := context.Background()
	if _, err := s.Cancelar(ctx, "77", "1", "Motivo valido"); err == nil {
		t.Fatal("un tercero no puede cancelar")
	}
	if _, err := s.Cancelar(ctx, "4", "1", ""); err == nil {
		t.Fatal("el motivo es obligatorio")
	}
	if _, err := s.Cancelar(ctx, "4", "1", "Me enferme"); err != nil || e.estado != 3 {
		t.Fatalf("el empleado deberia poder cancelar: %v estado=%d", err, e.estado)
	}
	if _, err := s.Finalizar(ctx, "9", "1"); err == nil || e.trabajos != 0 {
		t.Fatalf("una cancelada no se finaliza ni suma: %v trabajos=%d", err, e.trabajos)
	}
}
