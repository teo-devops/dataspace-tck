// SPDX-License-Identifier: Apache-2.0

package identidad

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestJWTFirmaYVerifica(t *testing.T) {
	cl, _ := NuevaClave()
	tok, err := cl.Firma("did:web:x#key-1", map[string]any{"iss": "did:web:x", "n": 1})
	if err != nil {
		t.Fatal(err)
	}
	jwk := map[string]any{}
	for k, v := range cl.JWK() {
		jwk[k] = v
	}
	pub, err := ClaveDeJWK(jwk)
	if err != nil {
		t.Fatal(err)
	}
	j, _ := Decodifica(tok)
	if err := j.Verifica(pub); err != nil {
		t.Fatalf("no verifica su propia firma: %v", err)
	}
	partes := strings.Split(tok, ".")
	otro, _ := Decodifica(partes[0] + "." + b64.EncodeToString([]byte(`{"iss":"did:web:y"}`)) + "." + partes[2])
	if otro.Verifica(pub) == nil {
		t.Fatal("verifica un JWT alterado")
	}
}

func TestDIDWebYSuURL(t *testing.T) {
	p, err := Nuevo("http://172.18.0.1:18090")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.DID, "did:web:172.18.0.1%3A18090:tck:") {
		t.Fatalf("DID inesperado: %s", p.DID)
	}
	u, _ := NuevoResolutor(true, nil, nil).URLDocumento(p.DID)
	if u != "http://172.18.0.1:18090/tck/"+p.ID+"/did.json" {
		t.Fatalf("URL del documento: %s", u)
	}
	doc := p.Documento()
	if inv, _ := doc["capabilityInvocation"].([]string); len(inv) != 1 || inv[0] != p.Kid {
		t.Fatal("la clave tiene que estar en capabilityInvocation (EDC lo exige)")
	}
}

// actor: un emisor o un verificador de mentira, con su propio did:web servido
// en el mismo servidor de pruebas.
type actor struct {
	did, kid  string
	cl        *Clave
	servicios []map[string]any
}

func nuevoActor(base, nombre string) *actor {
	cl, _ := NuevaClave()
	host := strings.TrimPrefix(base, "http://")
	did := "did:web:" + strings.ReplaceAll(host, ":", "%3A") + ":" + nombre
	return &actor{did: did, kid: did + "#key-1", cl: cl}
}

func (a *actor) documento() map[string]any {
	return map[string]any{
		"id":                   a.did,
		"verificationMethod":   []map[string]any{{"id": a.kid, "type": "JsonWebKey2020", "controller": a.did, "publicKeyJwk": a.cl.JWK()}},
		"capabilityInvocation": []string{a.kid},
		"service":              a.servicios,
	}
}

func (a *actor) token(aud, acceso string) string {
	ahora := time.Now().Unix()
	t, _ := a.cl.Firma(a.kid, map[string]any{"iss": a.did, "sub": a.did, "aud": aud, "iat": ahora, "exp": ahora + 60, "jti": Aleatorio(6), "token": acceso})
	return t
}

