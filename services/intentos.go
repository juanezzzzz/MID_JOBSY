package services

import (
	"strings"
	"sync"
	"time"
)

const (
	// MaxIntentosLogin fallidos seguidos bloquean el correo durante BloqueoLogin.
	MaxIntentosLogin = 5
	BloqueoLogin     = 15 * time.Minute
)

// intentosLogin cuenta los fallos por correo, exista la cuenta o no: asi el
// bloqueo no revela que correos estan registrados.
//
// shortcut: en memoria del proceso (un reinicio lo borra y cada instancia
// cuenta aparte); el contador persistente va en credenciales.intentos_fallidos.
type intentosLogin struct {
	mu      sync.Mutex
	porMail map[string]*intento
}

type intento struct {
	fallos int
	hasta  time.Time
}

func clave(correo string) string { return strings.ToLower(strings.TrimSpace(correo)) }

// bloqueado dice si el correo sigue en espera tras demasiados fallos.
func (l *intentosLogin) bloqueado(correo string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, ok := l.porMail[clave(correo)]
	if !ok || i.hasta.IsZero() {
		return false
	}
	if time.Now().After(i.hasta) {
		delete(l.porMail, clave(correo))
		return false
	}
	return true
}

// fallo anota un intento fallido y bloquea al llegar al maximo.
func (l *intentosLogin) fallo(correo string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.porMail == nil {
		l.porMail = map[string]*intento{}
	}
	if len(l.porMail) > 100000 { // tope de memoria ante una rafaga de correos inventados
		for k, i := range l.porMail {
			if i.hasta.IsZero() || time.Now().After(i.hasta) { // se conservan los bloqueos vigentes
				delete(l.porMail, k)
			}
		}
	}
	i, ok := l.porMail[clave(correo)]
	if !ok {
		i = &intento{}
		l.porMail[clave(correo)] = i
	}
	i.fallos++
	if i.fallos >= MaxIntentosLogin {
		i.hasta = time.Now().Add(BloqueoLogin)
	}
}

// acierto reinicia la cuenta de fallos.
func (l *intentosLogin) acierto(correo string) {
	l.mu.Lock()
	delete(l.porMail, clave(correo))
	l.mu.Unlock()
}
