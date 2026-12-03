# Planes en modo demo (MID#33)

No hay pasarela real para planes: **el cobro es ficticio y siempre se aprueba**. Las respuestas de `GET /api/suscripciones/mi-suscripcion` y `POST /api/suscripciones/suscribir` incluyen `demo: true` y `autoRenovar` para que el Front lo muestre (Front#75).

## Vigencia (se evalúa al leer)
`Mia` ya no se fía solo de `Activo`. Si `FinEn` ya pasó:
- con `AutoRenovar`: renovación demo, `FinEn` avanza de mes en mes hasta quedar en el futuro y se guarda;
- sin `AutoRenovar`: estado `expirada`, `Activo=false`, y el usuario queda sin plan.

Perfil, cobro y cambio de plan leen todos de `Mia`, así que muestran el mismo estado.

## Alta y cambio de plan
1. Si no se puede leer el plan vigente, error (no se arriesga a crear un segundo activo).
2. Mismo plan que el vigente: se devuelve el vigente (reintento o doble clic, sin duplicar).
3. Se crea la suscripción nueva. Si falla, el plan anterior queda intacto.
4. Se cierra la anterior (`cancelada`). Si falla, se deshace la nueva y se responde error: el usuario conserva su plan anterior y puede reintentar.

Pruebas: `services/suscripciones_test.go` (vencido, renovación, fallo y reintento, doble clic).
