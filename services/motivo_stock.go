package services

import (
	"strings"
	"unicode/utf8"

	"api_MID/models"
)

// MotivoAjusteStock valida el motivo de un ajuste de inventario (Front#103):
// no hay columna para guardarlo, asi que queda en el detalle de la bitacora.
func MotivoAjusteStock(m string) (string, error) {
	m = strings.TrimSpace(m)
	if n := utf8.RuneCountInString(m); n < 3 || n > 200 {
		return "", models.Validacion("Indica el motivo del ajuste.").ConCampo("motivo", "Entre 3 y 200 caracteres (p. ej. «Conteo físico»).")
	}
	return m, nil
}
