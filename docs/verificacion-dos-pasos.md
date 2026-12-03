# Verificación en dos pasos (SantiagoRicaurte06/Jobsy_Front#110)

Código de 6 dígitos al correo. Requiere Jobsy_API `deploy/initdb/18_codigos_recuperacion.sql`.

**Fuente de verdad:** `core.credenciales.doble_factor`. El campo `usuarios.configuraciones.doble_factor` queda sin uso (desde Front#89 el MID ni lo guarda ni lo informa).

## Login en dos fases
1. `POST /api/usuarios/login` (y `/login/google`). Si la cuenta tiene 2FA, responde `{"desafio": "<id>"}` **sin token** y envía el código.
2. `POST /api/usuarios/login/codigo` con `{"desafio","codigo"}` devuelve `{token, user}`. El código puede ser el del correo o uno de recuperación.

| Regla | Valor |
|---|---|
| Vigencia del código | 10 min |
| Intentos por desafío | 5; al quinto fallo el desafío se invalida |
| Uso | un solo canje por desafío |
| Códigos de recuperación | 10, formato `XXXXX-XXXXX`, se muestran una sola vez y se guarda solo su SHA-256; cada uno sirve una vez |
| Límite de peticiones | el estricto de login (30/min por IP) |

## Activar y desactivar (con sesión)
- `GET /api/usuarios/doble-factor` devuelve `{activo, codigosRestantes}`.
- `POST /api/usuarios/doble-factor/activar` devuelve `{desafio}` y envía el código.
- `POST /api/usuarios/doble-factor/confirmar` con `{desafio, codigo}` devuelve `{token, user, codigosRecuperacion}`.
- `POST /api/usuarios/doble-factor/desactivar` con `{password}` devuelve `{token, user}`.

Activar y desactivar suben `version_sesion` (MID#47): se cierran las demás sesiones, y este equipo recibe un token nuevo en la respuesta.

**Límite conocido:** los desafíos viven en la memoria del proceso. Con varias réplicas del MID hay que moverlos a un almacén compartido.

Pruebas: `services/doblefactor_test.go`. Cubre activación, el login sin código sin token, el canje único, los 5 fallos, el código vencido, el código de recuperación de un solo uso y la desactivación con contraseña.
