package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"

	"api_MID/models"
)

// Verificacion en dos pasos por codigo al correo (Front#110). La fuente de
// verdad es core.credenciales.doble_factor; los codigos de recuperacion se
// guardan como SHA-256 en core.credenciales.codigos_recuperacion.
const (
	VigenciaCodigo2FA   = 10 * time.Minute
	MaxIntentosCodigo   = 5
	CodigosRecuperacion = 10
)

// desafio es un codigo pendiente. proposito: "login" o "activar".
type desafio struct {
	usuario   int
	proposito string
	hash      string
	vence     time.Time
	fallos    int
}

// shortcut: los desafios viven en memoria del proceso; con varias replicas
// del MID hay que moverlos a la base o a un cache compartido.
type desafios struct {
	mu    sync.Mutex
	items map[string]*desafio
}

func hashCodigo(v string) string {
	s := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(v))))
	return hex.EncodeToString(s[:])
}

func aleatorioHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func codigoSeisDigitos() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	return fmt.Sprintf("%06d", n.Int64())
}

// nuevoDesafio crea el desafio, envia el codigo y devuelve su id.
func (c *Cuentas) nuevoDesafio(ctx context.Context, usuario int, proposito string) (string, error) {
	if c.correo == nil {
		return "", models.Interno(errors.New("correo no configurado para el doble factor"))
	}
	para, err := c.CorreoDe(ctx, usuario)
	if err != nil {
		return "", err
	}
	codigo, id := codigoSeisDigitos(), aleatorioHex(16)
	c.dos.mu.Lock()
	if c.dos.items == nil {
		c.dos.items = map[string]*desafio{}
	}
	ahora := time.Now()
	for k, d := range c.dos.items { // limpieza perezosa de vencidos
		if ahora.After(d.vence) {
			delete(c.dos.items, k)
		}
	}
	c.dos.items[id] = &desafio{usuario: usuario, proposito: proposito, hash: hashCodigo(codigo), vence: ahora.Add(VigenciaCodigo2FA)}
	c.dos.mu.Unlock()
	texto := "Tu codigo de verificacion de Jobsy es: " + codigo + "\r\n\r\nVence en 10 minutos. Si no intentaste entrar, cambia tu contrasena."
	if err := c.correo.Enviar(para, "Tu codigo de verificacion de Jobsy", texto, ""); err != nil {
		return "", models.Upstream("correo", err)
	}
	return id, nil
}

// canjear valida el codigo del desafio. Con permitirRecuperacion acepta
// tambien un codigo de recuperacion (que se consume). Cinco fallos o el
// vencimiento invalidan el desafio.
func (c *Cuentas) canjear(ctx context.Context, id, codigo, proposito string, permitirRecuperacion bool) (int, error) {
	invalido := models.NoAutorizado("El codigo no es valido o ya vencio. Inicia sesion de nuevo.")
	c.dos.mu.Lock()
	d := c.dos.items[id]
	if d == nil || d.proposito != proposito || time.Now().After(d.vence) {
		delete(c.dos.items, id)
		c.dos.mu.Unlock()
		return 0, invalido
	}
	if subtle.ConstantTimeCompare([]byte(d.hash), []byte(hashCodigo(codigo))) == 1 {
		delete(c.dos.items, id)
		c.dos.mu.Unlock()
		return d.usuario, nil
	}
	usuario := d.usuario
	c.dos.mu.Unlock()

	if permitirRecuperacion && c.consumirRecuperacion(ctx, usuario, codigo) {
		c.dos.mu.Lock()
		delete(c.dos.items, id)
		c.dos.mu.Unlock()
		return usuario, nil
	}
	c.dos.mu.Lock()
	defer c.dos.mu.Unlock()
	if d := c.dos.items[id]; d != nil {
		d.fallos++
		if d.fallos >= MaxIntentosCodigo {
			delete(c.dos.items, id)
			return 0, invalido
		}
		return 0, models.Validacion(fmt.Sprintf("Codigo incorrecto. Te quedan %d intentos.", MaxIntentosCodigo-d.fallos)).ConCampo("codigo", "Incorrecto.")
	}
	return 0, invalido
}

// consumirRecuperacion borra el codigo de recuperacion si existe.
func (c *Cuentas) consumirRecuperacion(ctx context.Context, usuario int, codigo string) bool {
	cred, err := c.credencialDe(ctx, usuario)
	if err != nil || cred == nil || cred.CodigosRecuperacion == "" {
		return false
	}
	h := hashCodigo(strings.ReplaceAll(codigo, "-", ""))
	quedan := []string{}
	encontrado := false
	for _, v := range strings.Split(cred.CodigosRecuperacion, ",") {
		if !encontrado && v == h {
			encontrado = true
			continue
		}
		quedan = append(quedan, v)
	}
	if !encontrado {
		return false
	}
	return c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), map[string]any{"CodigosRecuperacion": strings.Join(quedan, ",")}) == nil
}

// sesionODesafio emite el token, o un desafio si la cuenta tiene el doble
// factor activo. Lo usan el login con contrasena y con Google.
func (c *Cuentas) sesionODesafio(ctx context.Context, u models.Usuario, cred *filaCredencial) (*models.RespuestaLogin, error) {
	if cred.DobleFactor {
		id, err := c.nuevoDesafio(ctx, cred.IdUsuarios.Id, "login")
		if err != nil {
			return nil, err
		}
		return &models.RespuestaLogin{Desafio: id}, nil
	}
	token, _, err := c.auth.Emitir(u, cred.VersionSesion)
	if err != nil {
		return nil, err
	}
	return &models.RespuestaLogin{Token: token, Usuario: u}, nil
}

