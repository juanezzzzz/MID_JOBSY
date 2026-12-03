# Filtros de los buscadores (MID#57)

Todos se aplican en el MID **antes de paginar**, así el total coincide con los resultados. Texto comparado sin tildes ni mayúsculas.

## Ofertas — `GET /api/empleo/ofertas`
| Parámetro | Regla | Revisión 2026-12-03 |
|---|---|---|
| `busqueda` | contiene, en título, dirección o ciudad | útil; se mantiene |
| `ciudad` | **contiene**, sin tildes | antes era igualdad exacta en el upstream: «medellin» no encontraba «Medellín». Corregido (`TestFiltroCiudadSinTildesNiMayusculas`) |
| `precioMin`, `precioMax` | tarifa por hora en el rango | se mantiene |
| `tamano` (multivalor) | tamaño del inmueble | se mantiene |
| `modalidad` (multivalor) | modalidad de la oferta | se mantiene |
| `oficio` | etiqueta que contiene el oficio o al revés | se mantiene |
| `dias` | trabaja al menos uno de los días | se mantiene |

## Empleados — `GET /api/usuarios/empleados`
| Parámetro | Regla | Revisión |
|---|---|---|
| `busqueda` | contiene, en nombre, especialidades y ciudad | cubre la ciudad: no hace falta un filtro aparte |
| `oficio` | especialidad que contiene el oficio | se mantiene |
| `dias` + `horas` | disponible todos los días elegidos, al menos `horas` cada día | se mantiene |

## Redundantes o sin uso
- Ninguno sin uso: todos los parámetros los envía el Front.
- `busqueda` y `ciudad` se solapan en ofertas (la búsqueda también mira la ciudad). Se conservan los dos porque la ciudad es un campo propio del buscador, combinable con un texto.

## Propuestos (no implementados, sin pedido de producto)
- Empleados: tarifa máxima y modalidad, para igualar al buscador de ofertas.
- Ofertas: orden por tarifa o por fecha (hoy, de la más reciente).
