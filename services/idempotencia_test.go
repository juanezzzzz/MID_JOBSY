package services

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Dos peticiones simultaneas con la misma clave cobran una sola vez y reciben lo mismo.
func TestIdempotenciaMismaClaveUnSoloCobro(t *testing.T) {
	r := NuevaIdempotencia(time.Hour)
	var cobros int32
	var wg sync.WaitGroup
	res := make([]any, 10)
	for i := range res {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res[i], _ = r.Ejecutar("u1|pedidos|k", func() (any, error) {
				time.Sleep(20 * time.Millisecond)
				return int(atomic.AddInt32(&cobros, 1)), nil
			})
		}(i)
	}
	wg.Wait()
	if cobros != 1 {
		t.Fatalf("se cobro %d veces", cobros)
	}
	for _, v := range res {
		if v != 1 {
			t.Fatalf("respuestas distintas: %v", res)
		}
	}
}

// Un error libera la clave para reintentar; sin clave no hay memoria.
func TestIdempotenciaErrorYSinClave(t *testing.T) {
	r := NuevaIdempotencia(time.Hour)
	if _, err := r.Ejecutar("k", func() (any, error) { return nil, errors.New("fallo") }); err == nil {
		t.Fatal("se esperaba el error")
	}
	if v, _ := r.Ejecutar("k", func() (any, error) { return 2, nil }); v != 2 {
		t.Fatal("tras un error la clave debe poder reintentarse")
	}
	n := 0
	for i := 0; i < 2; i++ {
		r.Ejecutar("", func() (any, error) { n++; return nil, nil })
	}
	if n != 2 {
		t.Fatal("sin clave la operacion corre siempre")
	}
}

// El cerrojo por pedido serializa: el segundo reembolso ve el estado ya cambiado.
func TestCerrojosSerializanPorClave(t *testing.T) {
	var c Cerrojos
	estado := "pagado"
	var reembolsos int32
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := c.De("7")
			l.Lock()
			defer l.Unlock()
			if estado == "pagado" {
				time.Sleep(5 * time.Millisecond)
				atomic.AddInt32(&reembolsos, 1)
				estado = "reembolsado"
			}
		}()
	}
	wg.Wait()
	if reembolsos != 1 {
		t.Fatalf("se reembolso %d veces", reembolsos)
	}
}
