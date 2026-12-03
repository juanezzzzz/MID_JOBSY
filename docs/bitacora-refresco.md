# Bitácora sin consultas automáticas (MID#39)

**Regla aprobada:** `soporte.auditoria` no registra:
- `GET /api/salud`;
- los `GET` que el Front hace solo, marcados con la cabecera `X-Jobsy-Refresco: 1`, **si responden < 400**.

Todo lo demás se registra: escrituras (`POST`, `PUT`, `DELETE`) aunque lleven la cabecera, consultas hechas por el usuario y refrescos fallidos (401, 403, 5xx), que pueden indicar un abuso.
Login, registro, aceptaciones legales, pagos, postulaciones y contrataciones son escrituras y quedan siempre (prueba `controllers/auditoria_refresco_test.go`).

## Quién manda la cabecera (Front)
| Consulta automática | Intervalo |
|---|---|
| Admin › Reportes: hilo abierto | 5 s |
| Admin › Reportes: lista | 15 s |
| Campana de notificaciones | 60 s |
| Contadores de la cabecera admin | al navegar |

## Crecimiento
Antes, un admin con Reportes abierto 8 h dejaba 8 × (720 + 240) = **7 680 filas/día** solo por los refrescos, más 480 por la campana. Con la regla, esos refrescos dejan **0 filas**; la bitácora crece solo con las acciones.
Medición en el entorno real: `SELECT date(creado_en), count(*) FROM soporte.auditoria GROUP BY 1 ORDER BY 1;` (resultado en el comentario de cierre de MID#39).
