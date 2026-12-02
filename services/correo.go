package services

import (
	"fmt"
	"html"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
)

// Correo envia mensajes por SMTP (STARTTLS, p. ej. puerto 587).
//
// Sin host configurado no envia nada: en dev deja el mensaje en el log para
// poder probar los flujos sin servidor de correo; en prod devuelve error.
type Correo struct {
	host, puerto, usuario, clave, remitente string
	dev                                     bool
}

func NuevoCorreo(cfg *Config) *Correo {
	return &Correo{
		host: cfg.SMTPHost, puerto: cfg.SMTPPuerto,
		usuario: cfg.SMTPUsuario, clave: cfg.SMTPClave,
		remitente: cfg.SMTPRemitente, dev: cfg.Entorno != "prod",
	}
}

// EnviarRecuperacion manda el enlace para fijar una contrasena nueva.
func (c *Correo) EnviarRecuperacion(para, enlace string) error {
	texto := "Hola,\r\n\r\n" +
		"Recibimos una solicitud para restablecer tu contraseña de Jobsy.\r\n" +
		"Abre este enlace para crear una nueva (vence en 1 hora):\r\n\r\n" +
		enlace + "\r\n\r\n" +
		"Si no lo pediste, ignora este correo: tu contraseña no cambia.\r\n"
	e := html.EscapeString(enlace)
	cuerpoHTML := `<!doctype html><html lang="es"><body style="margin:0;padding:24px;background:#f4f6fb;font-family:Arial,Helvetica,sans-serif;color:#1f2937">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" width="480" cellpadding="0" cellspacing="0" style="max-width:480px;background:#ffffff;border-radius:12px;padding:32px">
<tr><td>
<h1 style="margin:0 0 16px;font-size:22px;color:#1d4ed8">Jobsy</h1>
<p style="margin:0 0 12px;font-size:15px;line-height:1.5">Recibimos una solicitud para restablecer tu contraseña.</p>
<p style="margin:0 0 24px;font-size:15px;line-height:1.5">Pulsa el botón para crear una nueva. El enlace vence en 1 hora.</p>
<p style="margin:0 0 24px"><a href="` + e + `" style="display:inline-block;background:#1d4ed8;color:#ffffff;text-decoration:none;padding:12px 24px;border-radius:8px;font-weight:bold">Restablecer contraseña</a></p>
<p style="margin:0 0 8px;font-size:13px;color:#6b7280">Si el botón no funciona, copia este enlace en tu navegador:</p>
<p style="margin:0 0 24px;font-size:13px;word-break:break-all"><a href="` + e + `" style="color:#1d4ed8">` + e + `</a></p>
<p style="margin:0;font-size:13px;color:#6b7280">Si no lo pediste, ignora este correo: tu contraseña no cambia.</p>
</td></tr></table>
</td></tr></table>
</body></html>`
	return c.Enviar(para, "Restablece tu contraseña de Jobsy", texto, cuerpoHTML)
}

// Enviar manda un correo multipart (texto + HTML) a una sola direccion.
func (c *Correo) Enviar(para, asunto, texto, cuerpoHTML string) error {
	if c.host == "" {
		if c.dev {
			slog.Warn("SMTP sin configurar; el correo no se envia", "para", para, "asunto", asunto, "cuerpo", texto)
			return nil
		}
		return fmt.Errorf("SMTP sin configurar (MID_SMTP_HOST)")
	}
	var auth smtp.Auth
	if c.usuario != "" {
		auth = smtp.PlainAuth("", c.usuario, c.clave, c.host)
	}
	return smtp.SendMail(net.JoinHostPort(c.host, c.puerto), auth, c.remitente, []string{para},
		[]byte(armarMensaje(c.remitente, para, asunto, texto, cuerpoHTML)))
}

const separadorMIME = "jobsy-alternativa-7f3a"

// armarMensaje compone las cabeceras y el cuerpo multipart/alternative.
func armarMensaje(de, para, asunto, texto, cuerpoHTML string) string {
	return "From: " + de + "\r\n" +
		"To: " + para + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("utf-8", asunto) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/alternative; boundary=" + separadorMIME + "\r\n\r\n" +
		"--" + separadorMIME + "\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + texto + "\r\n" +
		"--" + separadorMIME + "\r\n" +
		"Content-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + cuerpoHTML + "\r\n" +
		"--" + separadorMIME + "--\r\n"
}
