// SPDX-License-Identifier: Apache-2.0

package identidad

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	ContextoDCP = "https://w3id.org/dspace-dcp/v1.0/dcp.jsonld"
	ContextoVC2 = "https://www.w3.org/ns/credentials/v2"
)

// Participante es la identidad del TCK durante UNA ejecucion.
type Participante struct {
	ID   string // identificador de ejecucion; va en la ruta del DID
	DID  string
	Base string // URL publica bajo la que se sirve: <publica>/tck/<id>
	Kid  string
	cl   *Clave
	res  *Resolutor

	// DSP lo pone la contraparte: el TCK recibe aqui los mensajes del proveedor.
	DSP http.Handler
	// Proveedor lo pone el TCK proveedor: peticiones DSP de un consumidor bajo
	// prueba y descargas de su dato.
	Proveedor http.Handler

	mu        sync.Mutex
	accesos   map[string]string // token de acceso -> a quien se le dio
	cartera   []Credencial
	vacia     bool // presentar sin credenciales (casos negativos)
	consultas []Consulta
	entregas  map[string]chan Entrega // holderPid -> entrega del emisor
}

// Credencial guardada en la cartera: el JWT tal cual lo emitio el emisor.
type Credencial struct {
	Tipo    string   // el tipo concreto (MembershipCredential), no VerifiableCredential
	Tipos   []string // todos los `type` de la credencial firmada
	Formato string
	JWT     string
}

