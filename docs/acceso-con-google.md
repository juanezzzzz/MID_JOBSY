# Acceso y alta con Google (MID#31, Front#74)

## `POST /api/usuarios/login/google` con `{"credencial"}`
El MID valida el ID token con `oauth2.googleapis.com/tokeninfo`: audiencia = `MID_GOOGLE_CLIENT_ID`, emisor de Google y `email_verified=true`.

| Caso | Respuesta |
|---|---|
| Cuenta activa con ese correo | `200 {token, user}`: sesión normal |
| Correo sin cuenta | `200 {registroGoogle: {token, email, nombre, apellido}}`: **sin sesión** |
| Cuenta dada de baja o credencial bloqueada | `401` |

**Vinculación de cuentas existentes:** el correo verificado por Google es la clave; una cuenta creada con contraseña entra con Google sin pasos extra. No se guarda el `sub` de Google.

## Alta: `POST /api/usuarios/registro` con `credencialGoogle`
- `registroGoogle.token` es un JWT HS256 con emisor `jobsy-mid-registro-google` y vigencia de 30 min. No sirve como sesión: `Validar` exige el emisor `jobsy-mid`.
- El correo de la cuenta sale del token y se ignora el de la petición. La contraseña es aleatoria; si el usuario quiere entrar también con contraseña, la fija con «Olvidé mi contraseña».
- Se aplican las mismas reglas que al registro normal: casillas legales, nombre, documento único y rol (no admin).
- Responde `201 {token, user}` con la sesión abierta.
- Repetir el alta con el mismo correo da `409` (no se duplica).

Pruebas: `services/google_test.go`.
