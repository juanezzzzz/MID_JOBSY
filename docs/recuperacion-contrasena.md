# Recuperación de contraseña (MID#30, Front#73)

## Flujo
1. `POST /api/usuarios/recuperar` con `{"email"}` → **204 siempre**, exista o no la cuenta (no permite enumerar correos).
2. Si la cuenta y su credencial están activas, el MID genera 32 bytes aleatorios (`token`), guarda **solo su SHA-256** en `core.credenciales.token_reset` con `token_expira_en = ahora + 1 h` y envía `URL_FRONT/auth/recuperar?token=<token>` por correo en segundo plano.
3. `POST /api/usuarios/restablecer` con `{"token","password"}`: busca por hash, comprueba vigencia y cuenta activa, guarda el hash bcrypt nuevo, **borra el token** y sube `version_sesion` (cierra las sesiones abiertas).

## Garantías
| Regla | Dónde |
|---|---|
| Propósito exclusivo: el token es hex aleatorio, no un JWT; `ServicioAuth.Validar` lo rechaza como sesión | `services/cuentas.go`, prueba `TestRestablecerPasswordConsumeElTokenUnaSolaVez` |
| Caducidad de 1 h | `TokenExpiraEn`; prueba `TestRestablecerPasswordRechazaTokenInvalidoOVencido` |
| Consumo único: el segundo canje falla | misma prueba de consumo |
| Máximo un correo cada 2 min por cuenta | `puedeEnviarRecuperacion` (en memoria, por proceso) |
| Fallos de entrega registrados | `slog.Error("no se pudo enviar el correo de recuperacion")` |

## Transporte
SMTP configurable por variables: `MID_SMTP_HOST`, `MID_SMTP_PUERTO` (587), `MID_SMTP_USUARIO`, `MID_SMTP_CLAVE`, `MID_SMTP_REMITENTE`, `MID_URL_FRONT`.
Sin `MID_SMTP_HOST`: en desarrollo el correo se escribe en el log del MID; en producción devuelve error (y se registra).

## Probar con un buzón de prueba
Cualquier servidor SMTP de pruebas sin TLS sirve (smtp4dev, MailHog, Mailpit):
```
docker run -p 1025:1025 -p 8025:8025 axllent/mailpit
MID_SMTP_HOST=localhost MID_SMTP_PUERTO=1025 ./mid
```
Pedir el enlace en `/auth/recuperar`, abrirlo desde Mailpit (`http://localhost:8025`), fijar la contraseña y entrar con ella. Volver a abrir el mismo enlace debe responder «El enlace no es valido o ya vencio».
