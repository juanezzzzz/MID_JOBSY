package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"api_MID/models"
)

// urlTokenInfo es el endpoint de Google que valida un ID token y devuelve sus
// claims. Variable para poder apuntarlo a un servidor falso en pruebas.
var urlTokenInfo = "https://oauth2.googleapis.com/tokeninfo"

// LoginGoogle entra con el ID token que entrega Google Identity Services.
//
// Vinculacion: una cuenta Jobsy activa con el mismo correo (que Google ya
// verifico) entra directamente, sin importar como se creo. Si el correo no
// tiene cuenta, no hay sesion: se devuelve un RegistroGoogle para que el
// asistente pida rol, documento y ubicacion, que Google no da (MID#31).
func (c *Cuentas) LoginGoogle(ctx context.Context, clientID, credencial string) (*models.RespuestaLogin, *models.RegistroGoogle, error) {
	if clientID == "" {
		return nil, nil, models.NoImplementado("El inicio de sesion con Google no esta configurado.")
	}
	if strings.TrimSpace(credencial) == "" {
		return nil, nil, models.Validacion("Falta la credencial de Google.").ConCampo("credencial", "Obligatoria.")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, urlTokenInfo+"?id_token="+url.QueryEscape(credencial), nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, models.Upstream("google", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, models.NoAutorizado("Google no valido la sesion. Intentalo de nuevo.")
	}
	var claims struct {
		Aud           string `json:"aud"`
		Iss           string `json:"iss"`
		Email         string `json:"email"`
		EmailVerified string `json:"email_verified"`
		Nombre        string `json:"given_name"`
		Apellido      string `json:"family_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&claims); err != nil {
		return nil, nil, models.Upstream("google", fmt.Errorf("tokeninfo ilegible: %w", err))
	}
	// El token debe ser para esta app y de un correo que Google comprobo.
	if claims.Aud != clientID || (claims.Iss != "accounts.google.com" && claims.Iss != "https://accounts.google.com") || claims.EmailVerified != "true" {
		return nil, nil, models.NoAutorizado("La sesion de Google no es valida para Jobsy.")
	}

	usuario, err := c.porCorreo(ctx, claims.Email)
	if err != nil {
		return nil, nil, err
	}
	if usuario == nil {
		token, err := c.auth.EmitirRegistroGoogle(claims.Email, claims.Nombre, claims.Apellido)
		if err != nil {
			return nil, nil, err
		}
		return nil, &models.RegistroGoogle{
			Token: token, Email: claims.Email, Nombre: claims.Nombre, Apellido: claims.Apellido,
		}, nil
	}
	// Una cuenta dada de baja conserva el correo: no se puede volver a crear.
	if !usuario.Activo {
		return nil, nil, models.NoAutorizado("Tu cuenta no puede iniciar sesion. Contacta a soporte.")
	}
	cred, err := c.credencialDe(ctx, usuario.Id)
	if err != nil {
		return nil, nil, err
	}
	if cred == nil || !cred.Activo || cred.Bloqueado {
		return nil, nil, models.NoAutorizado("Tu cuenta no puede iniciar sesion. Contacta a soporte.")
	}
	u := c.aDominio(*usuario)
	if cred.IdUsuarios == nil {
		cred.IdUsuarios = &struct {
			Id int `json:"Id"`
		}{usuario.Id}
	}
	// Con doble factor activo Google no basta: tambien pide el codigo.
	res, err := c.sesionODesafio(ctx, u, cred)
	return res, nil, err
}

// RegistrarConGoogle crea la cuenta con la identidad que firmo LoginGoogle y
// abre la sesion. El correo sale del token, no de la peticion: no se puede
// crear una cuenta con un correo que Google no verifico. La contrasena es
// aleatoria; quien quiera entrar tambien con correo y contrasena la fija con
// "Olvide mi contrasena". Repetir el alta da 409 (correo ya registrado).
func (c *Cuentas) RegistrarConGoogle(ctx context.Context, p models.PeticionRegistro) (*models.RespuestaLogin, error) {
	cl, err := c.auth.ValidarRegistroGoogle(p.CredencialGoogle)
	if err != nil {
		return nil, err
	}
	p.Email = cl.Email
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return nil, models.Interno(err)
	}
	p.Password = "Gg1" + hex.EncodeToString(b) // letras y numeros, como pide ValidarPassword
	u, err := c.Registrar(ctx, p)
	if err != nil {
		return nil, err
	}
	id, err := IDNumerico(u.ID)
	if err != nil {
		return nil, err
	}
	cred, err := c.credencialDe(ctx, id)
	if err != nil {
		return nil, err
	}
	version := 0
	if cred != nil {
		version = cred.VersionSesion
	}
	token, _, err := c.auth.Emitir(*u, version)
	if err != nil {
		return nil, err
	}
	return &models.RespuestaLogin{Token: token, Usuario: *u}, nil
}
