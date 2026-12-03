# Estados de los reportes de soporte (MID#64)

Requiere la migración de Jobsy_API `deploy/initdb/17_reportes_estado_historial.sql` (estado `resuelto`, `soporte.reportes.id_asignado` y `soporte.reporte_historial`).

## Máquina de estados (soporte)
```
abierto → en_revision → respondido → resuelto → cerrado
```
| Desde \ hacia | abierto | en_revision | resuelto | cerrado |
|---|---|---|---|---|
| abierto | — | sí | con motivo | con motivo |
| en_revision | con motivo | — | con motivo | con motivo |
| respondido | con motivo | sí | sí | sí |
| resuelto | con motivo | — | — | sí |
| cerrado | con motivo | — | — | — |

- Para el Front, `en_revision` y `respondido` son «en proceso». `resuelto` y `cerrado` ya no se confunden.
- Cualquier otro cambio responde **409**. Un cambio que exige motivo y no lo trae (mínimo 5 caracteres) responde **400**.
- Transiciones automáticas: soporte responde → `respondido`. El usuario escribe en `respondido` → `en_revision`. El usuario escribe en `resuelto` dentro de **7 días** → `abierto` (reapertura). En `cerrado` no puede escribir (409).
- **Retirar** (`DELETE /api/soporte/admin/reportes/:id?motivo=`) exige motivo y queda en el historial como `retirado`.

## Responsable
El agente que responde o cambia el estado por primera vez queda en `id_asignado`. `GET /api/soporte/admin/reportes?asignado=yo` devuelve «mis reportes». Cada reporte lleva `asignadoId`.

## Historial
Cada cambio deja `{de, a, quien, motivo, fecha}`:
- `GET /api/soporte/admin/reportes/:id/historial` (admin, con `actorId`);
- `GET /api/soporte/reportes/:id/historial` (solo el titular, sin ids de agentes).

Se escribe después del cambio (no hay transacciones entre servicios); un fallo al escribir el historial queda en el log como `cambio de reporte sin historial`.

## Avisos
El titular recibe una notificación con cada respuesta y cada cambio de estado, con el motivo si lo hay (matriz de MID#61, preferencia `notifMensajes`).

**No implementado (a evaluar):** cierre automático de `respondido` sin actividad tras N días.

Pruebas: `services/soporte_estados_test.go`.

## Front (SantiagoRicaurte06/Jobsy_Front, panel Admin › Reportes)
- Retirar abre un diálogo de motivo (mínimo 5 caracteres) y llama a `DELETE ...?motivo=`.
- Un cambio de estado que responde 400 con campo `motivo` abre el mismo diálogo y reintenta con el motivo.
- El detalle muestra el historial (`GET .../historial`) y el filtro «Mis reportes» usa `asignadoId`.
- Pruebas: `pages/admin/reportes/reportes-estados.spec.ts`.
