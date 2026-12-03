package controllers

import (
	"net"
	"net/http/httptest"
	"testing"
)

func TestIPClienteSoloCreeAProxiesPropios(t *testing.T) {
	_, caddy, _ := net.ParseCIDR("172.16.0.0/12")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.9:5000"
	r.Header.Set("X-Forwarded-For", "10.9.0.1")
	if ip := ipCliente(r, nil); ip != "203.0.113.9" {
		t.Fatalf("sin proxies confiables debe ignorar la cabecera: %s", ip)
	}
	if ip := ipCliente(r, []*net.IPNet{caddy}); ip != "203.0.113.9" {
		t.Fatalf("un cliente directo no es un proxy confiable: %s", ip)
	}
	r.RemoteAddr = "172.18.0.5:5000"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 198.51.100.7")
	if ip := ipCliente(r, []*net.IPNet{caddy}); ip != "198.51.100.7" {
		t.Fatalf("detras del proxy vale la IP que anadio el proxy (la ultima): %s", ip)
	}
}
