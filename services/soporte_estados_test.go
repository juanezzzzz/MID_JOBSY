package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// reportesFalsos es Soporte_API + catalogo con un reporte y su historial.
// Estados: 1 abierto, 2 en_revision, 3 respondido, 4 resuelto, 5 cerrado.
type reportesFalsos struct {
	mu        sync.Mutex
	reporte   map[string]any
	historial []map[string]any
}

func (f *reportesFalsos) servir(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var data any = []any{}
	ruta := strings.TrimPrefix(r.URL.Path, "/v1/")
	switch {
	case ruta == "estados":
		l := []any{}
		for i, n := range []string{"abierto", "en_revision", "respondido", "resuelto", "cerrado"} {
			l = append(l, map[string]any{"Id": i + 1, "Contexto": "reporte", "Nombre": n})
		}
		data = l
	case ruta == "reportes":
		data = []any{f.reporte}
	case strings.HasPrefix(ruta, "reportes/"):
		if r.Method == http.MethodPut {
			var c map[string]any
			_ = json.NewDecoder(r.Body).Decode(&c)
			f.reporte = c
		}
		data = f.reporte
	case ruta == "reporte_historial" && r.Method == http.MethodPost:
		var c map[string]any
		_ = json.NewDecoder(r.Body).Decode(&c)
		if c["CreadoEn"] == nil {
			c["CreadoEn"] = time.Now().UTC().Format(time.RFC3339)
		}
		f.historial = append(f.historial, c)
		data = c
	case ruta == "reporte_historial":
		l := []any{}
		for _, h := range f.historial {
			l = append(l, h)
		}
		data = l
	case ruta == "reporte_mensajes":
		data = map[string]any{"Id": 1}
		if r.Method == http.MethodGet {
			data = []any{}
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
}

func nuevoSoporteFalso(t *testing.T, estado int) (*Soporte, *reportesFalsos) {
	f := &reportesFalsos{reporte: map[string]any{"Id": 9, "IdUsuarios": 4, "IdEstado": estado, "Activo": true, "Descripcion": "Asunto"}}
	srv := httptest.NewServer(http.HandlerFunc(f.servir))
	t.Cleanup(srv.Close)
	cli := NuevoClienteUpstream("soporte", srv.URL, 5*time.Second)
	return NuevoSoporte(cli, NuevoCatalogo(cli, time.Minute)), f
}

// Criterio de MID#64: en_revision -> abierto sin motivo da 400; con motivo da
// 200 y deja la fila de historial con quien y por que.
func TestReporteVolverAAbiertoExigeMotivo(t *testing.T) {
	s, f := nuevoSoporteFalso(t, 2)
	ctx := context.Background()
	if _, err := s.CambiarEstado(ctx, "1", "9", "abierto", ""); err == nil || !strings.Contains(err.Error(), "motivo") {
		t.Fatalf("sin motivo debe fallar: %v", err)
	}
	r, err := s.CambiarEstado(ctx, "1", "9", "abierto", "Falta informacion del usuario")
	if err != nil || r.Estado != "abierto" || r.AsignadoID != "1" {
		t.Fatalf("con motivo: %+v %v", r, err)
	}
	if len(f.historial) != 1 || f.historial[0]["EstadoAnterior"] != "en_revision" || f.historial[0]["IdActor"].(float64) != 1 ||
		f.historial[0]["Motivo"] != "Falta informacion del usuario" {
		t.Fatalf("historial: %v", f.historial)
	}
	h, err := s.Historial(ctx, "4", false, "9")
	if err != nil || len(h) != 1 || h[0].Quien != "soporte" || h[0].ActorID != "" {
		t.Fatalf("el titular ve el historial sin ids de agentes: %+v %v", h, err)
	}
	if _, err := s.Historial(ctx, "5", false, "9"); err == nil {
		t.Fatal("un usuario ajeno no ve el historial")
	}
}

func TestTransicionesDeReporte(t *testing.T) {
	casos := []struct {
		de, a, motivo string
		ok            bool
	}{
		{"abierto", "en_revision", "", true},
		{"abierto", "cerrado", "", false},
		{"abierto", "cerrado", "Duplicado del #3", true},
		{"respondido", "resuelto", "", true},
		{"resuelto", "cerrado", "", true},
		{"cerrado", "en_revision", "lo que sea", false},
		{"cerrado", "abierto", "Reabierto a pedido", true},
	}
	for _, c := range casos {
		if err := validarTransicionReporte(c.de, c.a, c.motivo); (err == nil) != c.ok {
			t.Errorf("%s -> %s (%q): %v", c.de, c.a, c.motivo, err)
		}
	}
	if estadoReporteAFront("resuelto") == estadoReporteAFront("cerrado") {
		t.Error("resuelto y cerrado deben distinguirse")
	}
}

// El usuario reabre escribiendo en un caso resuelto dentro del plazo; despues
// del plazo, o si esta cerrado, no.
func TestUsuarioReabreUnResueltoDentroDelPlazo(t *testing.T) {
	ctx := context.Background()
	s, f := nuevoSoporteFalso(t, 4)
	f.historial = []map[string]any{{"EstadoAnterior": "respondido", "EstadoNuevo": "resuelto", "IdActor": 1, "CreadoEn": time.Now().Add(-48 * time.Hour).Format(time.RFC3339)}}
	if _, err := s.Responder(ctx, "4", "9", "Sigue pasando"); err != nil {
		t.Fatal(err)
	}
	if f.reporte["IdEstado"].(float64) != 1 || f.historial[1]["EstadoNuevo"] != "abierto" {
		t.Fatalf("debe reabrirse: %v %v", f.reporte, f.historial)
	}

	s2, f2 := nuevoSoporteFalso(t, 4)
	f2.historial = []map[string]any{{"EstadoNuevo": "resuelto", "IdActor": 1, "CreadoEn": time.Now().AddDate(0, 0, -(diasReapertura + 1)).Format(time.RFC3339)}}
	if _, err := s2.Responder(ctx, "4", "9", "Hola"); err == nil {
		t.Fatal("pasado el plazo no se reabre")
	}
	s3, _ := nuevoSoporteFalso(t, 5)
	if _, err := s3.Responder(ctx, "4", "9", "Hola"); err == nil {
		t.Fatal("un cerrado no admite mensajes del usuario")
	}
	if err := s3.Retirar(ctx, "1", "9", ""); err == nil {
		t.Fatal("retirar exige motivo")
	}
}
