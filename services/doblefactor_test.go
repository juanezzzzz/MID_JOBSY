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

	"api_MID/models"
)

// core2FA sirve un usuario (id 3) y su credencial, y aplica los PUT.
func core2FA(t *testing.T, cred map[string]any) *Cuentas {
	t.Helper()
	var mu sync.Mutex
	usuario := map[string]any{"Id": 3, "Nombre": "Ana", "Correo": "ana@x.co", "Activo": true, "IdRolesUsuarios": map[string]any{"Id": 1, "Nombre": "empleado"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var data any = cred
		switch {
		case r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&cred)
		case strings.HasSuffix(r.URL.Path, "/usuarios"):
			data = []any{usuario}
		case strings.HasSuffix(r.URL.Path, "/credenciales"):
			data = []any{cred}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data})
	}))
	t.Cleanup(srv.Close)
	auth := NuevoServicioAuth([]byte("secreto-de-prueba-0123456789abcdef"), time.Hour)
	hash, _ := auth.Hash("clave1234")
	cred["PasswordHash"] = hash
	cu := NuevoCuentas(NuevoClienteUpstream("core", srv.URL, 5*time.Second), auth)
	return cu.ConCorreo(NuevoCorreo(&Config{}), "http://front")
}

// fijarCodigo reemplaza el codigo enviado por uno conocido.
func fijarCodigo(cu *Cuentas, id, codigo string) {
	cu.dos.mu.Lock()
	cu.dos.items[id].hash = hashCodigo(codigo)
	cu.dos.mu.Unlock()
}

func credBase() map[string]any {
	return map[string]any{"Id": 7, "IdUsuarios": map[string]any{"Id": 3}, "Activo": true, "VersionSesion": 1}
}

// Criterios de Front#110: sin codigo no hay token; el codigo vencido y el
// quinto fallo invalidan el desafio; un codigo de recuperacion sirve una vez.
func TestLoginEnDosFases(t *testing.T) {
	ctx := context.Background()
	cred := credBase()
	cu := core2FA(t, cred)

	// Activacion: confirma con codigo, entrega codigos y revoca sesiones.
	d, err := cu.SolicitarActivacion(ctx, "3")
	if err != nil {
		t.Fatal(err)
	}
	fijarCodigo(cu, d, "111111")
	act, err := cu.ConfirmarActivacion(ctx, "3", d, "111111")
	if err != nil || len(act.Codigos) != CodigosRecuperacion || act.Token == "" {
		t.Fatalf("activacion: %+v %v", act, err)
	}
	if cred["DobleFactor"] != true || cred["VersionSesion"].(float64) != 2 {
		t.Fatalf("debe activar y revocar: %v", cred)
	}

	// Login sin codigo: desafio, no token.
	res, err := cu.Login(ctx, loginAna())
	if err != nil || res.Token != "" || res.Desafio == "" {
		t.Fatalf("con 2FA el login no emite token: %+v %v", res, err)
	}
	fijarCodigo(cu, res.Desafio, "222222")
	if r, err := cu.LoginCodigo(ctx, res.Desafio, "222222"); err != nil || r.Token == "" {
		t.Fatalf("codigo correcto: %+v %v", r, err)
	}
	if _, err := cu.LoginCodigo(ctx, res.Desafio, "222222"); err == nil {
		t.Fatal("un desafio se canjea una sola vez")
	}

	// Cinco fallos invalidan el desafio, aunque luego llegue el bueno.
	res, _ = cu.Login(ctx, loginAna())
	fijarCodigo(cu, res.Desafio, "333333")
	for i := 0; i < MaxIntentosCodigo; i++ {
		if _, err := cu.LoginCodigo(ctx, res.Desafio, "000000"); err == nil {
			t.Fatal("codigo incorrecto aceptado")
		}
	}
	if _, err := cu.LoginCodigo(ctx, res.Desafio, "333333"); err == nil {
		t.Fatal("tras 5 fallos el desafio queda invalido")
	}

	// Vencido.
	res, _ = cu.Login(ctx, loginAna())
	fijarCodigo(cu, res.Desafio, "444444")
	cu.dos.items[res.Desafio].vence = time.Now().Add(-time.Second)
	if _, err := cu.LoginCodigo(ctx, res.Desafio, "444444"); err == nil {
		t.Fatal("el codigo vencido se rechaza")
	}

	// Recuperacion: una sola vez.
	res, _ = cu.Login(ctx, loginAna())
	if r, err := cu.LoginCodigo(ctx, res.Desafio, act.Codigos[0]); err != nil || r.Token == "" {
		t.Fatalf("codigo de recuperacion: %v", err)
	}
	res, _ = cu.Login(ctx, loginAna())
	if _, err := cu.LoginCodigo(ctx, res.Desafio, act.Codigos[0]); err == nil {
		t.Fatal("el codigo de recuperacion sirve una sola vez")
	}
	if e, _ := cu.EstadoDobleFactor(ctx, "3"); !e.Activo || e.CodigosRestantes != CodigosRecuperacion-1 {
		t.Fatalf("estado: %+v", e)
	}

	// Desactivar exige la contrasena.
	if _, err := cu.DesactivarDobleFactor(ctx, "3", "mala"); err == nil {
		t.Fatal("desactivar sin la contrasena correcta debe fallar")
	}
	if _, err := cu.DesactivarDobleFactor(ctx, "3", "clave1234"); err != nil || cred["DobleFactor"] != false {
		t.Fatalf("desactivar: %v %v", err, cred)
	}
	if r, err := cu.Login(ctx, loginAna()); err != nil || r.Token == "" {
		t.Fatalf("sin 2FA vuelve a emitir token: %+v %v", r, err)
	}
}

func loginAna() models.PeticionLogin {
	return models.PeticionLogin{Usuario: "ana@x.co", Password: "clave1234"}
}
