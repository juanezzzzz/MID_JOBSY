package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// suscFalsa es suscripciones_API + estados en memoria. fallaPut hace fallar
// el PUT de esa suscripcion.
type suscFalsa struct {
	mu       sync.Mutex
	filas    map[int]map[string]any
	fallaPut int
	posts    int
}

func (f *suscFalsa) servir(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var data any = []any{}
	ruta := strings.TrimPrefix(r.URL.Path, "/v1/")
	switch {
	case ruta == "estados":
		data = []any{
			map[string]any{"Id": 1, "Contexto": "suscripcion", "Nombre": "activa"},
			map[string]any{"Id": 2, "Contexto": "suscripcion", "Nombre": "cancelada"},
			map[string]any{"Id": 3, "Contexto": "suscripcion", "Nombre": "expirada"},
		}
	case ruta == "planes":
		data = []any{map[string]any{"Id": 2, "Nombre": "Premium", "Activo": true}}
	case ruta == "usuarios_suscripciones" && r.Method == http.MethodPost:
		var c map[string]any
		_ = json.NewDecoder(r.Body).Decode(&c)
		f.posts++
		c["Id"] = len(f.filas) + 1
		f.filas[len(f.filas)+1] = c
		data = c
	case ruta == "usuarios_suscripciones":
		ids := []int{}
		for id, c := range f.filas {
			if c["Activo"] == true {
				ids = append(ids, id)
			}
		}
		sort.Sort(sort.Reverse(sort.IntSlice(ids)))
		l := []any{}
		for _, id := range ids {
			l = append(l, f.filas[id])
		}
		data = l
	case strings.HasPrefix(ruta, "usuarios_suscripciones/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(ruta, "usuarios_suscripciones/"))
		if r.Method == http.MethodPut {
			if id == f.fallaPut {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "status": 500, "message": "caido"})
				return
			}
			var c map[string]any
			_ = json.NewDecoder(r.Body).Decode(&c)
			f.filas[id] = c
		}
		data = f.filas[id]
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
}

func nuevasSuscripciones(t *testing.T, filas map[int]map[string]any) (*Suscripciones, *suscFalsa) {
	f := &suscFalsa{filas: filas}
	srv := httptest.NewServer(http.HandlerFunc(f.servir))
	t.Cleanup(srv.Close)
	cli := NuevoClienteUpstream("suscripciones", srv.URL, 5*time.Second)
	return NuevoSuscripciones(cli, NuevoCatalogo(cli, time.Minute)), f
}

func filaActiva(plan int, fin time.Time, auto bool) map[string]any {
	return map[string]any{"Id": 1, "IdUsuarios": 5, "IdPlanes": map[string]any{"Id": plan}, "Activo": true,
		"InicioEn": fin.AddDate(0, -1, 0).Format(time.RFC3339), "FinEn": fin.Format(time.RFC3339), "AutoRenovar": auto}
}

func TestVigenciaDemoRenuevaOVence(t *testing.T) {
	ahora := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	if _, v, c := vigencia(ahora.Add(time.Hour), false, ahora); v || c {
		t.Fatal("un plan vigente no cambia")
	}
	if _, v, _ := vigencia(ahora.AddDate(0, 0, -1), false, ahora); !v {
		t.Fatal("sin auto-renovacion, un plan pasado vence")
	}
	fin, v, c := vigencia(time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC), true, ahora)
	if v || !c || !fin.Equal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("con auto-renovacion se corre mes a mes hasta pasar ahora: %v %v %v", fin, v, c)
	}
}

// Comentario de MID#33: Mia filtraba solo por Activo y daba por vigente un
// plan vencido.
func TestMiaNoDevuelveUnPlanVencido(t *testing.T) {
	s, f := nuevasSuscripciones(t, map[int]map[string]any{1: filaActiva(2, time.Now().AddDate(0, 0, -3), false)})
	got, err := s.Mia(context.Background(), "5")
	if err != nil || got != nil {
		t.Fatalf("un plan vencido sin renovacion no es vigente: %v %v", got, err)
	}
	if f.filas[1]["Activo"] != false || f.filas[1]["IdEstado"].(float64) != 3 {
		t.Fatalf("debe quedar expirada: %v", f.filas[1])
	}
}

// Si cerrar el plan anterior falla, se deshace el nuevo: ni dos activos ni
// perdida del anterior. Al reintentar sin fallo, queda solo el nuevo.
func TestCambioDePlanConFalloYReintento(t *testing.T) {
	s, f := nuevasSuscripciones(t, map[int]map[string]any{1: filaActiva(1, time.Now().AddDate(0, 0, 10), true)})
	f.fallaPut = 1
	if _, err := s.Suscribir(context.Background(), "5", "2"); err == nil {
		t.Fatal("esperaba error al no poder cerrar el plan anterior")
	}
	if f.filas[1]["Activo"] != true || f.filas[2]["Activo"] != false {
		t.Fatalf("debe seguir solo el anterior: %v", f.filas)
	}

	f.fallaPut = 0
	got, err := s.Suscribir(context.Background(), "5", "2")
	if err != nil || got.PlanID != "2" {
		t.Fatalf("reintento: %v %v", got, err)
	}
	activas := 0
	for _, c := range f.filas {
		if c["Activo"] == true {
			activas++
		}
	}
	if activas != 1 || f.filas[1]["Activo"] != false {
		t.Fatalf("debe quedar una sola activa, la nueva: %v", f.filas)
	}

	// Doble clic sobre el mismo plan: no crea otra.
	antes := f.posts
	if _, err := s.Suscribir(context.Background(), "5", "2"); err != nil || f.posts != antes {
		t.Fatalf("suscribirse de nuevo al mismo plan no debe crear otra: %v posts=%d", err, f.posts)
	}
}
