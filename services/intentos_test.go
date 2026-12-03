package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"api_MID/models"
)

// Cinco fallos seguidos bloquean el correo aunque luego llegue la contrasena
// buena; un correo inexistente recibe el mismo trato.
func TestLoginBloqueaTrasCincoFallos(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("Jobsy2026"), 4)
	escrituras := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data any
		switch {
		case r.Method == http.MethodPut:
			escrituras++
		case r.URL.Path == "/v1/usuarios":
			if r.URL.Query().Get("query") == "Correo:ana@jobsy.co" {
				data = []any{map[string]any{"Id": 7, "Correo": "ana@jobsy.co", "Activo": true, "IdRolesUsuarios": map[string]any{"Id": 1, "Nombre": "empleado"}}}
			} else {
				data = []any{}
			}
		case r.URL.Path == "/v1/credenciales":
			data = []any{map[string]any{"Id": 1, "IdUsuarios": map[string]any{"Id": 7}, "PasswordHash": string(hash), "Activo": true}}
		default:
			data = map[string]any{"Id": 1, "Activo": true}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
	}))
	defer srv.Close()
	a := NuevoServicioAuth([]byte("01234567890123456789012345678901"), time.Hour)
	c := NuevoCuentas(NuevoClienteUpstream("core", srv.URL, 5*time.Second), a)
	ctx := context.Background()

	for _, correo := range []string{"ana@jobsy.co", "nadie@jobsy.co"} {
		for i := 0; i < MaxIntentosLogin; i++ {
			_, err := c.Login(ctx, models.PeticionLogin{Usuario: correo, Password: "Mala12345"})
			if e, ok := err.(*models.Error); !ok || e.Status != http.StatusUnauthorized {
				t.Fatalf("%s intento %d: esperaba 401, fue %v", correo, i+1, err)
			}
		}
		_, err := c.Login(ctx, models.PeticionLogin{Usuario: correo, Password: "Jobsy2026"})
		if e, ok := err.(*models.Error); !ok || e.Status != http.StatusTooManyRequests {
			t.Fatalf("%s: tras %d fallos esperaba 429, fue %v", correo, MaxIntentosLogin, err)
		}
	}
	if escrituras < MaxIntentosLogin {
		t.Fatalf("intentos_fallidos no se anoto en la base (%d escrituras)", escrituras)
	}
	// Otro correo no se ve afectado y un acierto reinicia la cuenta.
	c.intentos.acierto("ana@jobsy.co")
	if _, err := c.Login(ctx, models.PeticionLogin{Usuario: "ana@jobsy.co", Password: "Jobsy2026"}); err != nil {
		t.Fatalf("tras vencer el bloqueo el login correcto deberia entrar: %v", err)
	}
}
