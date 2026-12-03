# Baja de cuenta (MID#62)

## Antes de confirmar
`GET /api/usuarios/baja/resumen` devuelve lo que la baja afecta (contrataciones activas, pedidos en curso, ofertas abiertas, postulaciones abiertas, saldo y plan) y los **bloqueos**. La baja se rechaza con 409 si hay:
- contrataciones activas (otra persona espera el servicio): hay que finalizarlas o cancelarlas;
- pedidos sin cerrar (`pendiente`, `pagado`, `procesando`, `enviado`): hay que recibirlos o pedir su reembolso.

## Al confirmar (`POST /api/usuarios/baja` con la contraseña)
1. Se desactivan la credencial y el usuario y se revocan sus sesiones (MID#47).
2. Sus ofertas pasan a `cerrada` (salen del buscador) y las postulaciones pendientes de otras personas a ellas se rechazan con aviso.
3. Sus postulaciones pendientes o en revisión pasan a `cancelado`.
4. Se cancela la renovación de su plan.
5. Se vacía su carrito.
6. Si tiene saldo Jobsy, se abre un caso de soporte («Devolución de saldo por baja de cuenta») para devolverlo, como prometen las Condiciones de uso.

Si un efecto falla, la cuenta queda cerrada igual y el fallo queda en el log (`baja de cuenta: efecto sin aplicar`) para completarlo a mano: el backend no tiene transacciones.

## Qué se conserva y por qué
Pedidos, pagos y transacciones (obligación contable y tributaria), contrataciones y reseñas (historial de la otra parte) y la bitácora de auditoría. No se borran filas: el `DELETE` del backend es físico y rompería las claves foráneas.

## Supresión de datos (Habeas Data, Ley 1581)
La baja **no** es la supresión. La persona pide la supresión al correo de datos de la Política de tratamiento; un administrador, dentro del plazo legal (15 días hábiles), anonimiza en `core.usuarios` nombre, apellido, correo, teléfono y foto (p. ej. `Usuario eliminado`, `eliminado-<id>@jobsy.invalid`) y conserva solo lo que la ley obliga a guardar. Esa anonimización es manual por ahora: queda como trabajo futuro automatizarla.
