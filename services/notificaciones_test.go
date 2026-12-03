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

// usuariosAvisos es Usuarios_Api + catalogo: una configuracion fija y la
// bandeja de notificaciones en memoria.
type usuariosAvisos struct {
	mu     sync.Mutex
	config map[string]any
	avisos []map[string]any
	puts   int
}

func (u *usuariosAvisos) servir(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	defer u.mu.Unlock()
	var data any = []any{}
	ruta := strings.TrimPrefix(r.URL.Path, "/v1/")
	switch {
	case ruta == "tipos":
		data = []any{
			map[string]any{"Id": 1, "Contexto": "notificacion", "Nombre": "sistema"},
			map[string]any{"Id": 2, "Contexto": "notificacion", "Nombre": "postulacion"},
			map[string]any{"Id": 3, "Contexto": "notificacion", "Nombre": "mensaje"},
			map[string]any{"Id": 4, "Contexto": "notificacion", "Nombre": "pago"},
		}
	case ruta == "configuraciones":
		data = []any{u.config}
	case ruta == "notificaciones" && r.Method == http.MethodPost:
		var c map[string]any
		_ = json.NewDecoder(r.Body).Decode(&c)
		c["Id"] = len(u.avisos) + 1
		u.avisos = append(u.avisos, c)
		data = c
	case ruta == "notificaciones":
		l := []any{}
		q := r.URL.Query().Get("query")
		for _, a := range u.avisos {
			if !strings.HasPrefix(q, "Id:") || q == "Id:"+idTexto(a["Id"]) {
				l = append(l, a)
			}
		}
		data = l
	case strings.HasPrefix(ruta, "notificaciones/"):
		var i int
		for k, a := range u.avisos {
			if "notificaciones/"+idTexto(a["Id"]) == ruta {
				i = k
			}
		}
		if r.Method == http.MethodPut {
			var c map[string]any
			_ = json.NewDecoder(r.Body).Decode(&c)
			u.avisos[i] = c
			u.puts++
		}
		data = u.avisos[i]
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
}

func idTexto(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func nuevasNotificaciones(t *testing.T, config map[string]any) (*Notificaciones, *usuariosAvisos) {
	config["Id"], config["IdUsuarios"], config["Activo"] = 1, 7, true
	u := &usuariosAvisos{config: config}
	srv := httptest.NewServer(http.HandlerFunc(u.servir))
	t.Cleanup(srv.Close)
	cli := NuevoClienteUpstream("usuarios", srv.URL, 5*time.Second)
	return NuevoNotificaciones(cli, NuevoCatalogo(cli, time.Minute)).ConPreferencias(NuevoConfiguraciones(cli)), u
}

func todoEncendido() map[string]any {
	return map[string]any{"NotifPlataforma": true, "NotifCorreo": false, "NotifPostulaciones": true, "NotifMensajes": true,
		"NotifNuevasOfertas": true, "NotifActualizaciones": true}
}

func TestCanalesSegunMatrizYPreferencias(t *testing.T) {
	sinPost := filaConfiguracion{NotifPlataforma: true, NotifCorreo: true, NotifPostulaciones: false, NotifMensajes: true}
	if p, c := canales(EvNuevaPostulacion, &sinPost); p || c {
		t.Error("con notifPostulaciones=false una postulacion no se avisa por ningun canal")
	}
	if p, c := canales(EvReporte, &sinPost); !p || !c {
		t.Error("los mensajes siguen su propia preferencia")
	}
	sinCampana := filaConfiguracion{NotifPlataforma: false, NotifPostulaciones: true}
	if p, _ := canales(EvContratacion, &sinCampana); p {
		t.Error("notifPlataforma=false apaga la campana para avisos no transaccionales")
	}
	if p, _ := canales(EvPago, &sinCampana); !p {
		t.Error("un aviso transaccional siempre llega a la campana")
	}
	if p, c := canales(EvPedido, nil); !p || c {
		t.Error("sin preferencias: solo campana")
	}
	for ev, r := range matrizAvisos {
		if r.tipo == "" {
			t.Errorf("%s sin tipo de catalogo", ev)
		}
	}
}

// Criterio de MID#61: con notifPostulaciones=false, una nueva postulacion no
// crea notificacion para ese empleador.
func TestCrearRespetaLaPreferenciaDelDestinatario(t *testing.T) {
	cfg := todoEncendido()
	cfg["NotifPostulaciones"] = false
	n, u := nuevasNotificaciones(t, cfg)
	if err := n.Crear(context.Background(), 7, EvNuevaPostulacion, "Nueva postulacion", "x", "/app/mis-ofertas"); err != nil {
		t.Fatal(err)
	}
	if len(u.avisos) != 0 {
		t.Fatalf("no debia crear el aviso: %v", u.avisos)
	}
}

// Cada fila de la matriz crea el aviso para el destinatario indicado, con el
// tipo del catalogo que le toca.
func TestCadaEventoDeLaMatrizLlegaAlDestinatario(t *testing.T) {
	tipos := map[string]float64{"sistema": 1, "postulacion": 2, "mensaje": 3, "pago": 4}
	for ev, r := range matrizAvisos {
		n, u := nuevasNotificaciones(t, todoEncendido())
		if err := n.Crear(context.Background(), 7, ev, "t", "c", "/d"); err != nil {
			t.Fatalf("%s: %v", ev, err)
		}
		if len(u.avisos) != 1 || u.avisos[0]["IdUsuarios"].(float64) != 7 || u.avisos[0]["IdTipo"].(float64) != tipos[r.tipo] {
			t.Errorf("%s: avisos %v", ev, u.avisos)
		}
	}
}

func TestMarcarTodasYNoMarcarAjenas(t *testing.T) {
	n, u := nuevasNotificaciones(t, todoEncendido())
	u.avisos = []map[string]any{
		{"Id": 1, "IdUsuarios": 7, "Leida": false, "Activo": true},
		{"Id": 2, "IdUsuarios": 7, "Leida": true, "Activo": true},
		{"Id": 3, "IdUsuarios": 8, "Leida": false, "Activo": true},
	}
	if err := n.MarcarLeida(context.Background(), "7", "3"); err == nil {
		t.Fatal("no se puede marcar una notificacion ajena")
	}
	got, err := n.MarcarTodasLeidas(context.Background(), "7")
	if err != nil || got != 1 || u.avisos[0]["Leida"] != true || u.avisos[2]["Leida"] != false {
		t.Fatalf("marcar todas: %d %v %v", got, err, u.avisos)
	}
}
