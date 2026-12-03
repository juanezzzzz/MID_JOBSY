# Revisión administrativa de documentos (MID#37, Front#78)

Estados (`catalogo.estados`, contexto `documento`): `pendiente → verificado | rechazado`. Solo se decide sobre pendientes: un documento ya revisado responde 409.

| Ruta | Quién | Qué |
|---|---|---|
| `POST /api/usuarios/documentos` (multipart `documento`, `tipo`) | titular | Queda `pendiente`. Retira (`activo=false`) los pendientes o rechazados del mismo tipo; uno ya verificado se conserva. |
| `GET /api/usuarios/documentos` | titular | Sus documentos con estado y motivo (`notas`). |
| `GET /api/admin/documentos?estado=pendiente` | admin | Cola, del más antiguo al más reciente, con nombre y correo del titular. |
| `PUT /api/admin/documentos/:id` `{"estado":"verificado"\|"rechazado","motivo"}` | admin | Decide. El rechazo exige un motivo de 5 a 500 caracteres. La aprobación fija `verificado_en`. |

Registro de la decisión:
- `empleo.documentos_usuario`: estado, `notas` (motivo) y `verificado_en`.
- `soporte.auditoria`: la petición con el admin que decidió y el detalle `{documento, titular, decision, motivo}`.
- Notificación al titular (verificado o rechazado, con el motivo y un enlace al perfil).

Estado visible: la cuenta aparece como «verificada» si tiene al menos un documento verificado y activo (`PerfilRegistro.Verificado`, MID#49). Al aprobar, el perfil lo refleja en la siguiente lectura.
Los archivos se abren por la ruta con sesión (ver `archivos-privados.md`).

Pruebas: `services/documentos_revision_test.go`.
