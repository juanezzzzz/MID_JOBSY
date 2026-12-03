package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Reemplazar o rechazar una subida no debe dejar archivos sin referencia (#65).
func TestBorrarSubidosEliminaPorUrlEIgnoraAjenas(t *testing.T) {
	raiz := t.TempDir()
	a, err := NuevoAlmacenEnDisco(raiz, "http://mid")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	png := "\x89PNG\r\n\x1a\n"
	vieja, _ := a.Guardar(ctx, "fotos", Archivo{Tipo: "image/png", Tamano: 8}, strings.NewReader(png))
	nueva, _ := a.Guardar(ctx, "fotos", Archivo{Tipo: "image/png", Tamano: 8}, strings.NewReader(png))

	// La vieja se borra; ajenas, vacias o ya borradas no fallan ni tocan nada.
	BorrarSubidos(ctx, a, vieja, "", "https://otro.com/foto.png", vieja, "http://mid/archivos/../../fuera.txt")

	quedan, _ := os.ReadDir(filepath.Join(raiz, "fotos"))
	if len(quedan) != 1 || !strings.HasSuffix(nueva, quedan[0].Name()) {
		t.Fatalf("debia quedar solo la foto nueva, quedan %v", quedan)
	}
	BorrarSubidos(ctx, nil, nueva) // sin almacen configurado no hace nada
}