func TestEmisionYPresentacionDeExtremoAExtremo(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	res := NuevoResolutor(true, nil, srv.Client())

	tck, _ := Nuevo(srv.URL)
	Alta(tck, res)
	defer Baja(tck)
	mux.Handle("/tck/", Rutas())

	emisor := nuevoActor(srv.URL, "emisor")
	emisor.servicios = []map[string]any{{"id": emisor.did + "#issuer", "type": "IssuerService", "serviceEndpoint": srv.URL + "/emisor/issuance"}}
	proveedor := nuevoActor(srv.URL, "proveedor")
	mux.HandleFunc("/emisor/did.json", func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(emisor.documento()) })
	mux.HandleFunc("/proveedor/did.json", func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(proveedor.documento()) })

	// El emisor: verifica al holder como lo haria IdentityHub y le entrega una
	// credencial a su nombre en su Credential Service.
	mux.HandleFunc("/emisor/issuance/credentials", func(w http.ResponseWriter, r *http.Request) {
		j, err := Decodifica(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if err != nil {
			http.Error(w, err.Error(), 401)
			return
		}
		pub, err := res.ClavePublica(r.Context(), j.Kid())
		if err != nil || j.Verifica(pub) != nil || j.Audiencia()[0] != emisor.did {
			http.Error(w, "token del holder invalido", 401)
			return
		}
		var m struct {
			HolderPid string `json:"holderPid"`
		}
		json.NewDecoder(r.Body).Decode(&m)
		holder := j.Cadena("iss")
		vc, _ := emisor.cl.Firma(emisor.kid, map[string]any{
			"iss": emisor.did, "type": []string{"VerifiableCredential", "MembershipCredential"},
			"credentialSubject": map[string]any{"id": holder, "membershipStartDate": "2026-01-01T00:00:00Z"},
		})
		w.WriteHeader(201)
		go func() {
			doc, _ := res.Documento(context.Background(), holder)
			cuerpo, _ := json.Marshal(map[string]any{"type": "CredentialMessage", "holderPid": m.HolderPid, "status": "ISSUED",
				// Como EDC 1.0: credentialType es el PRIMER tipo, no el concreto.
				"credentials": []map[string]string{{"credentialType": "VerifiableCredential", "payload": vc, "format": "VC2_0_JOSE"}}})
			req, _ := http.NewRequest("POST", Servicio(doc, "CredentialService")+"/credentials", strings.NewReader(string(cuerpo)))
			req.Header.Set("Authorization", "Bearer "+emisor.token(holder, j.Cadena("token")))
			if resp, err := srv.Client().Do(req); err == nil {
				resp.Body.Close()
			}
		}()
	})

	ctx, cancela := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancela()
	e, err := tck.PideCredenciales(ctx, res, emisor.did, []string{"membership-def"}, srv.Client())
	if err != nil {
		t.Fatalf("emision: %v", err)
	}
	if len(e.Tipos) != 1 || len(tck.Credenciales()) != 1 {
		t.Fatalf("entrega inesperada: %+v", e)
	}

	// El proveedor: recibe el token autofirmado del TCK y va a por la VP.
	si, _ := tck.TokenAutoemitido(proveedor.did)
	j, _ := Decodifica(si)
	consulta := func(acceso string) *http.Response {
		req, _ := http.NewRequest("POST", tck.Base+"/cs/presentations/query",
			strings.NewReader(`{"type":"PresentationQueryMessage","scope":["org.eclipse.dspace.dcp.vc.type:MembershipCredential:read"]}`))
		req.Header.Set("Authorization", "Bearer "+proveedor.token(tck.DID, acceso))
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	if r := consulta("un-token-que-el-tck-no-dio"); r.StatusCode != 401 {
		t.Fatalf("con un token de acceso ajeno respondio %d", r.StatusCode)
	}
	r := consulta(j.Cadena("token"))
	if r.StatusCode != 200 {
		b, _ := io.ReadAll(r.Body)
		t.Fatalf("consulta: %d %s", r.StatusCode, b)
	}
	var pr struct {
		Presentation []string `json:"presentation"`
	}
	json.NewDecoder(r.Body).Decode(&pr)
	sobre, _ := Decodifica(pr.Presentation[0])
	tckPub, _ := res.ClavePublica(ctx, tck.Kid)
	if sobre.Cadena("type") != "EnvelopedVerifiablePresentation" || sobre.Verifica(tckPub) != nil {
		t.Fatal("la presentacion no es una VP envuelta firmada por el TCK")
	}
	vp, _ := Decodifica(strings.TrimPrefix(sobre.Cadena("id"), "data:application/vp+jwt,"))
	if vp.Cadena("holder") != tck.DID || vp.Verifica(tckPub) != nil {
		t.Fatal("VP interior incorrecta")
	}
	vcs, _ := vp.Claims["verifiableCredential"].([]any)
	if len(vcs) != 1 {
		t.Fatalf("la VP lleva %d credenciales", len(vcs))
	}
	id, _ := vcs[0].(map[string]any)["id"].(string)
	vc, _ := Decodifica(strings.TrimPrefix(id, "data:application/vc+jwt,"))
	emPub, _ := res.ClavePublica(ctx, emisor.kid)
	if vc.Verifica(emPub) != nil {
		t.Fatal("la credencial presentada no verifica con la clave del emisor")
	}
	if q := tck.Consultas(); len(q) != 1 || q[0].Firma != "verified" || q[0].Entregadas != 1 { // la rechazada no cuenta
		t.Fatalf("consultas registradas: %+v", q)
	}

	// Presentacion vacia: para los casos negativos.
	tck.PresentaVacia(true)
	r = consulta(j.Cadena("token"))
	json.NewDecoder(r.Body).Decode(&pr)
	sobre, _ = Decodifica(pr.Presentation[0])
	vp, _ = Decodifica(strings.TrimPrefix(sobre.Cadena("id"), "data:application/vp+jwt,"))
	if vcs, _ := vp.Claims["verifiableCredential"].([]any); len(vcs) != 0 {
		t.Fatal("en modo vacio entrego credenciales")
	}

	// Al darse de baja, el DID deja de resolverse.
	Baja(tck)
	if resp, _ := srv.Client().Get(tck.Base + "/did.json"); resp.StatusCode != 404 {
		t.Fatalf("tras la baja el DID sigue respondiendo %d", resp.StatusCode)
	}
}
