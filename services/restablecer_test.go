package services

import (
	"context"
	"net/http"
	"strings"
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
