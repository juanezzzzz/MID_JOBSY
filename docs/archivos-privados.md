# Archivos privados: documentos y CV (MID#36)

| Carpeta | Contenido | Ruta | Quién | Caché |
|---|---|---|---|---|
| `fotos`, `ofertas`, `resenas` | imágenes públicas | `GET /archivos/<carpeta>/<nombre>` | cualquiera | `public, max-age=31536000, immutable` |
| `documentos`, `cv` | identidad, antecedentes, hoja de vida subida | `GET /api/archivos/<carpeta>/<nombre>` con `Authorization: Bearer` | titular o administrador | `private, no-store` |

- `/archivos/documentos/*` y `/archivos/cv/*` responden **404**.
- Autorización (`services.PuedeVerArchivoPrivado`): un admin ve cualquier archivo; los demás, solo los que figuran en sus documentos (`empleo.documentos_usuario`) o en su hoja de vida. Un archivo ajeno responde 404, sin confirmar que exista.
- **Visibilidad del CV:** privado. Los empleadores ven la hoja de vida generada a partir de los datos, según la privacidad del perfil (MID#49), nunca el archivo subido.
- **Archivos ya guardados:** no se mueven. Las URLs viejas (`/archivos/documentos/...`) se devuelven ya convertidas a `/api/archivos/...` (`URLServible`), y la autorización compara por ruta final, así que valen las dos formas.
- El Front descarga estos archivos con `HttpClient` (lleva el token) y los abre como `blob:`. Un `<a href>` directo no lleva sesión.

Pruebas: `services/almacen_privados_test.go`.
