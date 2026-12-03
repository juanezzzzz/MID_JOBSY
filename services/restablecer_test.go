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

func TestRestablecerPasswordRechazaTokenInvalidoOVencido(t *testing.T) {
	token := strings.Repeat("a", 64)
	vencida := time.Now().Add(-time.Minute).Format(time.RFC3339)
	casos := []struct {
		nombre, token, cuerpo string
	}{
		{"token corto", "abc", `{"success":true,"data":[]}`},
		{"token desconocido", token, `{"success":true,"data":[]}`},
		{"token vencido", token, `{"success":true,"data":[{"Id":1,"Activo":true,"TokenExpiraEn":"` + vencida + `"}]}`},
		{"cuenta inactiva", token, `{"success":true,"data":[{"Id":1,"Activo":false,"TokenExpiraEn":"2999-01-01T00:00:00Z"}]}`},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			cu := NuevoCuentas(servidorQueResponde(t, http.StatusOK, c.cuerpo), nil)
			err := cu.RestablecerPassword(context.Background(), c.token, "clave1234")
			if err == nil || !strings.Contains(err.Error(), "vencio") {
				t.Fatalf("esperaba error de enlace invalido, got %v", err)
			}
		})
	}
}

func TestHashTokenResetEsDeterministaYNoElToken(t *testing.T) {
	if hashTokenReset("x") != hashTokenReset("x") || hashTokenReset("x") == "x" || len(hashTokenReset("x")) != 64 {
		t.Fatal("hashTokenReset debe ser sha256 hex estable")
	}
}

func TestLimiteDeCorreosDeRecuperacionPorCuenta(t *testing.T) {
	c := &Cuentas{}
	if !c.puedeEnviarRecuperacion("a@x.co") {
		t.Fatal("el primer envio debe pasar")
	}
	if c.puedeEnviarRecuperacion("a@x.co") {
		t.Fatal("el segundo envio inmediato debe frenarse")
	}
	if !c.puedeEnviarRecuperacion("b@x.co") {
		t.Fatal("otra cuenta no debe verse afectada")
	}
}

func TestMensajeDeRecuperacionLlevaTextoYHTML(t *testing.T) {
	m := armarMensaje("de@x.co", "a@x.co", "Asunto", "texto", "<p>html</p>")
	for _, parte := range []string{"multipart/alternative", "text/plain", "text/html", "--" + separadorMIME + "--"} {
		if !strings.Contains(m, parte) {
			t.Fatalf("falta %q en el mensaje", parte)
		}
	}
}

// coreCredencial es un core.credenciales en memoria con una sola fila: busca
// por TokenReset como el filtro de Beego y aplica los PUT.
func coreCredencial(t *testing.T, fila map[string]any) *ClienteUpstream {
	t.Helper()
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&fila)
			_, _ = w.Write([]byte(`{"success":true,"data":{}}`))
		case strings.HasSuffix(r.URL.Path, "/credenciales"):
			datos := []any{}
			if q := r.URL.Query().Get("query"); q == "TokenReset:"+fila["TokenReset"].(string) && fila["TokenReset"] != "" {
				datos = append(datos, fila)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": datos})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": fila})
		}
	}))
	t.Cleanup(srv.Close)
	return NuevoClienteUpstream("core", srv.URL, 5*time.Second)
}

// MID#30: el enlace sirve una sola vez, cambia la contrasena y revoca las
// sesiones abiertas; el segundo canje del mismo token falla.
func TestRestablecerPasswordConsumeElTokenUnaSolaVez(t *testing.T) {
	token := strings.Repeat("b", 64)
	fila := map[string]any{
		"Id": 7, "IdUsuarios": map[string]any{"Id": 3}, "PasswordHash": "viejo", "Activo": true,
		"TokenReset": hashTokenReset(token), "TokenExpiraEn": time.Now().Add(time.Hour).Format(time.RFC3339),
		"VersionSesion": 4,
	}
	auth := NuevoServicioAuth([]byte("secreto-de-prueba-0123456789abcdef"), time.Hour)
	cu := NuevoCuentas(coreCredencial(t, fila), auth)

	if _, err := auth.Validar(token); err == nil {
		t.Fatal("el token del enlace no debe servir como sesion")
	}
	if err := cu.RestablecerPassword(context.Background(), token, "clave1234"); err != nil {
		t.Fatalf("primer canje: %v", err)
	}
	if fila["TokenReset"] != "" || fila["VersionSesion"].(float64) != 5 {
		t.Fatalf("el canje debe borrar el token y revocar sesiones: %v", fila)
	}
	if auth.Verificar(fila["PasswordHash"].(string), "clave1234") != nil {
		t.Fatal("la contrasena nueva no quedo guardada")
	}
	if err := cu.RestablecerPassword(context.Background(), token, "otra12345"); err == nil {
		t.Fatal("el segundo canje del mismo enlace debe fallar")
	}
}
