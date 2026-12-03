package services

import (
	"context"
	"html"
	"log/slog"
	"strconv"
	"time"

	"api_MID/models"
)

// ---- Resenas ----

// Evento es una fila de la matriz de avisos (MID#61). Cada uno dice que tipo
// de notificacion del catalogo usa y que preferencia del destinatario lo
// controla.
type Evento string

const (
	EvNuevaPostulacion       Evento = "nueva_postulacion"       // -> empleador
	EvEstadoPostulacion      Evento = "estado_postulacion"      // -> empleado
	EvPostulacionRetirada    Evento = "postulacion_retirada"    // -> empleador
	EvOfertaCubierta         Evento = "oferta_cubierta"         // -> otras candidatas
	EvContratacion           Evento = "contratacion"            // -> empleado
	EvContratacionFinalizada Evento = "contratacion_finalizada" // -> empleado
	EvContratacionCancelada  Evento = "contratacion_cancelada"  // -> la otra parte
	EvResenaRecibida         Evento = "resena_recibida"         // -> valorado
	EvReporte                Evento = "reporte"                 // -> quien reporto
	EvPedido                 Evento = "pedido"                  // -> comprador
	EvPago                   Evento = "pago"                    // -> quien paga o recarga
	EvDocumento              Evento = "documento"               // -> titular
	EvSuscripcion            Evento = "suscripcion"             // -> usuario
)

// reglaAviso: tipo del catalogo y preferencia que lo controla. pref nil es un
// aviso transaccional (dinero, cuenta, verificacion): siempre llega a la
// campana, porque el usuario lo necesita para el servicio que contrato.
type reglaAviso struct {
	tipo string
	pref func(f filaConfiguracion) bool
}

func prefPostulaciones(f filaConfiguracion) bool { return f.NotifPostulaciones }
func prefMensajes(f filaConfiguracion) bool      { return f.NotifMensajes }

var matrizAvisos = map[Evento]reglaAviso{
	EvNuevaPostulacion:       {"postulacion", prefPostulaciones},
	EvEstadoPostulacion:      {"postulacion", prefPostulaciones},
	EvPostulacionRetirada:    {"postulacion", prefPostulaciones},
	EvOfertaCubierta:         {"postulacion", prefPostulaciones},
	EvContratacion:           {"postulacion", prefPostulaciones},
	EvContratacionFinalizada: {"postulacion", prefPostulaciones},
	EvContratacionCancelada:  {"postulacion", prefPostulaciones},
	EvResenaRecibida:         {"mensaje", prefMensajes},
	EvReporte:                {"mensaje", prefMensajes},
	EvPedido:                 {"pago", nil},
	EvPago:                   {"pago", nil},
	EvDocumento:              {"sistema", nil},
	EvSuscripcion:            {"pago", nil},
}

// canales decide por donde sale un aviso. Sin preferencias (no se pudieron
// leer) va solo a la campana. notifPlataforma apaga la campana salvo para los
// transaccionales; notifCorreo enciende la copia por correo.
func canales(ev Evento, f *filaConfiguracion) (plataforma, correo bool) {
	regla := matrizAvisos[ev]
	if f == nil {
		return true, false
	}
	if regla.pref != nil && !regla.pref(*f) {
		return false, false
	}
	return f.NotifPlataforma || regla.pref == nil, f.NotifCorreo
}

// Notificaciones lista y marca como leidas las notificaciones del usuario, y
// las crea desde otros flujos segun la matriz y las preferencias.
type Notificaciones struct {
	usuarios *ClienteUpstream
	catalogo *Catalogo
	prefs    *Configuraciones
	correo   *Correo
	correoDe func(ctx context.Context, idUsuario int) (string, error)
}

// NuevoNotificaciones crea el servicio de notificaciones sobre el upstream de
// usuarios y el catalogo.
func NuevoNotificaciones(u *ClienteUpstream, cat *Catalogo) *Notificaciones {
	return &Notificaciones{usuarios: u, catalogo: cat}
}

// ConPreferencias hace que Crear respete la configuracion del destinatario.
func (s *Notificaciones) ConPreferencias(c *Configuraciones) *Notificaciones {
	s.prefs = c
	return s
}

// ConCorreo activa la copia por correo para quien tenga notifCorreo.
func (s *Notificaciones) ConCorreo(co *Correo, correoDe func(ctx context.Context, idUsuario int) (string, error)) *Notificaciones {
	s.correo, s.correoDe = co, correoDe
	return s
}

type filaNotificacion struct {
	Id         int    `json:"Id"`
	IdUsuarios int    `json:"IdUsuarios"`
	IdTipo     int    `json:"IdTipo"`
	Titulo     string `json:"Titulo"`
	Cuerpo     string `json:"Cuerpo"`
	Leida      bool   `json:"Leida"`
	UrlDestino string `json:"UrlDestino"`
	Activo     bool   `json:"Activo"`
	CreadoEn   string `json:"CreadoEn"`
}

