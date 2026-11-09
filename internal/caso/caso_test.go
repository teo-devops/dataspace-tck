// SPDX-License-Identifier: Apache-2.0

package caso

import (
	"strings"
	"testing"
)

func TestLaEvidenciaNoLlevaSecretosNiTokens(t *testing.T) {
	cx := NuevoContexto(nil, []string{"clave-de-api-123"})
	cx.Secreto("token-opaco-xyz")
	cx.Anota("step", "X-Api-Key: %s | edr: {\"access_token\":\"%s\"} | opaco %s",
		"clave-de-api-123",
		"eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ4In0.c2lnbmF0dXJh",
		"token-opaco-xyz")
	d := cx.TomaEvidencia()[0].Detalle
	for _, s := range []string{"clave-de-api-123", "eyJhbGci", "token-opaco-xyz"} {
		if strings.Contains(d, s) {
			t.Fatalf("la evidencia filtra %q: %s", s, d)
		}
	}
}

func TestLaEvidenciaTapaLosJWTAunqueEstenCortados(t *testing.T) {
	casos := map[string]string{
		"entero":        `{"value":"eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ4In0.firma"}`,
		"sin firma":     `{"value":"eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ4In0`,
		"solo cabeza":   `{"value":"eyJhbGciOiJSUzI1NiJ9`,
		"a media parte": `{"value":"eyJhbGciOiJSUzI1NiJ9.eyJzdW…`,
	}
	for nombre, texto := range casos {
		c := &Contexto{}
		c.Anota("step", "%s", texto)
		if d := c.evidencia[0].Detalle; strings.Contains(d, "eyJ") {
			t.Errorf("%s: %s", nombre, d)
		}
	}
}
