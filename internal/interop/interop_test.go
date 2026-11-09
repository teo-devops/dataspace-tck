// SPDX-License-Identifier: Apache-2.0

package interop

import (
	"testing"

	"github.com/teo-devops/dataspace-tck/internal/identidad"
)

func TestRechazoDeDestino(t *testing.T) {
	casos := map[string]bool{
		"el destino no está permitido":           true,
		"Destination NOT ALLOWED by data plane":  true,
		"":                                       false,
		"timeout hablando con el plano de datos": false,
	}
	for det, quiere := range casos {
		if got := rechazoDeDestino(det); got != quiere {
			t.Errorf("rechazoDeDestino(%q) = %v", det, got)
		}
	}
}

// Las dos formas de una credencial: VC 2.0 con los claims en la raiz, y VC 1.1
// con ellos dentro de `vc`. Un sujeto mal leido da por buena una credencial ajena.
func TestSujetoDe(t *testing.T) {
	casos := []struct {
		nombre string
		claims map[string]any
		quiere string
	}{
		{"raiz", map[string]any{"credentialSubject": map[string]any{"id": "did:a"}, "sub": "did:b"}, "did:a"},
		{"dentro de vc", map[string]any{"vc": map[string]any{"credentialSubject": map[string]any{"id": "did:a"}}}, "did:a"},
		{"lista", map[string]any{"credentialSubject": []any{map[string]any{"id": "did:a"}}}, "did:a"},
		{"lista vacia cae a sub", map[string]any{"credentialSubject": []any{}, "sub": "did:b"}, "did:b"},
		{"solo sub", map[string]any{"sub": "did:b"}, "did:b"},
		{"VC-JWT: el id va en sub", map[string]any{"sub": "did:b", "vc": map[string]any{"credentialSubject": map[string]any{"membershipType": "full"}}}, "did:b"},
		{"lista sin id cae a sub", map[string]any{"sub": "did:b", "credentialSubject": []any{map[string]any{"membershipType": "full"}}}, "did:b"},
		{"nada", map[string]any{}, ""},
	}
	for _, c := range casos {
		if got := sujetoDe(&identidad.JWT{Claims: c.claims}); got != c.quiere {
			t.Errorf("%s: %q, quiero %q", c.nombre, got, c.quiere)
		}
	}
}

func TestEmisorDe(t *testing.T) {
	casos := []struct {
		claims map[string]any
		quiere string
	}{
		{map[string]any{"iss": "did:i", "issuer": "did:otro"}, "did:i"},
		{map[string]any{"issuer": "did:i"}, "did:i"},
		{map[string]any{"issuer": map[string]any{"id": "did:i"}}, "did:i"},
		{map[string]any{}, ""},
	}
	for _, c := range casos {
		if got := emisorDe(&identidad.JWT{Claims: c.claims}); got != c.quiere {
			t.Errorf("emisorDe(%v) = %q", c.claims, got)
		}
	}
}

func TestLeeEDR(t *testing.T) {
	casos := []struct{ nombre, cuerpo, endpoint, token string }{
		{"EDC", `{"endpoint":"http://p","endpointProperties":[{"name":"access_token","value":"t"}]}`, "http://p", "t"},
		{"EDC con namespace", `{"endpoint":"http://p","endpointProperties":[{"name":"https://w3id.org/edc/v0.0.1/ns/authorization","value":"t"}]}`, "http://p", "t"},
		{"DPS envuelta", `{"id":"f","state":"STARTED","dataAddress":{"endpoint":"http://p","endpointProperties":[{"name":"authType","value":"bearer"},{"name":"authorization","value":"t"}]}}`, "http://p", "t"},
	}
	for _, c := range casos {
		e, tok, err := leeEDR([]byte(c.cuerpo))
		if err != nil || e != c.endpoint || tok != c.token {
			t.Errorf("%s: %q %q %v", c.nombre, e, tok, err)
		}
	}
	for _, malo := range []string{`no json`, `{"endpoint":"http://p"}`, `{"dataAddress":{"endpoint":"http://p","endpointProperties":[{"name":"otra","value":"t"}]}}`} {
		if _, _, err := leeEDR([]byte(malo)); err == nil {
			t.Errorf("%s: tenia que fallar", malo)
		}
	}
}
