# Limpieza de archivos huérfanos

Desde juanezzzzz/MID_JOBSY#65 el MID borra el archivo anterior al reemplazar la foto de perfil o el CV, y borra lo recién subido cuando la operación que lo usa falla (perfil, CV, documento, foto de oferta, fotos de reseña). Los archivos que quedaron sin referencia **antes** de ese cambio se limpian a mano con este procedimiento.

**Nunca se toca `documentos/`**: son pruebas de verificación de identidad y solo se borran tras revisarlas un administrador.

## 1. Listar los archivos referenciados

En la base `jobsy` (usuario con lectura sobre todos los esquemas):

```sql
\copy (
  SELECT regexp_replace(u, '^.*/archivos/', '') FROM (
    SELECT foto_url    AS u FROM core.usuarios
    UNION ALL SELECT url_pdf     FROM empleo.hojas_vida
    UNION ALL SELECT url_foto    FROM empleo.oferta_fotos
    UNION ALL SELECT imagen_url  FROM tienda.productos
    UNION ALL SELECT archivo_url FROM soporte.reportes
    UNION ALL SELECT archivo_url FROM soporte.reporte_mensajes
    UNION ALL SELECT jsonb_array_elements_text(fotos::jsonb) FROM tienda.resenas_productos
  ) t WHERE u LIKE '%/archivos/%'
) TO 'referenciados.txt'
```

Cada línea queda como `carpeta/nombre`, igual que la ruta dentro del volumen de archivos del MID (`archivos_mid` en Docker Compose, `./archivos` en local).

## 2. Comparar con el disco (sin borrar)

Desde la raíz del volumen de archivos:

```sh
find fotos cv ofertas resenas -type f | sort > en_disco.txt
sort -u referenciados.txt > referenciados_ord.txt
comm -23 en_disco.txt referenciados_ord.txt > huerfanos.txt
wc -l huerfanos.txt
```

Revisar `huerfanos.txt` antes de seguir. Un archivo subido en los últimos minutos puede estar en medio de una operación: ejecutar el paso 3 con el MID detenido o descartar los modificados en la última hora (`find … -mmin +60`).

## 3. Borrar

```sh
mkdir -p ../huerfanos-$(date +%Y%m%d)
xargs -a huerfanos.txt -I{} mv {} ../huerfanos-$(date +%Y%m%d)/
```

Se mueven en lugar de borrarse: si en una semana nadie reporta una imagen rota, se elimina la carpeta.
