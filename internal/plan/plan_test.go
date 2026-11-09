// SPDX-License-Identifier: Apache-2.0

package plan

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/teo-devops/dataspace-tck/internal/caso"
)

// Un valor pegado con espacios alrededor se limpia; una URL que ni se puede
// leer rechaza el plan entero en vez de hacer «fallar» al conector.
func TestValoresLimpiosYURLsValidas(t *testing.T) {
	p, err := Lee(strings.NewReader(`{"proveedor":{"dsp":" http://provider-controlplane:8082/api/dsp/2025-1 ","id":" did:web:x "},"proveedor_tck":{"exige":[" A ","B"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Config["provider.dsp"] != "http://provider-controlplane:8082/api/dsp/2025-1" || p.Config["provider.id"] != "did:web:x" {
		t.Fatalf("sin limpiar: %q", p.Config)
	}
	if p.Config["tck_provider.requires"] != "A,B" {
		t.Fatalf("lista sin limpiar: %q", p.Config["tck_provider.requires"])
	}
	if _, err := Lee(strings.NewReader(`{"proveedor":{"dsp":"ht tp://x:1/dsp"}}`)); err == nil {
		t.Fatal("acepto una URL ilegible")
	}
	if _, err := Lee(strings.NewReader(`{"transferencia":{"edr":"http://x:8080/edr/{tp}"}}`)); err != nil {
		t.Fatalf("rechazo una plantilla valida: %v", err)
	}
}

func TestExpande(t *testing.T) {
	t.Setenv("TCK_API_KEY", `con"comillas`)
	t.Setenv("HOME_SECRETO", "no-se-toca")
	out, err := Expande([]byte(`{"a":"${TCK_API_KEY}","b":"${HOME_SECRETO}","c":"$TCK_API_KEY"}`))
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]string
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("no sigue siendo JSON: %v", err)
	}
	if v["a"] != `con"comillas` || v["b"] != "${HOME_SECRETO}" || v["c"] != "$TCK_API_KEY" {
		t.Fatalf("expansion: %v", v)
	}
	if _, err := Expande([]byte(`"${TCK_NO_EXISTE}"`)); err == nil || !strings.Contains(err.Error(), "TCK_NO_EXISTE") {
		t.Fatalf("una variable sin definir tiene que fallar: %v", err)
	}
}

// El servidor lee los planes con Lee: un plan ajeno nunca ve el entorno.
func TestLeeNoExpande(t *testing.T) {
	t.Setenv("TCK_API_KEY", "secreto")
	p, err := Lee(strings.NewReader(`{"conector":{"url":"${TCK_API_KEY}"}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range p.Config {
		if strings.Contains(v, "secreto") {
			t.Fatal("Lee no puede expandir el entorno")
		}
	}
}

// Un plan de v0.3, con claves y niveles en espanol, se lee igual que uno en
// ingles; si trae las dos formas de una clave, gana la inglesa.
func TestAliasDeV03(t *testing.T) {
	p, err := Lee(strings.NewReader(`{
		"nombre": "viejo", "niveles": ["protocolo", "integridad"],
		"proveedor": {"dsp": "http://p:1/dsp"},
		"consumidor": {"conductor": "edc-mgmt-v4", "gestion": "http://c:1/mgmt", "cabeceras": {"X-Api-Key": "k1"}},
		"transferencia": {"tipo": "HttpData-PULL", "edr": {"cabeceras": {"Authorization": "a1"}}},
		"push": {"destino": "propio", "camino": "conector"},
		"emisor": {"alta": {"oauth": {"cliente": "c", "secreto": "s"}}},
		"transfer": {"type": "HttpData-PUSH"}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Nombre != "viejo" || len(p.Niveles) != 2 || p.Niveles[0] != caso.Protocolo || p.Niveles[1] != caso.Integridad {
		t.Fatalf("nombre/niveles: %q %v", p.Nombre, p.Niveles)
	}
	quiero := map[string]string{
		"provider.dsp":                       "http://p:1/dsp",
		"consumer.driver":                    "edc-mgmt-v4",
		"consumer.management":                "http://c:1/mgmt",
		"consumer.headers.X-Api-Key":         "k1",
		"transfer.type":                      "HttpData-PUSH", // la inglesa gana
		"transfer.edr.headers.Authorization": "a1",
		"push.destination":                   "own",
		"push.path":                          "connector",
		"issuer.registration.oauth.client":   "c",
		"issuer.registration.oauth.secret":   "s",
	}
	for k, v := range quiero {
		if p.Config[k] != v {
			t.Errorf("%s = %q, quiero %q (config %v)", k, p.Config[k], v, p.Config)
		}
	}
	// Los secretos se reconocen tambien con su nombre nuevo.
	for _, s := range []string{"k1", "a1", "s"} {
		if !contieneStr(p.Secretos, s) {
			t.Errorf("%q no se trata como secreto", s)
		}
	}
}

func contieneStr(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
