# Matriz rol × acción (MID#60)

**Decisión (opción A, capacidad y no rol):** contratar directamente desde el buscador no exige ser empleador. Un empleado puede contratar a otro empleado: quien cocina contrata a quien cuida zonas verdes. Cada cuenta sigue teniendo un único rol. «Contactar» se resuelve con la contratación directa; no hay mensajería entre usuarios.

| Acción | Ruta | Empleado | Empleador | Admin |
|---|---|---|---|---|
| Buscar empleados y ver perfiles | `GET /api/empleo/empleados*` | ✅ | ✅ | ✅ |
| **Contratar directo (agendar)** | `POST /api/empleo/contrataciones/directa` | ✅ | ✅ | ❌ |
| Ver sus contrataciones (como contratante o contratado) | `GET /api/empleo/contrataciones/mias` | ✅ | ✅ | — |
| Finalizar una contratación | `POST .../:id/finalizar` | quien contrató | quien contrató | ❌ |
| Cancelar una contratación | `POST .../:id/cancelar` | cualquiera de las dos partes | cualquiera de las dos partes | ❌ |
| Reseñar tras completar | `POST /api/usuarios/resenas` | ambas partes | ambas partes | ❌ |
| Postularse a una oferta | `POST /api/empleo/postulaciones` | ✅ | ❌ | ❌ |
| Publicar y gestionar ofertas | `POST /api/empleo/ofertas`, `.../mias`, `.../:id/*` | ❌ | ✅ | ❌ |
| Contratar desde una postulación | `POST /api/empleo/contrataciones` | ❌ | ✅ | ❌ |
| Panel de administración | `/api/admin/*`, `/api/*/admin/*` | ❌ | ❌ | ✅ |

Reglas:
- **Nadie se contrata a sí mismo** (`CrearDirecta`, 400).
- El papel en cada contratación sale de la fila (`IdEmpleador` = quien contrata), no del rol de la cuenta. Así, un empleado ve en su lista tanto lo que contrató (`soyEmpleador: true`) como lo que le contrataron.
- Contratar no exige plan: el plan no condiciona ninguna acción de empleo.
- Notificaciones: las mismas de toda contratación (MID#61).

Pruebas: `services/roles_contratar_test.go`.

## Front (SantiagoRicaurte06/Jobsy_Front)
- `/agendar` y `/contratacion/:id` admiten `empleador` y `empleado`; el perfil de un empleado ofrece «Contratar» a otros empleados, nunca en su propio perfil.
- La lista de contrataciones distingue el papel con `soyEmpleador` («Contrataste a» / «Te contrató»).
- Pruebas: `pages/empleados/detalle-empleado/contratar-capacidad.spec.ts`.
