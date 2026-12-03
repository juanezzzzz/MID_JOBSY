package controllers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// MID#39: los refrescos automaticos exitosos no llenan la bitacora; las
// escrituras y los fallos se registran siempre.
func TestOmitirEnBitacora(t *testing.T) {
	pedir := func(metodo, ruta string, refresco bool) *http.Request {
		r := httptest.NewRequest(metodo, ruta, nil)
		if refresco {
			r.Header.Set(CabeceraRefresco, "1")
		}
		return r
	}
	casos := []struct {
		nombre string
		r      *http.Request
		estado int
		omitir bool
	}{
		{"salud", pedir("GET", "/api/salud", false), 200, true},
		{"refresco de reportes", pedir("GET", "/api/soporte/admin/reportes", true), 200, true},
		{"consulta del usuario", pedir("GET", "/api/soporte/admin/reportes", false), 200, false},
		{"refresco rechazado", pedir("GET", "/api/soporte/admin/reportes", true), 403, false},
		{"escritura con la cabecera", pedir("POST", "/api/soporte/admin/reportes/1/mensajes", true), 201, false},
		{"login", pedir("POST", "/api/usuarios/login", false), 200, false},
		{"pago", pedir("POST", "/api/tienda/pedidos", false), 201, false},
		{"postulacion", pedir("POST", "/api/empleo/postulaciones", false), 201, false},
		{"contratacion", pedir("POST", "/api/empleo/contrataciones/directa", false), 201, false},
		{"aceptacion", pedir("POST", "/api/legal/aceptaciones", false), 204, false},
	}
	for _, c := range casos {
		if got := omitirEnBitacora(c.r, c.estado); got != c.omitir {
			t.Errorf("%s: omitir=%v, want %v", c.nombre, got, c.omitir)
		}
	}
}
