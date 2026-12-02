package models

// AceptacionLegal es un documento que el usuario acepto con su casilla.
type AceptacionLegal struct {
	Documento string `json:"documento"`
	Version   string `json:"version"`
}

// EventoAuditoria es una fila de la bitacora tal como la ve el panel admin.
type EventoAuditoria struct {
	ID            string `json:"id"`
	Fecha         string `json:"fecha"` // UTC
	UsuarioID     string `json:"usuarioId,omitempty"`
	Accion        string `json:"accion"`
	Metodo        string `json:"metodo"`
	Ruta          string `json:"ruta"`
	Estado        int    `json:"estado"`
	IP            string `json:"ip"`
	AgenteUsuario string `json:"agenteUsuario"`
	Dispositivo   string `json:"dispositivo"`
	PeticionID    string `json:"peticionId"`
	Detalle       string `json:"detalle"`
}
