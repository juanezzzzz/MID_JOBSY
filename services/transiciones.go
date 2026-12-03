package services

// Transiciones de estado permitidas, con los nombres del catalogo
// (catalogo.estados). Lo que no esta aqui se rechaza con 409.
//
// Contratacion: activa -> completada (el empleador la finaliza)
//               activa -> cancelada  (cualquiera de las partes, con motivo)
// completada y cancelada son finales: finalizar dos veces no suma otro trabajo.
//
// Postulacion: pendiente -> revisando -> aceptado | rechazado
//              pendiente -> aceptado | rechazado (sin pasar por revision)
//              pendiente | revisando -> cancelado (el empleado la retira)
// aceptado, rechazado y cancelado son finales: no se reabre una rechazada.
//
// Pedido (ciclo de envio, lo mueve el administrador; el pago y el reembolso
// tienen sus propias operaciones):
//              pagado -> procesando -> enviado -> entregado (se puede saltar procesando)
//              pendiente -> pagado | cancelado; cobrado -> reembolsado
// cancelado y reembolsado son finales.
var transiciones = map[string]map[string][]string{
	"pedido": {
		"pendiente":  {"pagado", "cancelado"},
		"pagado":     {"procesando", "enviado", "reembolsado"},
		"procesando": {"enviado", "reembolsado"},
		"enviado":    {"entregado", "reembolsado"},
		"entregado":  {"reembolsado"},
	},
	"contratacion": {
		"activa": {"completada", "cancelada"},
	},
	"postulacion": {
		"pendiente": {"revisando", "aceptado", "rechazado", "cancelado"},
		"revisando": {"aceptado", "rechazado", "cancelado"},
	},
}

// puedePasar dice si una entidad ("contratacion", "postulacion") puede ir de
// un estado a otro.
func puedePasar(entidad, desde, hacia string) bool {
	for _, h := range transiciones[entidad][desde] {
		if h == hacia {
			return true
		}
	}
	return false
}
