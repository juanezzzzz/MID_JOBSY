# Boletín retirado (MID#34, Front#96)

**Decisión (2026-12-02):** el boletín no se publica. No tiene contenido ni responsable de envío, y su único formulario estaba en el Blog de plantilla, que se elimina (Front#96). Guardar correos sin envío ni baja no tiene finalidad, y la Ley 1581 exige finalidad para el tratamiento.

Retirado:
- MID: `POST /api/usuarios/boletin`, `services/boletin.go` y el tipo de aceptación `boletin` en `POST /api/legal/aceptaciones` (ahora responde 400).
- Front: el formulario del Blog y la mención en los textos legales.

Se conserva la tabla `usuarios.suscriptores_boletin` (Jobsy_API) con sus filas, sin uso. Los datos de demostración se limpian en Jobsy_API#30.
Para retomarlo hay que implementar envío a destinatarios activos, enlace de baja firmado en cada correo y un formulario con su casilla de autorización.
