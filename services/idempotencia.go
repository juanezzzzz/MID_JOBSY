package services

import (
	"sync"
	"time"
)

// Idempotencia recuerda la respuesta de una operacion de dinero por su clave
// (Idempotency-Key), para que un reintento, un doble clic o dos pestanas no
// cobren dos veces: la misma clave devuelve la misma respuesta, y si la
// primera aun esta en curso la segunda la espera.
//
// Solo se recuerdan los exitos: un error deja la clave libre para reintentar.
//
// shortcut: vive en memoria del proceso, como el bloqueo del monedero; con
// varias instancias del MID hace falta guardarla en la base (tabla con TTL).
type Idempotencia struct {
	ttl      time.Duration
	mu       sync.Mutex
	entradas map[string]*entradaIdem
}

type entradaIdem struct {
	listo  chan struct{}
	valor  any
	err    error
	expira time.Time
}

// NuevaIdempotencia crea el registro de claves con la vigencia dada.
func NuevaIdempotencia(ttl time.Duration) *Idempotencia {
	return &Idempotencia{ttl: ttl, entradas: map[string]*entradaIdem{}}
}

// Ejecutar corre fn una sola vez por clave mientras dure la vigencia. Con
// clave vacia corre siempre (clientes que no la envian).
func (r *Idempotencia) Ejecutar(clave string, fn func() (any, error)) (any, error) {
	if clave == "" {
		return fn()
	}
	ahora := time.Now()
	r.mu.Lock()
	for k, e := range r.entradas {
		if !e.expira.IsZero() && ahora.After(e.expira) {
			delete(r.entradas, k)
		}
	}
	if e, ok := r.entradas[clave]; ok {
		r.mu.Unlock()
		<-e.listo
		return e.valor, e.err
	}
	e := &entradaIdem{listo: make(chan struct{})}
	r.entradas[clave] = e
	r.mu.Unlock()

	e.valor, e.err = fn()
	r.mu.Lock()
	if e.err != nil {
		delete(r.entradas, clave)
	} else {
		e.expira = time.Now().Add(r.ttl)
	}
	r.mu.Unlock()
	close(e.listo)
	return e.valor, e.err
}

// Cerrojos entrega un mutex por clave (por ejemplo, por pedido) para
// serializar operaciones que leen un estado y luego actuan sobre el.
//
// shortcut: en memoria, valido con una sola instancia del MID.
type Cerrojos struct {
	mu sync.Mutex
	m  map[string]*sync.Mutex
}

// De devuelve el mutex de la clave, creandolo si no existe.
func (c *Cerrojos) De(clave string) *sync.Mutex {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]*sync.Mutex{}
	}
	l, ok := c.m[clave]
	if !ok {
		l = &sync.Mutex{}
		c.m[clave] = l
	}
	return l
}