// Mias devuelve una pagina de las notificaciones activas del usuario, de la
// mas reciente a la mas antigua. limite entre 1 y 100 (por defecto 50).
func (s *Notificaciones) Mias(ctx context.Context, idUsuario string, desde, limite int) ([]models.Notificacion, error) {
	id, err := IDNumerico(idUsuario)
	if err != nil {
		return nil, err
	}
	if limite <= 0 || limite > 100 {
		limite = 50
	}
	if desde < 0 {
		desde = 0
	}

	var filas []filaNotificacion
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdUsuarios": strconv.Itoa(id),
		"Activo":     "true",
	}))
	o.Query.Set("limit", strconv.Itoa(limite))
	o.Query.Set("offset", strconv.Itoa(desde))
	o.Query.Set("sortby", "Id")
	o.Query.Set("order", "desc")
	if err := s.usuarios.Get(ctx, "notificaciones", o, &filas); err != nil {
		return nil, err
	}

	out := make([]models.Notificacion, 0, len(filas))
	for _, f := range filas {
		out = append(out, models.Notificacion{
			ID:      strconv.Itoa(f.Id),
			Titulo:  f.Titulo,
			Cuerpo:  f.Cuerpo,
			Leida:   f.Leida,
			Destino: f.UrlDestino,
			Fecha:   f.CreadoEn,
		})
	}
	return out, nil
}

// Crear deja un aviso del evento ev al usuario, por los canales que permitan
// la matriz y sus preferencias. Si las preferencias no se pueden leer, el
// aviso va igual a la campana: perder uno es peor que uno de mas.
func (s *Notificaciones) Crear(ctx context.Context, idUsuario int, ev Evento, titulo, cuerpo, destino string) error {
	var prefs *filaConfiguracion
	if s.prefs != nil {
		f, err := s.prefs.obtenerOCrear(ctx, idUsuario)
		if err != nil {
			slog.Warn("aviso sin preferencias", "usuario", idUsuario, "evento", ev, "error", err)
		}
		prefs = f
	}
	plataforma, correo := canales(ev, prefs)
	if correo && s.correo != nil && s.correoDe != nil {
		go s.enviarCorreo(idUsuario, titulo, cuerpo)
	}
	if !plataforma {
		return nil
	}

	tipo := matrizAvisos[ev].tipo
	if tipo == "" {
		tipo = "sistema"
	}
	idTipo, err := s.catalogo.IDTipo(ctx, "notificacion", tipo)
	if err != nil {
		idTipo, err = s.catalogo.IDTipo(ctx, "notificacion", "sistema")
		if err != nil {
			return err
		}
	}
	peticion := map[string]any{
		"IdUsuarios": idUsuario,
		"IdTipo":     idTipo,
		"Titulo":     titulo,
		"Cuerpo":     cuerpo,
		"Leida":      false,
		"UrlDestino": destino,
		"Activo":     true,
	}
	var creada map[string]any
	return s.usuarios.Post(ctx, "notificaciones", peticion, &creada)
}

// enviarCorreo manda la copia por correo; corre aparte de la peticion que
// genero el aviso, asi que un SMTP lento no la frena. Los fallos se registran.
func (s *Notificaciones) enviarCorreo(idUsuario int, titulo, cuerpo string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	para, err := s.correoDe(ctx, idUsuario)
	if err != nil || para == "" {
		slog.Warn("aviso por correo sin destinatario", "usuario", idUsuario, "error", err)
		return
	}
	cuerpoHTML := "<p>" + html.EscapeString(cuerpo) + "</p><p style=\"color:#6b7280;font-size:13px\">Puedes cambiar estos avisos en Configuracion.</p>"
	if err := s.correo.Enviar(para, "Jobsy: "+titulo, cuerpo+"\r\n\r\nPuedes cambiar estos avisos en Configuracion.\r\n", cuerpoHTML); err != nil {
		slog.Error("no se pudo enviar el aviso por correo", "usuario", idUsuario, "error", err)
	}
}

// MarcarLeida marca un aviso propio como leido.
func (s *Notificaciones) MarcarLeida(ctx context.Context, idUsuario, idNotificacion string) error {
	usuario, err := IDNumerico(idUsuario)
	if err != nil {
		return err
	}
	id, err := IDNumerico(idNotificacion)
	if err != nil {
		return err
	}

	var filas []filaNotificacion
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{"Id": strconv.Itoa(id)}))
	o.Query.Set("limit", "1")
	if err := s.usuarios.Get(ctx, "notificaciones", o, &filas); err != nil {
		return err
	}
	if len(filas) == 0 {
		return models.NoEncontrado("esa notificacion")
	}
	f := filas[0]
	if f.IdUsuarios != usuario {
		return models.Prohibido("")
	}

	return s.usuarios.Fijar(ctx, "notificaciones/"+strconv.Itoa(id), map[string]any{"Leida": true})
}

// MarcarTodasLeidas marca como leidos todos los avisos sin leer del usuario
// (hasta 500 por llamada) y devuelve cuantos marco.
func (s *Notificaciones) MarcarTodasLeidas(ctx context.Context, idUsuario string) (int, error) {
	usuario, err := IDNumerico(idUsuario)
	if err != nil {
		return 0, err
	}
	var filas []filaNotificacion
	o := &OpcionesUpstream{Query: map[string][]string{}}
	o.Query.Set("query", QueryBeego(map[string]string{
		"IdUsuarios": strconv.Itoa(usuario), "Leida": "false", "Activo": "true"}))
	o.Query.Set("limit", "500")
	if err := s.usuarios.Get(ctx, "notificaciones", o, &filas); err != nil {
		return 0, err
	}
	n := 0
	for _, f := range filas {
		if f.IdUsuarios != usuario || f.Leida {
			continue // el filtro es del upstream: no se confia en el
		}
		if err := s.usuarios.Fijar(ctx, "notificaciones/"+strconv.Itoa(f.Id), map[string]any{"Leida": true}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ---- Configuraciones ----

// Configuraciones son las preferencias de privacidad y avisos.
//
// La pantalla de configuracion del frontend guardaba todo en memoria: el
// boton de guardar solo encendia un indicador verde.
