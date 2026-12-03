package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// upstreamPrivacidad: usuarios 1 (publico), 2 (no aparece en busquedas) y 3
// (perfil privado); el empleador 9 tiene una contratacion con el 3.
func upstreamPrivacidad(t *testing.T) *ClienteUpstream {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		var data any = []any{}
		switch r.URL.Path {
		case "/v1/roles_usuarios":
			data = []any{map[string]any{"Id": 1, "Nombre": "empleado"}}
		case "/v1/usuarios":
			var us []any
			for _, id := range []int{1, 2, 3} {
				if q == "" || strings.Contains(q, "Activo") || strings.Contains(q, "Id:"+string(rune('0'+id))) {
					us = append(us, map[string]any{"Id": id, "Nombre": "E", "Activo": true})
				}
			}
			data = us
		case "/v1/configuraciones":
			switch q {
			case "AparecerBusquedas:false":
				data = []any{map[string]any{"IdUsuarios": 2}}
			case "PerfilPublico:false":
				data = []any{map[string]any{"IdUsuarios": 3}}
			case "IdUsuarios:3":
				data = []any{map[string]any{"IdUsuarios": 3, "PerfilPublico": false}}
			default:
				data = []any{map[string]any{"PerfilPublico": true}}
			}
		case "/v1/contrataciones":
			if strings.Contains(q, "IdEmpleador:9") {
				data = []any{map[string]any{"Id": 1}}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
	}))
	t.Cleanup(srv.Close)
	return NuevoClienteUpstream("x", srv.URL, 5*time.Second)
}

func TestBuscadorRespetaLaPrivacidad(t *testing.T) {
	u := upstreamPrivacidad(t)
	s := NuevoEmpleados(u, u, nil).ConPrivacidad(u)
	pag, err := s.Listar(context.Background(), FiltroEmpleados{}, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if pag.Total != 1 || len(pag.Items) != 1 || pag.Items[0].ID != "1" {
		t.Fatalf("solo deberia salir el usuario publico: %+v", pag.Items)
	}
}

func TestFichaPrivadaSoloParaElYQuienTieneRelacion(t *testing.T) {
	u := upstreamPrivacidad(t)
	s := NuevoEmpleados(u, u, nil).ConPrivacidad(u)
	ctx := context.Background()
	casos := map[string]bool{"": false, "5": false, "3": true, "9": true}
	for visor, ve := range casos {
		ok, err := s.puedeVer(ctx, 3, visor)
		if err != nil || ok != ve {
			t.Fatalf("visor %q: puedeVer=%v (%v), esperaba %v", visor, ok, err, ve)
		}
	}
	if ok, _ := s.puedeVer(ctx, 1, ""); !ok {
		t.Fatal("un perfil publico lo ve cualquiera")
	}
}
