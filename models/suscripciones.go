package models

type Plan struct {
	ID            string   `json:"id"`
	Nombre        string   `json:"nombre"`
	Tier          string   `json:"tier"`
	PrecioMensual float64  `json:"precioMensual"`
	Beneficios    []string `json:"beneficios"`
	Destacado     bool     `json:"destacado"`
}

type Suscripcion struct {
	ID              string `json:"id"`
	UsuarioID       string `json:"userId"`
	PlanID          string `json:"planId"`
	Activa          bool   `json:"activa"`
	FechaInicio     string `json:"fechaInicio"`
	FechaRenovacion string `json:"fechaRenovacion"`
	AutoRenovar     bool   `json:"autoRenovar"`
	// Demo: el cobro es ficticio y siempre se aprueba (MID#33, Front#75).
	Demo bool `json:"demo"`
}
