package services

import (
	"context"
	"strings"
	"testing"

	"api_MID/models"
)

// MID#36: documentos y CV se guardan con url de la ruta con sesion.
func TestDocumentosYCVSeGuardanComoPrivados(t *testing.T) {
	a, err := NuevoAlmacenEnDisco(t.TempDir(), "http://mid")
	if err != nil {
		t.Fatal(err)
	}
	pdf := "%PDF-1.4 prueba"
	for carpeta, privada := range map[string]bool{"documentos": true, "cv": true, "fotos": false} {
		tipo, cuerpo := "application/pdf", pdf
		if carpeta == "fotos" {
			tipo, cuerpo = "image/png", "\x89PNG"
		}
		u, err := a.Guardar(context.Background(), carpeta, Archivo{Tipo: tipo, Tamano: int64(len(cuerpo))}, strings.NewReader(cuerpo))
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(u, "http://mid/api/archivos/") != privada {
			t.Errorf("%s: url %q", carpeta, u)
		}
	}
}

func TestURLServibleLlevaLasViejasALaRutaConSesion(t *testing.T) {
	casos := map[string]string{
		"http://mid/archivos/documentos/a.pdf":     "http://mid/api/archivos/documentos/a.pdf",
		"http://mid/api/archivos/documentos/a.pdf": "http://mid/api/archivos/documentos/a.pdf",
		"http://mid/archivos/cv/b.pdf":             "http://mid/api/archivos/cv/b.pdf",
		"http://mid/archivos/fotos/c.png":          "http://mid/archivos/fotos/c.png",
		"":                                         "",
	}
	for in, want := range casos {
		if got := URLServible(in); got != want {
			t.Errorf("URLServible(%q) = %q, want %q", in, got, want)
		}
	}
}

// Solo el titular (por las urls de sus documentos, viejas o nuevas) o un admin.
func TestPuedeVerArchivoPrivado(t *testing.T) {
	suyas := []string{"http://mid/archivos/documentos/mio.pdf", "http://mid/api/archivos/cv/micv.pdf"}
	casos := []struct {
		rol  models.Rol
		ruta string
		ok   bool
	}{
		{models.RolEmpleado, "documentos/mio.pdf", true},
		{models.RolEmpleado, "cv/micv.pdf", true},
		{models.RolEmpleado, "documentos/ajeno.pdf", false},
		{models.RolEmpleador, "documentos/ajeno.pdf", false},
		{models.RolAdmin, "documentos/ajeno.pdf", true},
	}
	for _, c := range casos {
		if got := PuedeVerArchivoPrivado(c.rol, c.ruta, suyas); got != c.ok {
			t.Errorf("%s %s: %v, want %v", c.rol, c.ruta, got, c.ok)
		}
	}
	if EsPrivado("fotos/x.png") || !EsPrivado("documentos/x.pdf") || !EsPrivado("/cv/x.pdf") {
		t.Error("EsPrivado clasifica mal las carpetas")
	}
}
