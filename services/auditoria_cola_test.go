package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// soporteFalso cuenta las filas de auditoria recibidas; caido responde 500.
func soporteFalso(t *testing.T, caido *atomic.Bool, demora time.Duration) (*ClienteUpstream, *atomic.Int64) {
	t.Helper()
	var filas atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(demora)
		if caido.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		filas.Add(1)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"success":true,"status":201,"data":{}}`))
	}))
	t.Cleanup(srv.Close)
	return NuevoClienteUpstream("soporte", srv.URL, 5*time.Second), &filas
}

func lineas(t *testing.T, ruta string) int {
	b, err := os.ReadFile(ruta)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

// AC-01: al apagar se escriben los pendientes antes de terminar.
func TestCerrarEscribeLaColaPendiente(t *testing.T) {
	var caido atomic.Bool
	cli, filas := soporteFalso(t, &caido, 5*time.Millisecond)
	respaldo := filepath.Join(t.TempDir(), "pendiente.jsonl")
	a := NuevaAuditoria(cli, nil, respaldo)
	for i := 0; i < 50; i++ {
		a.Encolar(EventoAuditoria{Accion: AccionPeticion, Ruta: "/x"})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.Cerrar(ctx)
	if filas.Load() != 50 || lineas(t, respaldo) != 0 {
		t.Fatalf("escritas %d, en respaldo %d; se esperaban 50 y 0", filas.Load(), lineas(t, respaldo))
	}
	// Lo que llega despues del cierre no se pierde ni hace panic.
	a.Encolar(EventoAuditoria{Accion: AccionPeticion})
	if lineas(t, respaldo) != 1 {
		t.Fatal("el evento tras el cierre debia ir al respaldo")
	}
}

// Si el plazo de apagado vence, lo que queda va al respaldo.
func TestCerrarSinTiempoRespaldaLoQueQueda(t *testing.T) {
	var caido atomic.Bool
	cli, filas := soporteFalso(t, &caido, 50*time.Millisecond)
	respaldo := filepath.Join(t.TempDir(), "pendiente.jsonl")
	a := NuevaAuditoria(cli, nil, respaldo)
	for i := 0; i < 20; i++ {
		a.Encolar(EventoAuditoria{Accion: AccionPeticion})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	a.Cerrar(ctx)
	if total := filas.Load() + int64(lineas(t, respaldo)); total != 20 {
		t.Fatalf("se perdieron eventos: escritos %d + respaldo %d", filas.Load(), lineas(t, respaldo))
	}
}

// AC-02: con Soporte_API caido nada se descarta; al volver se reinyecta.
func TestSoporteCaidoVaAlRespaldoYSeReinyecta(t *testing.T) {
	var caido atomic.Bool
	caido.Store(true)
	cli, filas := soporteFalso(t, &caido, 0)
	respaldo := filepath.Join(t.TempDir(), ".auditoria", "pendiente.jsonl")
	a := NuevaAuditoria(cli, nil, respaldo)
	for i := 0; i < 3; i++ {
		a.Encolar(EventoAuditoria{Accion: AccionPeticion, Ruta: "/caido"})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.Cerrar(ctx)
	if lineas(t, respaldo) != 3 {
		t.Fatalf("en respaldo %d, se esperaban 3", lineas(t, respaldo))
	}

	caido.Store(false)
	n, err := a.Reinyectar(context.Background())
	if err != nil || n != 3 || filas.Load() != 3 {
		t.Fatalf("reinyectados %d (err %v), filas %d", n, err, filas.Load())
	}
	if _, err := os.Stat(respaldo); !os.IsNotExist(err) {
		t.Fatal("el respaldo debia quedar vacio")
	}
}

// El respaldo vive bajo la raiz de archivos pero no se sirve.
func TestAbrirNoSirveElRespaldoDeAuditoria(t *testing.T) {
	raiz := t.TempDir()
	d, _ := NuevoAlmacenEnDisco(raiz, "http://mid")
	_ = os.MkdirAll(filepath.Join(raiz, ".auditoria"), 0o700)
	_ = os.WriteFile(filepath.Join(raiz, ".auditoria", "pendiente.jsonl"), []byte("{}\n"), 0o600)
	if _, _, err := d.Abrir(context.Background(), ".auditoria/pendiente.jsonl"); err == nil {
		t.Fatal("el respaldo de auditoria no debe servirse")
	}
}
