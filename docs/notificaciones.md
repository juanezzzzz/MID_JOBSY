# Notificaciones: matriz y preferencias (MID#61)

## Matriz aprobada
| Evento (`services.Ev*`) | Destinatario | Tipo de catálogo | Preferencia que lo controla |
|---|---|---|---|
| Nueva postulación | empleador | postulacion | `notifPostulaciones` |
| Cambio de estado de postulación | empleado | postulacion | `notifPostulaciones` |
| Postulación retirada | empleador | postulacion | `notifPostulaciones` |
| Oferta cubierta | otras candidatas | postulacion | `notifPostulaciones` |
| Contratación (oferta o directa) | empleado | postulacion | `notifPostulaciones` |
| Contratación finalizada | empleado | postulacion | `notifPostulaciones` |
| Contratación cancelada | la otra parte | postulacion | `notifPostulaciones` |
| Reseña recibida | valorado | mensaje | `notifMensajes` |
| Respuesta o cambio de estado de reporte | quien reportó | mensaje | `notifMensajes` |
| Pedido: envío, cancelación, devolución, reembolso | comprador | pago | transaccional |
| Pago PSE aprobado o rechazado (pedido o recarga) | quien paga | pago | transaccional |
| Documento verificado o rechazado | titular | sistema | transaccional |
| Plan activado | usuario | pago | transaccional |

**Canales:**
- `notifPlataforma` apaga la campana para todo lo que no es transaccional. Los transaccionales (dinero, cuenta, verificación) siempre llegan a la campana.
- `notifCorreo` envía además una copia por correo (`services/correo.go`, en segundo plano). Los fallos de envío se registran.
- Si no se pueden leer las preferencias, el aviso va solo a la campana.

**Decisiones:**
- Administradores: se mantiene la campana de contadores (reportes abiertos y stock crítico); no hay bandeja propia.
- `notifNuevasOfertas` y `notifActualizaciones` no tienen eventos todavía: no hay motor de coincidencias ni promociones.
- Sin deduplicación ni caducidad: cada evento ocurre una vez por acción del usuario.

## API
- `GET /api/usuarios/notificaciones?desde=0&limite=50` (paginado, máximo 100).
- `POST /api/usuarios/notificaciones/leidas` → `{"marcadas": n}`.
- `POST /api/usuarios/notificaciones/:id/leida` (una notificación ajena da 403).

Pruebas: `services/notificaciones_test.go` (matriz, preferencia, destinatario por evento, marcar todas, ajena).
