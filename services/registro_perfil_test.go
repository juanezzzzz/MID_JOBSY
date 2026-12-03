package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api_MID/models"
)

func TestNormalizar(t *testing.T) {
	casos := map[string]string{
		"Cuidado de niños":            "cuidado de ninos",
		"  Cocina   y  Alimentación ": "cocina y alimentacion",
		"FEMENINO":                    "femenino",
	}
	for entrada, esperado := range casos {
		if got := normalizar(entrada); got != esperado {
			t.Errorf("normalizar(%q) = %q, se esperaba %q", entrada, got, esperado)
		}
	}
}

func TestNivelPorAnios(t *testing.T) {
	for anios, nivel := range map[int]string{0: "sin_experiencia", 1: "intermedio", 4: "intermedio", 5: "experto", 30: "experto"} {
		if got := nivelPorAnios(anios); got != nivel {
			t.Errorf("nivelPorAnios(%d) = %q, se esperaba %q", anios, got, nivel)
		}
	}
	malo := 61
	if validarAnios(&malo) == nil || validarAnios(nil) != nil {
		t.Error("los anos deben ir de 0 a 60 y ser opcionales")
	}
}

func TestValidarFechaNacimiento(t *testing.T) {
	if f, err := ValidarFechaNacimiento("1995-04-12"); err != nil || f != "1995-04-12T00:00:00Z" {
		t.Errorf("fecha valida: (%q, %v)", f, err)
	}
	for _, mala := range []string{"12/04/1995", "2999-01-01", "no es fecha"} {
		if _, err := ValidarFechaNacimiento(mala); err == nil {
			t.Errorf("ValidarFechaNacimiento(%q) deberia fallar", mala)
		}
	}
}

func TestEmpleoDesdeCambios(t *testing.T) {
	if _, hay := empleoDesdeCambios(map[string]any{"nombre": "Ana"}); hay {
		t.Error("sin campos de empleo deberia devolver false")
	}
	p, hay := empleoDesdeCambios(map[string]any{
		"experiencia": "3 anos", "barrio": "Centro", "distanciaKm": float64(7), // retirado: se ignora
		"modalidades": []any{"por_horas", 5},
	})
	if !hay || p.Experiencia != "3 anos" || p.Barrio != "Centro" || p.DistanciaKm != 0 ||
		len(p.Modalidades) != 1 || p.Modalidades[0] != "por_horas" {
		t.Errorf("empleoDesdeCambios = %+v, %v", p, hay)
	}
}

func TestModalidadesGuardaTodas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any = []any{}
		if r.URL.Path == "/v1/modalidades_trabajo" {
			data = []any{map[string]any{"Id": 1, "Nombre": "por_horas"}, map[string]any{"Id": 2, "Nombre": "tiempo_completo"}, map[string]any{"Id": 4, "Nombre": "fines_semana"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
	}))
	defer srv.Close()
	cli := NuevoClienteUpstream("catalogo", srv.URL, 5*time.Second)
	s := NuevoPerfilRegistro(cli, cli, cli, NuevoCatalogo(cli, time.Minute))
	lista, primera, err := s.modalidades(context.Background(), []models.Modalidad{"por_horas", "fin_de_semana", "por_horas"})
	if err != nil || lista != "por_horas,fin_de_semana" || primera != 1 {
		t.Fatalf("lista=%q primera=%d err=%v", lista, primera, err)
	}
	if _, _, err := s.modalidades(context.Background(), []models.Modalidad{"presencial"}); err == nil {
		t.Fatal("una modalidad sin equivalente debe rechazarse, no descartarse")
	}
}
