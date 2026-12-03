package test

import (
	"net/http"
	"testing"

	"api_MID/models"
)

// Solo un administrador cambia el estado de envio de un pedido (MID#54).
func TestEstadoDePedidoSoloAdmin(t *testing.T) {
	for _, rol := range []models.Rol{models.RolEmpleado, models.RolEmpleador} {
		w := pedir(t, "PUT", "/api/tienda/admin/pedidos/1/estado", `{"estado":"enviado"}`, map[string]string{
			"Authorization": "Bearer " + token(t, rol),
		})
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s: status = %d, esperaba 403", rol, w.Code)
		}
	}
}
