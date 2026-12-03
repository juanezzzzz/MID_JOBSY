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
var transiciones = map[string]map[string][]string{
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
