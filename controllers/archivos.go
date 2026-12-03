package controllers

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"api_MID/models"
	"api_MID/services"
)

// ArchivosController sirve los archivos publicos (fotos de perfil, ofertas,
// resenas). Los nombres son aleatorios y no se pueden adivinar. Documentos y
// CV no salen por aqui: ver ArchivosPrivadosController.
type ArchivosController struct {
	BaseController
}

// Servir entrega un archivo publico. GET /archivos/*.
func (c *ArchivosController) Servir() {
	ruta := c.Ctx.Input.Param(":splat")
	if svc.Almacen == nil || services.EsPrivado(ruta) {
		c.Fallo(models.NoEncontrado("ese archivo"))
		return
	}
	// Los archivos llevan nombre aleatorio y no cambian, asi que se pueden
	// cachear largo.
	c.servir(ruta, "public, max-age=31536000, immutable")
}

// ArchivosPrivadosController sirve documentos de verificacion y CV con sesion:
// al titular o a un administrador (MID#36).
type ArchivosPrivadosController struct {
	SesionController
}

// Servir entrega el archivo si es del usuario o si es admin; si no, 404 (no
// se confirma que exista). GET /api/archivos/*.
func (c *ArchivosPrivadosController) Servir() {
	ruta := c.Ctx.Input.Param(":splat")
	cl, ok := services.ClaimsDesdeCtx(c.Contexto())
	if svc.Almacen == nil || !services.EsPrivado(ruta) || !ok {
		c.Fallo(models.NoEncontrado("ese archivo"))
		return
	}
	var suyas []string
	if cl.Rol != models.RolAdmin {
		docs, err := svc.PerfilEmpleado.Documentos(c.Contexto(), cl.UsuarioID)
		if err != nil {
			c.Fallo(err)
			return
		}
		for _, d := range docs {
			suyas = append(suyas, d.ArchivoURL)
		}
		if strings.HasPrefix(ruta, "cv/") && cl.Rol == models.RolEmpleado {
			if hv, err := svc.HojasVida.Mia(c.Contexto(), cl.UsuarioID); err == nil {
				suyas = append(suyas, hv.ArchivoURL)
			}
		}
	}
	if !services.PuedeVerArchivoPrivado(cl.Rol, ruta, suyas) {
		c.Fallo(models.NoEncontrado("ese archivo"))
		return
	}
	// Datos personales: ni proxies ni el disco del navegador los guardan.
	c.servir(ruta, "private, no-store")
}

func (c *BaseController) servir(ruta, cache string) {
	f, tipo, err := svc.Almacen.Abrir(c.Contexto(), ruta)
	if err != nil {
		c.Fallo(models.NoEncontrado("ese archivo"))
		return
	}
	defer f.Close()

	c.Ctx.Output.Header("Content-Type", tipo)
	c.Ctx.Output.Header("X-Content-Type-Options", "nosniff")
	c.Ctx.Output.Header("Cache-Control", cache)
	_, _ = io.Copy(c.Ctx.ResponseWriter, f)
}

// recibirArchivo procesa una subida multipart y devuelve la url publica.
//
// El nombre del campo es el que usa cada formulario del frontend ("foto",
// "documento"...). La subida manual de CV se retiro (Front#99): la hoja de
// vida la genera el sistema.
//
// El tamano maximo de la peticion entera lo corta Beego antes de leer nada
// (maxuploadsize en app.conf): sin eso un cliente puede agotar la memoria del
// proceso mandando un multipart enorme.
func (c *SesionController) recibirArchivo(campo, carpeta string) (string, error) {
	if svc.Almacen == nil {
		return "", models.NoImplementado("El almacenamiento de archivos no esta configurado.")
	}

	const maxPeticion = 12 << 20
	r := c.Ctx.Request
	if err := r.ParseMultipartForm(maxPeticion); err != nil {
		return "", models.Validacion("El archivo es demasiado grande o el formulario no es valido.")
	}

	_, cabecera, err := r.FormFile(campo)
	if err != nil {
		return "", models.Validacion("Falta el archivo en el campo "+campo+".").ConCampo(campo, "Obligatorio.")
	}
	return c.guardarArchivo(cabecera, carpeta)
}

// recibirArchivos guarda hasta max archivos del campo (opcional) y devuelve
// sus urls. El formulario ya debe venir como multipart.
func (c *SesionController) recibirArchivos(campo, carpeta string, max int) ([]string, error) {
	if svc.Almacen == nil {
		return nil, models.NoImplementado("El almacenamiento de archivos no esta configurado.")
	}
	r := c.Ctx.Request
	if r.MultipartForm == nil {
		if err := r.ParseMultipartForm(12 << 20); err != nil {
			return nil, models.Validacion("Los archivos son demasiado grandes o el formulario no es valido.")
		}
	}
	cabeceras := r.MultipartForm.File[campo]
	if len(cabeceras) > max {
		return nil, models.Validacion(fmt.Sprintf("Puedes adjuntar como maximo %d archivos.", max)).ConCampo(campo, "Demasiados archivos.")
	}
	urls := make([]string, 0, len(cabeceras))
	for _, h := range cabeceras {
		u, err := c.guardarArchivo(h, carpeta)
		if err != nil {
			// Las que ya se guardaron no las va a usar nadie.
			services.BorrarSubidos(c.Contexto(), svc.Almacen, urls...)
			return nil, err
		}
		urls = append(urls, u)
	}
	return urls, nil
}

// guardarArchivo valida el tipo real del archivo y lo pasa al almacen.
func (c *SesionController) guardarArchivo(cabecera *multipart.FileHeader, carpeta string) (string, error) {
	archivo, err := cabecera.Open()
	if err != nil {
		return "", models.Validacion("No se pudo leer el archivo.")
	}
	defer archivo.Close()

	// El tipo se toma de la cabecera del propio archivo, no de lo que declare
	// el cliente: el Content-Type del formulario es trivial de falsear.
	cabeza := make([]byte, 512)
	n, _ := archivo.Read(cabeza)
	tipo := http.DetectContentType(cabeza[:n])
	if _, err := archivo.Seek(0, io.SeekStart); err != nil {
		return "", models.Interno(err)
	}

	url, err := svc.Almacen.Guardar(c.Contexto(), carpeta, services.Archivo{
		Nombre: cabecera.Filename,
		Tipo:   tipo,
		Tamano: cabecera.Size,
	}, archivo)
	if err != nil {
		return "", models.Validacion(err.Error())
	}
	return url, nil
}
