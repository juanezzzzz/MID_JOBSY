package services

import (
	"context"
	"testing"

	"api_MID/models"
)

// MID#60: empleador y empleado contratan directo; admin no. Nadie se
// contrata a si mismo.
func TestQuienPuedeContratarDirecto(t *testing.T) {
	for rol, ok := range map[models.Rol]bool{models.RolEmpleador: true, models.RolEmpleado: true, models.RolAdmin: false} {
		ctx := ConClaims(context.Background(), &Claims{UsuarioID: "3", Rol: rol})
		if err := ExigirRol(ctx, RolesQueContratan...); (err == nil) != ok {
			t.Errorf("%s: %v", rol, err)
		}
	}
	_, err := (&Contrataciones{}).CrearDirecta(context.Background(), "3", PeticionContratarDirecto{EmpleadoID: "3"})
	if err == nil {
		t.Fatal("nadie puede contratarse a si mismo")
	}
}
