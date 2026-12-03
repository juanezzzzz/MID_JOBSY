package test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"api_MID/controllers"
	"api_MID/models"
	"api_MID/services"
)

// coreFalso simula Core_api con la credencial y el usuario 7 en memoria.
func coreFalso(t *testing.T) (*services.ClienteUpstream, map[string]any) {
	t.Helper()
	hash, _ := bcrypt.GenerateFromPassword([]byte("Jobsy2026"), 4)
	var mu sync.Mutex
	cred := map[string]any{"Id": 1, "IdUsuarios": map[string]any{"Id": 7}, "PasswordHash": string(hash),
		"Activo": true, "Bloqueado": false, "VersionSesion": 0}
	usuario := map[string]any{"Id": 7, "Activo": true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		fila := cred
		if strings.Contains(r.URL.Path, "/usuarios/") {
			fila = usuario
		}
		if r.Method == http.MethodPut {
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &fila)
		}
		var data any = fila
		if r.URL.Path == "/v1/credenciales" {
			data = []any{fila}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "status": 200, "data": data})
	}))
	t.Cleanup(srv.Close)
	return services.NuevoClienteUpstream("core", srv.URL, 5*time.Second), cred
}

// Tras cerrar sesion, cambiar la contrasena, dar de baja o bloquear, el token
// anterior recibe 401. GET /api/tienda/saldo con la tienda caida responde 502:
// cualquier cosa distinta de 401 significa que el token paso la autenticacion.
func TestRevocacionDeSesiones(t *testing.T) {
	anterior := *base
	t.Cleanup(func() { controllers.Configurar(&anterior) })

	casos := []struct {
		nombre string
		accion func(tk string, cred map[string]any) int
	}{
		{"cierre de sesion", func(tk string, _ map[string]any) int {
			return pedir(t, "POST", "/api/usuarios/logout", "", bearer(tk)).Code
		}},
		{"cambio de contrasena", func(tk string, _ map[string]any) int {
			return pedir(t, "PUT", "/api/usuarios/password", `{"passwordActual":"Jobsy2026","passwordNueva":"Nueva2026x"}`, bearer(tk)).Code
		}},
		{"baja", func(tk string, _ map[string]any) int {
			return pedir(t, "POST", "/api/usuarios/baja", `{"password":"Jobsy2026"}`, bearer(tk)).Code
		}},
		{"bloqueo", func(_ string, cred map[string]any) int {
			cred["Bloqueado"] = true // lo hace un administrador desde la base
			return http.StatusNoContent
		}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			core, cred := coreFalso(t)
			nuevo := anterior
			a := services.NuevoServicioAuth(anterior.Cfg.JWTSecreto, anterior.Cfg.JWTDuracion)
			nuevo.Auth, nuevo.Cuentas = a, services.NuevoCuentas(core, a)
			controllers.Configurar(&nuevo)

			tk, _, _ := a.Emitir(models.Usuario{ID: "7", Email: "prueba@jobsy.co", Rol: models.RolEmpleado}, 0)
			if w := pedir(t, "GET", "/api/tienda/saldo", "", bearer(tk)); w.Code == http.StatusUnauthorized {
				t.Fatalf("token recien emitido rechazado: %s", w.Body)
			}
			if st := c.accion(tk, cred); st != http.StatusNoContent {
				t.Fatalf("la accion respondio %d", st)
			}
			if c.nombre == "bloqueo" {
				// El bloqueo lo escribe otro proceso: se nota al vencer la cache.
				nuevo.Cuentas = services.NuevoCuentas(core, a)
				controllers.Configurar(&nuevo)
			}
			if w := pedir(t, "GET", "/api/tienda/saldo", "", bearer(tk)); w.Code != http.StatusUnauthorized {
				t.Fatalf("el token anterior sigue valido: %d %s", w.Code, w.Body)
			}
			if c.nombre != "baja" && c.nombre != "bloqueo" {
				v := int(cred["VersionSesion"].(float64))
				tk2, _, _ := a.Emitir(models.Usuario{ID: "7", Email: "prueba@jobsy.co", Rol: models.RolEmpleado}, v)
				if w := pedir(t, "GET", "/api/tienda/saldo", "", bearer(tk2)); w.Code == http.StatusUnauthorized {
					t.Fatalf("un login nuevo deberia funcionar: %s", w.Body)
				}
			}
		})
	}
}

func bearer(tk string) map[string]string { return map[string]string{"Authorization": "Bearer " + tk} }