// LoginCodigo completa el login en dos fases con el codigo del correo o uno
// de recuperacion.
func (c *Cuentas) LoginCodigo(ctx context.Context, idDesafio, codigo string) (*models.RespuestaLogin, error) {
	id, err := c.canjear(ctx, idDesafio, codigo, "login", true)
	if err != nil {
		return nil, err
	}
	return c.emitirPara(ctx, id)
}

func (c *Cuentas) emitirPara(ctx context.Context, id int) (*models.RespuestaLogin, error) {
	usuario, err := c.porID(ctx, id)
	if err != nil {
		return nil, err
	}
	cred, err := c.credencialDe(ctx, id)
	if err != nil {
		return nil, err
	}
	if cred == nil || !cred.Activo || cred.Bloqueado || !usuario.Activo {
		return nil, models.NoAutorizado("Tu cuenta no puede iniciar sesion. Contacta a soporte.")
	}
	u := c.aDominio(*usuario)
	u.Verificado = c.perfil.Verificado(ctx, id)
	token, _, err := c.auth.Emitir(u, cred.VersionSesion)
	if err != nil {
		return nil, err
	}
	return &models.RespuestaLogin{Token: token, Usuario: u}, nil
}

// EstadoDobleFactor dice si esta activo y cuantos codigos de recuperacion quedan.
func (c *Cuentas) EstadoDobleFactor(ctx context.Context, idUsuario string) (*models.EstadoDobleFactor, error) {
	cred, err := c.credencialPropia(ctx, idUsuario)
	if err != nil {
		return nil, err
	}
	n := 0
	if cred.CodigosRecuperacion != "" {
		n = len(strings.Split(cred.CodigosRecuperacion, ","))
	}
	return &models.EstadoDobleFactor{Activo: cred.DobleFactor, CodigosRestantes: n}, nil
}

// SolicitarActivacion envia un codigo para confirmar la activacion.
func (c *Cuentas) SolicitarActivacion(ctx context.Context, idUsuario string) (string, error) {
	cred, err := c.credencialPropia(ctx, idUsuario)
	if err != nil {
		return "", err
	}
	if cred.DobleFactor {
		return "", models.Conflicto("La verificacion en dos pasos ya esta activa.")
	}
	return c.nuevoDesafio(ctx, cred.IdUsuarios.Id, "activar")
}

// ConfirmarActivacion activa el doble factor, genera los codigos de
// recuperacion (se muestran una sola vez), revoca las demas sesiones y
// devuelve un token nuevo para este equipo.
func (c *Cuentas) ConfirmarActivacion(ctx context.Context, idUsuario, idDesafio, codigo string) (*models.ActivacionDobleFactor, error) {
	cred, err := c.credencialPropia(ctx, idUsuario)
	if err != nil {
		return nil, err
	}
	usuario, err := c.canjear(ctx, idDesafio, codigo, "activar", false)
	if err != nil {
		return nil, err
	}
	if usuario != cred.IdUsuarios.Id {
		return nil, models.Prohibido("Ese codigo no es de tu cuenta.")
	}
	codigos, hashes := make([]string, CodigosRecuperacion), make([]string, CodigosRecuperacion)
	for i := range codigos {
		v := strings.ToUpper(aleatorioHex(5))
		codigos[i], hashes[i] = v[:5]+"-"+v[5:], hashCodigo(v)
	}
	if err := c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), revocando(cred, map[string]any{
		"DobleFactor": true, "CodigosRecuperacion": strings.Join(hashes, ","),
	})); err != nil {
		return nil, err
	}
	c.olvidarSesion(usuario)
	res, err := c.emitirPara(ctx, usuario)
	if err != nil {
		return nil, err
	}
	return &models.ActivacionDobleFactor{RespuestaLogin: *res, Codigos: codigos}, nil
}

// Desactivar exige la contrasena, borra los codigos y revoca las sesiones.
func (c *Cuentas) DesactivarDobleFactor(ctx context.Context, idUsuario, password string) (*models.RespuestaLogin, error) {
	cred, err := c.credencialPropia(ctx, idUsuario)
	if err != nil {
		return nil, err
	}
	if err := c.auth.Verificar(cred.PasswordHash, password); err != nil {
		return nil, models.Validacion("La contrasena no es correcta.").ConCampo("password", "No coincide.")
	}
	if err := c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), revocando(cred, map[string]any{
		"DobleFactor": false, "CodigosRecuperacion": "",
	})); err != nil {
		return nil, err
	}
	c.olvidarSesion(cred.IdUsuarios.Id)
	return c.emitirPara(ctx, cred.IdUsuarios.Id)
}

func (c *Cuentas) credencialPropia(ctx context.Context, idUsuario string) (*filaCredencial, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	cred, err := c.credencialDe(ctx, id)
	if err != nil {
		return nil, err
	}
	if cred == nil || !cred.Activo {
		return nil, models.NoEncontrado("esa cuenta")
	}
	if cred.IdUsuarios == nil {
		cred.IdUsuarios = &struct {
			Id int `json:"Id"`
		}{id}
	}
	return cred, nil
}
