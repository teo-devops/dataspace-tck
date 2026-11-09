// SPDX-License-Identifier: Apache-2.0

package identidad

import "testing"

// En VC-JWT el sujeto puede ir solo en `sub`: un verificador que no lo mire
// rechaza credenciales validas.
func TestSujetoDeUnaVCJWT(t *testing.T) {
	casos := []struct {
		nombre string
		claims map[string]any
		quiere string
	}{
		{"id en la credencial", map[string]any{"sub": "did:b", "credentialSubject": map[string]any{"id": "did:a"}}, "did:a"},
		{"VC-JWT, id solo en sub", map[string]any{"sub": "did:b", "vc": map[string]any{"credentialSubject": map[string]any{"tipo": "full"}}}, "did:b"},
		{"lista sin id", map[string]any{"sub": "did:b", "credentialSubject": []any{map[string]any{"tipo": "full"}}}, "did:b"},
		{"nada", map[string]any{}, ""},
	}
	for _, c := range casos {
		if got := sujeto(&JWT{Claims: c.claims}); got != c.quiere {
			t.Errorf("%s: %q, quiero %q", c.nombre, got, c.quiere)
		}
	}
}