// tiposDe lee los tipos de la credencial firmada. No se usa el
// `credentialType` del CredentialMessage: el emisor de EDC 1.0 pone ahi el
// primer tipo, que es siempre VerifiableCredential.
func tiposDe(jwt string) []string {
	j, err := Decodifica(jwt)
	if err != nil {
		return nil
	}
	t := j.Claims["type"]
	if vc, ok := j.Claims["vc"].(map[string]any); ok {
		t = vc["type"]
	}
	var out []string
	switch v := t.(type) {
	case string:
		out = append(out, v)
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// Consulta de presentacion recibida: queda como evidencia.
type Consulta struct {
	Verificador string
	Ambitos     []string
	Firma       string // "verified", o por que no
	Entregadas  int
}

// Entrega del emisor por el Credential Issuance Protocol.
type Entrega struct {
	Estado string
	Motivo string
	Tipos  []string
}

// Nuevo crea un participante con clave y DID nuevos. `publica` es la URL por la
// que los conectores llegan al TCK (p. ej. http://172.18.0.1:18090).
func Nuevo(publica string) (*Participante, error) {
	u, err := url.Parse(strings.TrimRight(publica, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("`tck.public` is not a URL: %q", publica)
	}
	cl, err := NuevaClave()
	if err != nil {
		return nil, err
	}
	id := strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(Aleatorio(9)))
	did := "did:web:" + strings.ReplaceAll(u.Host, ":", "%3A")
	if p := strings.Trim(u.Path, "/"); p != "" {
		did += ":" + strings.ReplaceAll(p, "/", ":")
	}
	did += ":tck:" + id
	return &Participante{
		ID: id, DID: did, Base: u.String() + "/tck/" + id, Kid: did + "#key-1", cl: cl,
		accesos: map[string]string{}, entregas: map[string]chan Entrega{},
	}, nil
}

// Documento DID. La clave va tambien en capabilityInvocation: EDC exige que el
// kid del token autofirmado este listado ahi (CapabilityInvocationValidationRule).
func (p *Participante) Documento() map[string]any {
	return map[string]any{
		"@context": []string{"https://www.w3.org/ns/did/v1"},
		"id":       p.DID,
		"verificationMethod": []map[string]any{{
			"id": p.Kid, "type": "JsonWebKey2020", "controller": p.DID, "publicKeyJwk": p.cl.JWK(),
		}},
		"authentication":       []string{p.Kid},
		"assertionMethod":      []string{p.Kid},
		"capabilityInvocation": []string{p.Kid},
		"service": []map[string]any{{
			"id": p.DID + "#credential-service", "type": "CredentialService", "serviceEndpoint": p.Base + "/cs",
		}},
	}
}

// TokenAutoemitido para `aud`: iss = sub = el DID del TCK, y un token de acceso
// nuevo que solo `aud` conoce y que le abre la cartera.
func (p *Participante) TokenAutoemitido(aud string) (string, error) {
	acceso := Aleatorio(24)
	p.mu.Lock()
	p.accesos[acceso] = aud
	p.mu.Unlock()
	ahora := time.Now().Unix()
	return p.cl.Firma(p.Kid, map[string]any{
		"iss": p.DID, "sub": p.DID, "aud": aud, "jti": Aleatorio(12),
		"iat": ahora, "nbf": ahora, "exp": ahora + 300, "token": acceso,
	})
}

// FirmaJWT firma claims arbitrarios con la clave del participante (p. ej. para
// resolver un reto de control con el propio DID).
func (p *Participante) FirmaJWT(claims map[string]any) (string, error) {
	return p.cl.Firma(p.Kid, claims)
}

// PresentaVacia hace que las siguientes presentaciones no lleven credenciales.
func (p *Participante) PresentaVacia(v bool) {
	p.mu.Lock()
	p.vacia = v
	p.mu.Unlock()
}

func (p *Participante) Credenciales() []Credencial {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Credencial(nil), p.cartera...)
}

// Consultas devuelve y vacia las consultas de presentacion recibidas.
func (p *Participante) Consultas() []Consulta {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.consultas
	p.consultas = nil
	return c
}

// presentacion: VP VC 2.0 envuelta, como la genera IdentityHub
// (JwtEnvelopedPresentationGenerator): un JWT con la VP y otro que la envuelve.
func (p *Participante) presentacion(aud string, vcs []Credencial) (string, error) {
	envueltas := make([]map[string]string, 0, len(vcs))
	for _, c := range vcs {
		envueltas = append(envueltas, map[string]string{
			"@context": ContextoVC2, "id": "data:application/vc+jwt," + c.JWT, "type": "EnvelopedVerifiableCredential",
		})
	}
	ahora := time.Now().Unix()
	base := map[string]any{"iss": p.DID, "sub": p.DID, "aud": aud, "iat": ahora, "exp": ahora + 300, "jti": Aleatorio(12)}
	vp := map[string]any{"@context": []string{ContextoVC2}, "type": "VerifiablePresentation", "holder": p.DID, "verifiableCredential": envueltas}
	for k, v := range base {
		vp[k] = v
	}
	interior, err := p.cl.Firma(p.Kid, vp)
	if err != nil {
		return "", err
	}
	sobre := map[string]any{"@context": []string{ContextoVC2}, "type": "EnvelopedVerifiablePresentation", "id": "data:application/vp+jwt," + interior}
	for k, v := range base {
		sobre[k] = v
	}
	return p.cl.Firma(p.Kid, sobre)
}

// ------------------------------------------------------------------- HTTP

// Sirve atiende /tck/<id>/... para este participante.
func (p *Participante) Sirve(w http.ResponseWriter, r *http.Request, resto string) {
	switch {
	case r.Method == http.MethodGet && resto == "did.json":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(p.Documento())
	case r.Method == http.MethodPost && resto == "cs/presentations/query":
		p.consulta(w, r)
	case r.Method == http.MethodPost && resto == "cs/credentials":
		p.almacena(w, r)
	case p.Proveedor != nil && esDelProveedor(resto):
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + resto
		p.Proveedor.ServeHTTP(w, r2)
	case strings.HasPrefix(resto, "dsp/") && p.DSP != nil:
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + strings.TrimPrefix(resto, "dsp/")
		p.DSP.ServeHTTP(w, r2)
	default:
		http.NotFound(w, r)
	}
}

// esDelProveedor: abre un proceso nuevo (el TCK es el proveedor), lleva un
// providerPid del TCK, o es una descarga. Los callbacks de procesos en los que
// el TCK es consumidor llevan SU consumerPid y van a la contraparte.
func esDelProveedor(resto string) bool {
	switch strings.TrimPrefix(resto, "dsp/") {
	case "catalog/request", "negotiations/request", "transfers/request", ".well-known/dspace-version":
		return true
	}
	return strings.HasPrefix(resto, "data/") || strings.HasPrefix(resto, "sink/") || strings.HasPrefix(resto, "dsp/negotiations/urn:uuid:tckp-") ||
		strings.HasPrefix(resto, "dsp/transfers/urn:uuid:tckp-")
}

// autoriza valida el token autofirmado de quien llama al servicio de
// credenciales: tiene que ir dirigido al TCK y llevar un token de acceso que el
// TCK haya entregado. La firma se verifica si su DID es resoluble desde aqui.
func (p *Participante) autoriza(r *http.Request, res *Resolutor) (*JWT, string, error) {
	cab := r.Header.Get("Authorization")
	if !strings.HasPrefix(cab, "Bearer ") {
		return nil, "", errors.New("no Bearer token")
	}
	j, err := Decodifica(strings.TrimPrefix(cab, "Bearer "))
	if err != nil {
		return nil, "", err
	}
	if j.Cadena("iss") == "" || j.Cadena("iss") != j.Cadena("sub") {
		return nil, "", errors.New("iss and sub must match")
	}
	dirigido := false
	for _, a := range j.Audiencia() {
		dirigido = dirigido || a == p.DID
	}
	if !dirigido {
		return nil, "", fmt.Errorf("aud %v is not the TCK", j.Audiencia())
	}
	p.mu.Lock()
	_, conocido := p.accesos[j.Cadena("token")]
	p.mu.Unlock()
	if !conocido {
		return nil, "", errors.New("unknown access token")
	}
	firma := "verified"
	if pub, err := res.ClavePublica(r.Context(), j.Kid()); err != nil {
		firma = "not verified: " + err.Error()
	} else if err := j.Verifica(pub); err != nil {
		return nil, "", err
	}
	return j, firma, nil
}

func (p *Participante) consulta(w http.ResponseWriter, r *http.Request) {
	j, firma, err := p.autoriza(r, p.res)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	var q struct {
		Scope []string `json:"scope"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&q)
	p.mu.Lock()
	var vcs []Credencial
	if !p.vacia {
		for _, c := range p.cartera {
			if pedida(q.Scope, c.Tipo) {
				vcs = append(vcs, c)
			}
		}
	}
	p.consultas = append(p.consultas, Consulta{Verificador: j.Cadena("iss"), Ambitos: q.Scope, Firma: firma, Entregadas: len(vcs)})
	p.mu.Unlock()
	vp, err := p.presentacion(j.Cadena("iss"), vcs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"@context": []string{ContextoDCP}, "type": "PresentationResponseMessage", "presentation": []string{vp},
	})
}

// pedida: el ambito DCP es `<alias>:<Tipo>:read`. Sin ambitos, todo.
func pedida(ambitos []string, tipo string) bool {
	if len(ambitos) == 0 {
		return true
	}
	for _, a := range ambitos {
		partes := strings.Split(a, ":")
		if len(partes) >= 2 && partes[len(partes)-2] == tipo {
			return true
		}
	}
	return false
}

func (p *Participante) almacena(w http.ResponseWriter, r *http.Request) {
	if _, _, err := p.autoriza(r, p.res); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	var m struct {
		HolderPid   string `json:"holderPid"`
		Status      string `json:"status"`
		Reason      string `json:"rejectionReason"`
		Credentials []struct {
			CredentialType string `json:"credentialType"`
			Payload        string `json:"payload"`
			Format         string `json:"format"`
		} `json:"credentials"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&m); err != nil {
		http.Error(w, "CredentialMessage ilegible: "+err.Error(), http.StatusBadRequest)
		return
	}
	e := Entrega{Estado: m.Status, Motivo: m.Reason}
	p.mu.Lock()
	for _, c := range m.Credentials {
		cr := Credencial{Tipo: c.CredentialType, Tipos: tiposDe(c.Payload), Formato: c.Format, JWT: c.Payload}
		for _, t := range cr.Tipos {
			if t != "VerifiableCredential" {
				cr.Tipo = t
			}
		}
		p.cartera = append(p.cartera, cr)
		e.Tipos = append(e.Tipos, cr.Tipo)
	}
	ch := p.entregas[m.HolderPid]
	p.mu.Unlock()
	if ch != nil {
		select {
		case ch <- e:
		default:
		}
	}
	w.WriteHeader(http.StatusOK)
}

// -------------------------------------------------------------- emision

// PideCredenciales ejecuta el Credential Issuance Protocol contra el emisor y
// espera a que entregue. `definiciones` son los ids de CredentialDefinition.
func (p *Participante) PideCredenciales(ctx context.Context, res *Resolutor, emisor string, definiciones []string, cliente *http.Client) (Entrega, error) {
	doc, err := res.Documento(ctx, emisor)
	if err != nil {
		return Entrega{}, fmt.Errorf("issuer DID: %w", err)
	}
	ep := Servicio(doc, "IssuerService")
	if ep == "" {
		return Entrega{}, fmt.Errorf("the issuer DID declares no IssuerService service")
	}
	tok, err := p.TokenAutoemitido(emisor)
	if err != nil {
		return Entrega{}, err
	}
	pid := "tck-" + Aleatorio(8)
	ch := make(chan Entrega, 1)
	p.mu.Lock()
	p.entregas[pid] = ch
	p.mu.Unlock()

	creds := make([]map[string]string, 0, len(definiciones))
	for _, d := range definiciones {
		creds = append(creds, map[string]string{"id": d})
	}
	cuerpo, _ := json.Marshal(map[string]any{
		"@context": []string{ContextoDCP}, "type": "CredentialRequestMessage", "holderPid": pid, "credentials": creds,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, res.Reescribe(strings.TrimRight(ep, "/")+"/credentials"), strings.NewReader(string(cuerpo)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := cliente.Do(req)
	if err != nil {
		return Entrega{}, err
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return Entrega{}, fmt.Errorf("the issuer rejected the request: HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	select {
	case e := <-ch:
		if e.Estado != "ISSUED" {
			return e, fmt.Errorf("the issuer answered %s: %s", e.Estado, e.Motivo)
		}
		return e, nil
	case <-time.After(60 * time.Second):
		return Entrega{}, errors.New("the issuer accepted the request but delivered nothing within 60 s: can it reach the TCK's credential service?")
	case <-ctx.Done():
		return Entrega{}, ctx.Err()
	}
}

// Servicio devuelve el serviceEndpoint del primer servicio de ese tipo.
func Servicio(doc map[string]any, tipo string) string {
	ss, _ := doc["service"].([]any)
	for _, s := range ss {
		m, _ := s.(map[string]any)
		if m["type"] == tipo {
			if ep, ok := m["serviceEndpoint"].(string); ok {
				return ep
			}
		}
	}
	return ""
}
