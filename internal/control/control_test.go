// SPDX-License-Identifier: Apache-2.0

package control

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/plan"
)

func planDe(t *testing.T, s string) *plan.Plan {
	p, err := plan.Lee(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRetoPorFirmaYAutorizacion(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.Handle("/tck/", identidad.Rutas())
	res := identidad.NuevoResolutor(true, nil, srv.Client())
	empresa, _ := identidad.Nuevo(srv.URL)
	identidad.Alta(empresa, res)
	defer identidad.Baja(empresa)

	g := NuevoRegistro("https://tck.example")
	ctx := context.Background()
	r, _ := g.Reta(empresa.DID)
	firma := func(nonce, aud string) string {
		j, _ := empresa.FirmaJWT(map[string]any{"iss": empresa.DID, "nonce": nonce, "aud": aud, "exp": time.Now().Add(time.Minute).Unix()})
		return j
	}
	if _, err := g.Comprueba(ctx, res, r.ID, firma("otro", "https://tck.example")); err == nil {
		t.Fatal("acepto un nonce que no es el reto")
	}
	if _, err := g.Comprueba(ctx, res, r.ID, firma(r.Valor, "https://otro.example")); err == nil {
		t.Fatal("acepto un aud que no es el servicio")
	}
	p, err := g.Comprueba(ctx, res, r.ID, firma(r.Valor, "https://tck.example"))
	if err != nil {
		t.Fatalf("firma valida rechazada: %v", err)
	}
	if _, err := g.Comprueba(ctx, res, r.ID, firma(r.Valor, "https://tck.example")); err == nil {
		t.Fatal("un reto se puede usar dos veces")
	}

	host := strings.TrimPrefix(srv.URL, "http://")
	host = host[:strings.Index(host, ":")]
	ok := planDe(t, `{"niveles":["contraparte"],"proveedor":{"id":"`+empresa.DID+`","dsp":"http://`+host+`:1/dsp"}}`)
	ok.Config[ClaveDestinos] = "victima.example" // un plan no se amplia los destinos PUSH
	if err := g.Autoriza(ok, p.Token); err != nil {
		t.Fatalf("plan contra el host del DID rechazado: %v", err)
	}
	if d := ok.Config[ClaveDestinos]; strings.Contains(d, "victima") || !strings.Contains(d, host) {
		t.Fatalf("destinos PUSH = %q; deberian ser los hosts del DID", d)
	}
	ajeno := planDe(t, `{"niveles":["contraparte"],"proveedor":{"id":"`+empresa.DID+`","dsp":"http://victima.example/dsp"}}`)
	if err := g.Autoriza(ajeno, p.Token); err == nil {
		t.Fatal("autorizo un plan contra un host que el DID no declara")
	}
	otroDID := planDe(t, `{"niveles":["contraparte"],"proveedor":{"id":"did:web:otra.example","dsp":"http://`+host+`:1/dsp"}}`)
	if err := g.Autoriza(otroDID, p.Token); err == nil {
		t.Fatal("autorizo probar un DID sin prueba de control")
	}
	if err := g.Autoriza(planDe(t, `{"niveles":["interop"]}`), ""); err == nil {
		t.Fatal("sin permiso solo deberia valer el nivel protocolo")
	}
	sondeo := planDe(t, `{"niveles":["protocolo"],"proveedor":{"dsp":"https://cualquiera.example/dsp"}}`)
	if err := g.Autoriza(sondeo, ""); err != nil {
		t.Fatalf("el sondeo anonimo de protocolo deberia permitirse: %v", err)
	}
	_ = caso.Protocolo
}

func TestRetoPorServicioEnElDID(t *testing.T) {
	g := NuevoRegistro("https://tck.example")
	var reto string
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	did := "did:web:" + strings.ReplaceAll(host, ":", "%3A") + ":empresa"
	mux.HandleFunc("/empresa/did.json", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"id": did, "service": []map[string]any{
			{"type": "CredentialService", "serviceEndpoint": "https://cs.empresa.example/api"},
			{"type": TipoServicio, "serviceEndpoint": reto},
		}})
	})
	r, _ := g.Reta(did)
	res := identidad.NuevoResolutor(true, nil, srv.Client())
	if _, err := g.Comprueba(context.Background(), res, r.ID, ""); err == nil {
		t.Fatal("acepto sin el reto publicado")
	}
	reto = r.Valor
	// El mismo resolutor: lo que el servicio hace de verdad. Con la cache sin
	// caducidad, el primer intento dejaba el documento sin reto para siempre.
	p, err := g.Comprueba(context.Background(), res, r.ID, "")
	if err != nil {
		t.Fatalf("reto publicado rechazado: %v", err)
	}
	if !Permitido("conector.empresa.example", p.Hosts) {
		t.Fatalf("un subdominio de un servicio declarado deberia permitirse: %v", p.Hosts)
	}
}

func TestPrefirmada(t *testing.T) {
	for u, quiere := range map[string]bool{
		"https://b.s3.eu-west-1.amazonaws.com/k?X-Amz-Signature=ab&X-Amz-Expires=600": true,
		"https://storage.googleapis.com/b/k?X-Goog-Signature=ab":                      true,
		"https://cuenta.blob.core.windows.net/c/k?sv=2024&sig=ab":                     true,
		"https://b.s3.amazonaws.com/k":                                                false, // sin firma
		"http://b.s3.amazonaws.com/k?X-Amz-Signature=ab":                              false, // sin TLS
		"https://victima.example/k?sig=ab":                                            false, // host desconocido
		"https://amazonaws.com.victima.example/k?sig=ab":                              false,
	} {
		pu, _ := url.Parse(u)
		if Prefirmada(pu) != quiere {
			t.Errorf("%s: %v", u, !quiere)
		}
	}
}
