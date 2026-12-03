package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestReglasDeFiltro(t *testing.T) {
	if !coincideOficio([]string{"Cocina", "Planchado"}, "cocína") || coincideOficio([]string{"Planchado"}, "Cocina") || !coincideOficio(nil, "") {
		t.Fatal("oficio mal comparado")
	}
	if !cubreSemana(map[string]int{"lun": 480, "mar": 360}, []string{"lun", "mar"}, 6) ||
		cubreSemana(map[string]int{"lun": 480}, []string{"lun", "mar"}, 1) ||
		cubreSemana(map[string]int{"lun": 240, "mar": 480}, []string{"lun", "mar"}, 6) {
		t.Fatal("la semana exige todos los dias con las horas pedidas")
	}
	if d := diasDeHorario("Lun, Mie · 08:00 a 12:00"); len(d) != 2 || !algunDia(d, []string{"mie", "sab"}) || algunDia(d, []string{"sab", "dom"}) {
		t.Fatalf("dias de oferta: %v", d)
	}
	if d := DiasValidos("lun, xx,MAR,lun"); len(d) != 2 {
		t.Fatalf("dias validos: %v", d)
	}
}

// 60 empleados; solo el 55 cocina y solo el 55 trabaja lunes y martes:
// los filtros lo encuentran aunque este lejos de los 50 primeros.
func TestBuscadorFiltraEnElServidorMasAllaDe50(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any = []any{}
		switch r.URL.Path {
		case "/v1/roles_usuarios":
			data = []any{map[string]any{"Id": 1, "Nombre": "empleado"}}
		case "/v1/usuarios":
			var us []any
			for i := 1; i <= 60; i++ {
				us = append(us, map[string]any{"Id": i, "Nombre": fmt.Sprint("E", i), "Activo": true})
			}
			data = us
		case "/v1/perfiles_empleado":
			var ps []any
			for i := 1; i <= 60; i++ {
				ps = append(ps, map[string]any{"Id": 100 + i, "IdUsuarios": i, "Activo": true})
			}
			data = ps
		case "/v1/especialidades":
			data = []any{map[string]any{"Id": 1, "Nombre": "Cocina"}, map[string]any{"Id": 2, "Nombre": "Planchado"}}
		case "/v1/tr_perfil_especialidades":
			var es []any
			for i := 1; i <= 60; i++ {
				id := 2
				if i == 55 {
					id = 1
				}
				es = append(es, map[string]any{"IdPerfilesEmpleado": map[string]any{"Id": 100 + i}, "IdEspecialidades": map[string]any{"Id": id}})
			}
			data = es
		case "/v1/dias_semana":
			data = []any{map[string]any{"Id": 1, "Nombre": "lun"}, map[string]any{"Id": 2, "Nombre": "mar"}}
		case "/v1/disponibilidad_empleado":
			data = []any{
				map[string]any{"IdPerfilesEmpleado": map[string]any{"Id": 155}, "IdDiaSemana": 1, "HoraInicio": "08:00", "HoraFin": "16:00", "Activo": true},
				map[string]any{"IdPerfilesEmpleado": map[string]any{"Id": 155}, "IdDiaSemana": 2, "HoraInicio": "08:00", "HoraFin": "16:00", "Activo": true},
				map[string]any{"IdPerfilesEmpleado": map[string]any{"Id": 103}, "IdDiaSemana": 1, "HoraInicio": "08:00", "HoraFin": "16:00", "Activo": true},
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
	}))
	defer srv.Close()
	u := NuevoClienteUpstream("x", srv.URL, 5*time.Second)
	s := NuevoEmpleados(u, u, NuevoCatalogo(u, time.Minute))
	ctx := context.Background()
	for _, f := range []FiltroEmpleados{{Oficio: "Cocina"}, {Dias: []string{"lun", "mar"}, Horas: 6}} {
		pag, err := s.Listar(ctx, f, 1, 9)
		if err != nil || pag.Total != 1 || len(pag.Items) != 1 || pag.Items[0].ID != "55" {
			t.Fatalf("filtro %+v: total=%d items=%v err=%v", f, pag.Total, pag.Items, err)
		}
	}
	if pag, _ := s.Listar(ctx, FiltroEmpleados{}, 1, 9); pag.Total != 60 || len(pag.Items) != 9 {
		t.Fatalf("sin filtros: total=%d items=%d", pag.Total, len(pag.Items))
	}
}
