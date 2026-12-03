package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api_MID/models"
)

// Empleador 9 y empleado 4 con una contratacion (postulacion 30) en estado
// estado; resenas guarda lo publicado.
func resenasFalsas(t *testing.T, estado int) (*Resenas, *[]map[string]any) {
	var guardadas []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any = []any{}
		q := r.URL.Query().Get("query")
		switch r.URL.Path {
		case "/v1/estados":
			data = []any{map[string]any{"Id": 1, "Contexto": "contratacion", "Nombre": "activa"}, map[string]any{"Id": 2, "Contexto": "contratacion", "Nombre": "completada"}}
		case "/v1/tipos":
			data = []any{map[string]any{"Id": 5, "Contexto": "resena", "Nombre": "empleador_a_empleado"}, map[string]any{"Id": 6, "Contexto": "resena", "Nombre": "empleado_a_empleador"}}
		case "/v1/contrataciones":
			if strings.Contains(q, "IdEmpleador:9") && strings.Contains(q, "IdEmpleado:4") {
				data = []any{map[string]any{"Id": 1, "IdEmpleador": 9, "IdEmpleado": 4, "IdEstado": estado, "IdPostulaciones": map[string]any{"Id": 30}, "Activo": true}}
			}
		case "/v1/resenas":
			if r.Method == http.MethodPost {
				var f map[string]any
				_ = json.NewDecoder(r.Body).Decode(&f)
				guardadas = append(guardadas, f)
				data = map[string]any{"Id": len(guardadas)}
			} else if strings.Contains(q, "IdReviewer") {
				var l []any
				for _, g := range guardadas {
					if strings.Contains(q, "IdReviewer:"+strings.TrimSuffix(strings.TrimPrefix(jsonNum(g["IdReviewer"]), ""), "")) {
						l = append(l, g)
					}
				}
				data = l
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
	}))
	t.Cleanup(srv.Close)
	cli := NuevoClienteUpstream("empleo", srv.URL, 5*time.Second)
	return NuevoResenas(cli, NuevoCatalogo(cli, time.Minute)), &guardadas
}

func jsonNum(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestResenaSoloTrasCompletarYUnaVez(t *testing.T) {
	ctx := context.Background()
	p := PeticionResena{SobreUsuarioID: "4", Calificacion: 5, Comentario: "Excelente"}

	activa, _ := resenasFalsas(t, 1)
	if _, err := activa.Publicar(ctx, "9", p); err == nil || err.(*models.Error).Status != http.StatusConflict {
		t.Fatalf("antes de completar deberia ser 409: %v", err)
	}

	s, guardadas := resenasFalsas(t, 2)
	if _, err := s.Publicar(ctx, "9", p); err != nil {
		t.Fatalf("el empleador deberia poder resenar: %v", err)
	}
	if _, err := s.Publicar(ctx, "9", p); err == nil || err.(*models.Error).Status != http.StatusConflict {
		t.Fatalf("la segunda resena deberia ser 409: %v", err)
	}
	// El empleado tambien puede valorar al empleador, una vez.
	if _, err := s.Publicar(ctx, "4", PeticionResena{SobreUsuarioID: "9", Calificacion: 4, Comentario: "Buen trato"}); err != nil {
		t.Fatalf("el empleado deberia poder resenar al empleador: %v", err)
	}
	if len(*guardadas) != 2 || (*guardadas)[1]["IdTipo"] != 6.0 {
		t.Fatalf("resenas guardadas: %v", *guardadas)
	}
	if _, err := s.Publicar(ctx, "77", PeticionResena{SobreUsuarioID: "4", Calificacion: 1, Comentario: "x"}); err == nil {
		t.Fatal("un tercero no puede resenar")
	}
}
