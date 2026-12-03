package services

import (
	"context"
	"strconv"
	"sync"
	"time"

	"api_MID/models"
)

// ventanaSesion es cuanto se recuerda el estado de una credencial antes de
// volver a leerlo: como mucho una lectura por usuario en ese lapso.
const ventanaSesion = 30 * time.Second

type estadoSesion struct {
	version int
	valida  bool
	leido   time.Time
}

// sesiones guarda en memoria el estado de las credenciales ya consultadas.
//
// shortcut: cache por proceso; con varias instancias del MID, una revocacion
// tarda hasta ventanaSesion en llegar a las demas.
type sesiones struct {
	mu     sync.Mutex
	estado map[int]estadoSesion
}

// SesionVigente rechaza el token si la credencial se desactivo, se bloqueo o
// subio su version de sesion despues de emitirlo.
func (c *Cuentas) SesionVigente(ctx context.Context, cl *Claims) error {
	id, err := strconv.Atoi(cl.UsuarioID)
	if err != nil {
		return models.NoAutorizado("Token invalido.")
	}
	c.ses.mu.Lock()
	e, ok := c.ses.estado[id]
	c.ses.mu.Unlock()
	if !ok || time.Since(e.leido) > ventanaSesion {
		cred, err := c.credencialDe(ctx, id)
		if err != nil {
			return err
		}
		e = estadoSesion{leido: time.Now()}
		if cred != nil {
			e.version, e.valida = cred.VersionSesion, cred.Activo && !cred.Bloqueado
		}
		c.ses.mu.Lock()
		c.ses.estado[id] = e
		c.ses.mu.Unlock()
	}
	if !e.valida || e.version != cl.Ver {
		return models.NoAutorizado("Tu sesion ya no es valida. Inicia sesion de nuevo.")
	}
	return nil
}

// olvidarSesion obliga a releer la credencial en la siguiente peticion.
func (c *Cuentas) olvidarSesion(idUsuario int) {
	c.ses.mu.Lock()
	delete(c.ses.estado, idUsuario)
	c.ses.mu.Unlock()
}

// revocando agrega a los cambios de una credencial la subida de su version
// de sesion, que deja sin validez todos los tokens emitidos antes.
func revocando(cred *filaCredencial, cambios map[string]any) map[string]any {
	cambios["VersionSesion"] = cred.VersionSesion + 1
	return cambios
}

// CerrarSesion revoca todos los tokens del usuario (cierre en todos los equipos).
func (c *Cuentas) CerrarSesion(ctx context.Context, idUsuario string) error {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return err
	}
	cred, err := c.credencialDe(ctx, id)
	if err != nil || cred == nil {
		return err
	}
	defer c.olvidarSesion(id)
	return c.core.Fijar(ctx, "credenciales/"+strconv.Itoa(cred.Id), revocando(cred, map[string]any{}))
}
