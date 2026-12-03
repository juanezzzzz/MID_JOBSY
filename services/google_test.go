package services

import (
	"strings"
	"time"

	"api_MID/models"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Un token con otra audiencia o sin correo verificado no debe dar sesion.
func TestLoginGoogleRechazaTokenAjeno(t *testing.T) {
	casos := map[string]string{
		"otra audiencia":       `{"aud":"otra-app","iss":"accounts.google.com","email":"a@b.co","email_verified":"true"}`,
		"correo sin verificar": `{"aud":"mi-app","iss":"accounts.google.com","email":"a@b.co","email_verified":"false"}`,
		"emisor falso":         `{"aud":"mi-app","iss":"evil.com","email":"a@b.co","email_verified":"true"}`,
	}
	for nombre, cuerpo := range casos {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(cuerpo)) }))
		urlTokenInfo = srv.URL
		_, _, err := (&Cuentas{}).LoginGoogle(context.Background(), "mi-app", "tok")
		srv.Close()
		if err == nil {
			t.Errorf("%s: se acepto un token invalido", nombre)
		}
	}
	if _, _, err := (&Cuentas{}).LoginGoogle(context.Background(), "", "tok"); err == nil {
		t.Error("sin client id configurado no debe permitir el login")
	}
}

func tokenInfoValido(t *testing.T, email string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"aud":"mi-app","iss":"accounts.google.com","email":"` + email + `","email_verified":"true","given_name":"Ana","family_name":"Rojas"}`))
	}))
	t.Cleanup(func() { srv.Close(); urlTokenInfo = "https://oauth2.googleapis.com/tokeninfo" })
	urlTokenInfo = srv.URL
}

// MID#31: un correo de Google sin cuenta no recibe sesion sino un token de
// alta con la identidad verificada, que no sirve como sesion.
func TestLoginGoogleConCorreoNuevoDevuelveRegistro(t *testing.T) {
	tokenInfoValido(t, "nueva@gmail.com")
	auth := NuevoServicioAuth([]byte("secreto-de-prueba-0123456789abcdef"), time.Hour)
	cu := NuevoCuentas(servidorQueResponde(t, http.StatusOK, `{"success":true,"data":[]}`), auth)

	res, reg, err := cu.LoginGoogle(context.Background(), "mi-app", "tok")
	if err != nil || res != nil || reg == nil {
		t.Fatalf("esperaba registro pendiente sin sesion: res=%v reg=%v err=%v", res, reg, err)
	}
	if reg.Email != "nueva@gmail.com" || reg.Nombre != "Ana" || reg.Apellido != "Rojas" {
		t.Fatalf("identidad incompleta: %+v", reg)
	}
	if _, err := auth.Validar(reg.Token); err == nil {
		t.Fatal("el token de alta no debe servir como sesion")
	}
	if cl, err := auth.ValidarRegistroGoogle(reg.Token); err != nil || cl.Email != "nueva@gmail.com" {
		t.Fatalf("el token de alta debe validar: %v %v", cl, err)
	}
}

// El alta toma el correo del token (no el de la peticion) y repetirla no
// duplica la cuenta: da conflicto por correo ya registrado.
func TestRegistrarConGoogleUsaElCorreoDelTokenYNoDuplica(t *testing.T) {
	auth := NuevoServicioAuth([]byte("secreto-de-prueba-0123456789abcdef"), time.Hour)
	var consultado string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		consultado += r.URL.Query().Get("query")
		_, _ = w.Write([]byte(`{"success":true,"data":[{"Id":9,"Correo":"nueva@gmail.com","Activo":true}]}`))
	}))
	defer srv.Close()
	cu := NuevoCuentas(NuevoClienteUpstream("core", srv.URL, 5*time.Second), auth)
	tok, _ := auth.EmitirRegistroGoogle("nueva@gmail.com", "Ana", "Rojas")

	_, err := cu.RegistrarConGoogle(context.Background(), models.PeticionRegistro{
		Nombre: "Ana", Apellido: "Rojas", Email: "otra@x.co", Rol: models.RolEmpleado, CredencialGoogle: tok,
	})
	if e, ok := err.(*models.Error); !ok || e.Status != http.StatusConflict {
		t.Fatalf("una segunda alta debe dar 409, got %v", err)
	}
	if !strings.Contains(consultado, "nueva@gmail.com") || strings.Contains(consultado, "otra@x.co") {
		t.Fatalf("el alta debe usar el correo del token, consulto %q", consultado)
	}

	if _, err := cu.RegistrarConGoogle(context.Background(), models.PeticionRegistro{CredencialGoogle: "basura"}); err == nil {
		t.Fatal("un token de alta invalido debe rechazarse")
	}
}
