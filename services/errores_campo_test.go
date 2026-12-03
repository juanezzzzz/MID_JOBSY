package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api_MID/models"
)

func campos(t *testing.T, err error) map[string]string {
	t.Helper()
	var e *models.Error
	if !errors.As(err, &e) || e.Codigo != models.CodValidacion {
		t.Fatalf("esperaba un error de validacion, fue %v", err)
	}
	return e.Campos
}

// Cada error de formulario dice que campo fallo (MID#46).
func TestErroresDeValidacionTraenElCampo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": []any{map[string]any{"Id": 5, "IdUsuarios": 7}}})
	}))
	defer srv.Close()
	cli := NuevoClienteUpstream("empleo", srv.URL, 5*time.Second)
	s := NuevoPerfilEmpleado(cli, NuevoCatalogo(cli, time.Minute))
	franjas := []models.FranjaAgenda{
		{Dia: "lun", HoraInicio: "08:00", HoraFin: "12:00"},
		{Dia: "mar", HoraInicio: "08:00", HoraFin: "12:00"},
		{Dia: "mie", HoraInicio: "14:00", HoraFin: "10:00"},
	}
	_, err := s.FijarDisponibilidad(context.Background(), "7", franjas)
	if c := campos(t, err); c["franjas[2].horaFin"] == "" {
		t.Fatalf("la franja 3 debia señalar horaFin: %v", c)
	}

	exps := make([]models.Experiencia, 21)
	if c := campos(t, validarHojaVida(models.HojaVida{Experiencias: exps})); c["experiencias"] == "" {
		t.Fatalf("el tope de experiencias debia señalar el campo: %v", c)
	}
}

func TestFranjasSinSolapesNiDuplicados(t *testing.T) {
	casos := []struct {
		franjas []models.FranjaAgenda
		campo   string
	}{
		{[]models.FranjaAgenda{{Dia: "lun", HoraInicio: "08:00", HoraFin: "18:00"}, {Dia: "lun", HoraInicio: "13:00", HoraFin: "17:00"}}, "franjas[1].horaInicio"},
		{[]models.FranjaAgenda{{Dia: "mar", HoraInicio: "08:00", HoraFin: "12:00"}, {Dia: "mar", HoraInicio: "08:00", HoraFin: "12:00"}}, "franjas[1].horaInicio"},
	}
	for _, c := range casos {
		if got := campos(t, validarSolapes(c.franjas)); got[c.campo] == "" {
			t.Fatalf("%v: esperaba error en %s, fue %v", c.franjas, c.campo, got)
		}
	}
	if validarSolapes([]models.FranjaAgenda{{Dia: "lun", HoraInicio: "08:00", HoraFin: "12:00"}, {Dia: "lun", HoraInicio: "12:00", HoraFin: "16:00"}, {Dia: "mar", HoraInicio: "08:00", HoraFin: "12:00"}}) != nil {
		t.Fatal("franjas contiguas o de otro dia son validas")
	}
}
