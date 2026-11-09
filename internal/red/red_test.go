// SPDX-License-Identifier: Apache-2.0

package red

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProhibida(t *testing.T) {
	casos := map[string]bool{
		"127.0.0.1":            true,
		"10.1.2.3":             true,
		"172.16.0.1":           true,
		"192.168.1.1":          true,
		"169.254.169.254":      true, // metadatos de la nube
		"100.100.100.200":      true, // metadatos en CGNAT
		"0.1.2.3":              true,
		"0.0.0.0":              true,
		"192.0.0.192":          true,
		"198.18.0.1":           true,
		"203.0.113.9":          true,
		"240.0.0.1":            true,
		"255.255.255.255":      true,
		"224.0.0.1":            true,
		"::1":                  true,
		"::":                   true,
		"fe80::1":              true,
		"fc00::1":              true,
		"ff02::1":              true,
		"::ffff:10.0.0.1":      true, // IPv4 mapeada
		"::ffff:169.254.1.1":   true,
		"64:ff9b::a00:1":       true, // NAT64 de 10.0.0.1
		"64:ff9b::a9fe:a9fe":   true, // NAT64 de 169.254.169.254
		"2002:a00:1::":         true, // 6to4 de 10.0.0.1
		"2001:db8::1":          true,
		"8.8.8.8":              false,
		"1.1.1.1":              false,
		"100.63.255.255":       false, // justo antes de CGNAT
		"100.128.0.0":          false, // justo despues
		"2606:4700:4700::1111": false,
		"64:ff9b::808:808":     false, // NAT64 de 8.8.8.8
		"2002:808:808::":       false, // 6to4 de 8.8.8.8
	}
	for dir, quiere := range casos {
		ip := net.ParseIP(dir)
		if ip == nil {
			t.Fatalf("%s no es una IP", dir)
		}
		if got := prohibida(ip); got != quiere {
			t.Errorf("prohibida(%s) = %v, quiero %v", dir, got, quiere)
		}
	}
	if !prohibida(nil) {
		t.Error("una direccion que no se entiende tiene que rechazarse")
	}
}

func TestControlaRechazaLoQueNoEsIP(t *testing.T) {
	Configura(false)
	if err := controla("tcp", "keycloak:8080", nil); !errors.Is(err, ErrDestinoProhibido) {
		t.Fatalf("err = %v", err)
	}
	if err := controla("tcp", "sin-puerto", nil); err == nil {
		t.Fatal("una direccion sin puerto no puede pasar")
	}
}

func TestGuardaCerradaPorDefecto(t *testing.T) {
	if permitePrivada {
		t.Fatal("la guarda tiene que nacer cerrada")
	}
}

// De punta a punta: el dialer real, tambien tras una redireccion a loopback.
func TestClienteNoLlegaALoopback(t *testing.T) {
	llegadas := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { llegadas++ }))
	defer srv.Close()

	Configura(false)
	defer Configura(false)
	if _, err := Cliente().Get(srv.URL); !errors.Is(err, ErrDestinoProhibido) {
		t.Fatalf("cerrada: err = %v", err)
	}
	if llegadas != 0 {
		t.Fatal("la peticion llego al servidor")
	}

	Configura(true)
	r, err := Cliente().Get(srv.URL)
	if err != nil {
		t.Fatalf("abierta: %v", err)
	}
	r.Body.Close()
	if llegadas != 1 {
		t.Fatalf("llegadas = %d", llegadas)
	}
}
