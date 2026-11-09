// SPDX-License-Identifier: Apache-2.0

// Package sandbox: el emisor del dataspace de pruebas del TCK.
//
// Es lo que permite probar sin desplegar nada y sin pedir permiso a un
// operador: una empresa añade el DID de este emisor a los de confianza de su
// conector DE PRUEBAS, pide sus credenciales por el Credential Issuance
// Protocol desde su propio IdentityHub, y a partir de ahi su conector y el TCK
// se reconocen.
//
// Lo que NO es: una autoridad de confianza de ningun dataspace real. Emite a
// cualquiera que demuestre controlar su DID (el token autofirmado de la
// peticion lo demuestra), con validez corta, y cada credencial dice en su
// `name` que es del sandbox. Su clave vive en memoria: si el servicio se
// reinicia, las credenciales anteriores dejan de verificar, que en un sandbox
// es lo deseable.
package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

const (
	FormatoVC20 = "vc20-bssl/jwt"
	Validez     = 7 * 24 * time.Hour
	MaxPorHora  = 20
)

// Definicion de credencial: un id que piden los holders y lo que emite.
type Definicion struct {
	Tipo   string
	Sujeto func(holder string, ahora time.Time) map[string]any
}

// Definiciones por defecto: compatibles con las politicas del MVD de EDC
// (MembershipCredential con membershipStartDate; ManufacturerCredential con
// part_types), para que un escenario MVD funcione sin tocar sus politicas.
func DefinicionesMVD() map[string]Definicion {
	return map[string]Definicion{
		"membership-credential-def": {Tipo: "MembershipCredential", Sujeto: func(h string, t time.Time) map[string]any {
			desde := t.Add(-time.Minute).UTC().Format(time.RFC3339)
			return map[string]any{"id": h, "membershipType": "FullMember", "membershipStartDate": desde,
				"membership": map[string]any{"since": desde}}
		}},
		"manufacturer-credential-def": {Tipo: "ManufacturerCredential", Sujeto: func(h string, _ time.Time) map[string]any {
			return map[string]any{"id": h, "part_types": "non_critical"}
		}},
	}
}

type proceso struct {
	id, holderPid, holder, estado string
}

// Emisor del sandbox.
type Emisor struct {
	DID, Kid, Base string
	Definiciones   map[string]Definicion
	Busqueda       string

	cl       *identidad.Clave
	res      *identidad.Resolutor
	mu       sync.Mutex
	procesos map[string]*proceso
	cuenta   map[string][]time.Time // holder -> emisiones recientes
	Registro []string               // evidencia de lo emitido (sin las credenciales)
}

// Activo es el emisor del sandbox de este proceso, si lo hay. Uno por proceso:
// es lo que permite a los casos ver a quien emitio, sin guardar nada mas.
var Activo *Emisor

// Emitidos devuelve las lineas de registro de un holder.
func (e *Emisor) Emitidos(holder string) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for _, l := range e.Registro {
		if strings.HasPrefix(l, holder+":") {
			out = append(out, l)
		}
	}
	return out
}

// Nuevo emisor bajo <publica>/sandbox/emisor.
func Nuevo(publica string, res *identidad.Resolutor) (*Emisor, error) {
	u, err := url.Parse(strings.TrimRight(publica, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid public URL: %q", publica)
	}
	cl, err := identidad.NuevaClave()
	if err != nil {
		return nil, err
	}
	did := "did:web:" + strings.ReplaceAll(u.Host, ":", "%3A")
	if p := strings.Trim(u.Path, "/"); p != "" {
		did += ":" + strings.ReplaceAll(p, "/", ":")
	}
	did += ":sandbox:issuer"
	return &Emisor{DID: did, Kid: did + "#key-1", Base: u.String() + "/sandbox/issuer", cl: cl, res: res,
		Definiciones: DefinicionesMVD(), procesos: map[string]*proceso{}, cuenta: map[string][]time.Time{}}, nil
}

func (e *Emisor) Documento() map[string]any {
	return map[string]any{
		"@context": []string{"https://www.w3.org/ns/did/v1"},
		"id":       e.DID,
		"verificationMethod": []map[string]any{{
			"id": e.Kid, "type": "JsonWebKey2020", "controller": e.DID, "publicKeyJwk": e.cl.JWK(),
		}},
		"authentication": []string{e.Kid}, "assertionMethod": []string{e.Kid}, "capabilityInvocation": []string{e.Kid},
		"service": []map[string]any{{"id": e.DID + "#issuer-service", "type": "IssuerService", "serviceEndpoint": e.Base + "/issuance"}},
	}
}

// ServeHTTP atiende /sandbox/emisor/...
func (e *Emisor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ruta := strings.Trim(strings.TrimPrefix(r.URL.Path, "/sandbox/issuer"), "/")
	switch {
	case r.Method == http.MethodGet && ruta == "did.json":
		jsonA(w, 200, e.Documento())
	case r.Method == http.MethodGet && ruta == "issuance/metadata":
		var tipos []map[string]any
		for id, d := range e.Definiciones {
			tipos = append(tipos, map[string]any{"type": "CredentialObject", "id": id, "credentialType": d.Tipo,
				"profile": FormatoVC20, "issuancePolicy": map[string]any{}, "bindingMethods": []string{"did:web"}})
		}
		jsonA(w, 200, map[string]any{"@context": []string{identidad.ContextoDCP}, "type": "IssuerMetadata",
			"issuer": e.DID, "credentialsSupported": tipos})
	case r.Method == http.MethodPost && ruta == "issuance/credentials":
		e.pide(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(ruta, "issuance/requests/"):
		e.mu.Lock()
		p := e.procesos[strings.TrimPrefix(ruta, "issuance/requests/")]
		e.mu.Unlock()
		if p == nil {
			http.NotFound(w, r)
			return
		}
		jsonA(w, 200, map[string]any{"@context": []string{identidad.ContextoDCP}, "type": "CredentialStatus",
			"issuerPid": p.id, "holderPid": p.holderPid, "status": p.estado})
	default:
		http.NotFound(w, r)
	}
}

// pide: CredentialRequestMessage. El token autofirmado del holder es la prueba
// de que controla su DID; con eso basta en un sandbox.
func (e *Emisor) pide(w http.ResponseWriter, r *http.Request) {
	ctx := red.ConBusqueda(r.Context(), e.Busqueda)
	j, err := identidad.Decodifica(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if err != nil {
		http.Error(w, "no self-issued token: "+err.Error(), http.StatusUnauthorized)
		return
	}
	holder := j.Cadena("iss")
	aud := false
	for _, a := range j.Audiencia() {
		aud = aud || a == e.DID
	}
	exp, _ := j.Claims["exp"].(float64)
	switch {
	case holder == "" || holder != j.Cadena("sub") || !strings.HasPrefix(j.Kid(), holder+"#"):
		http.Error(w, "self-issued token: iss, sub and kid do not match", http.StatusUnauthorized)
		return
	case !aud:
		http.Error(w, "self-issued token: aud is not this issuer", http.StatusUnauthorized)
		return
	case time.Unix(int64(exp), 0).Before(time.Now()):
		http.Error(w, "self-issued token expired", http.StatusUnauthorized)
		return
	}
	pub, err := e.res.ClavePublica(ctx, j.Kid())
	if err != nil {
		http.Error(w, "cannot resolve the holder DID: "+err.Error(), http.StatusUnauthorized)
		return
	}
	if err := j.Verifica(pub); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	var m struct {
		HolderPid   string              `json:"holderPid"`
		Credentials []map[string]string `json:"credentials"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&m); err != nil || m.HolderPid == "" {
		http.Error(w, "CredentialRequestMessage unreadable or without holderPid", http.StatusBadRequest)
		return
	}
	var defs []Definicion
	for _, c := range m.Credentials {
		id := c["id"]
		if id == "" {
			id = c["credentialObjectId"]
		}
		d, ok := e.Definiciones[id]
		if !ok {
			http.Error(w, fmt.Sprintf("unknown definition %q (available: %v)", id, e.ids()), http.StatusBadRequest)
			return
		}
		defs = append(defs, d)
	}
	if !e.admite(holder) {
		http.Error(w, "too many issuances for this DID in the last hour", http.StatusTooManyRequests)
		return
	}
	p := &proceso{id: identidad.Aleatorio(12), holderPid: m.HolderPid, holder: holder, estado: "RECEIVED"}
	e.mu.Lock()
	e.procesos[p.id] = p
	e.mu.Unlock()
	w.Header().Set("Location", e.Base+"/issuance/requests/"+p.id)
	w.WriteHeader(http.StatusCreated)
	go e.entrega(p, defs, j.Cadena("token"))
}

func (e *Emisor) admite(holder string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	hace := time.Now().Add(-time.Hour)
	var recientes []time.Time
	for _, t := range e.cuenta[holder] {
		if t.After(hace) {
			recientes = append(recientes, t)
		}
	}
	if len(recientes) >= MaxPorHora {
		return false
	}
	e.cuenta[holder] = append(recientes, time.Now())
	return true
}

// Emite, una credencial VC 2.0 JOSE por definicion, a nombre del holder.
func (e *Emisor) Emite(holder string, d Definicion) (string, error) {
	ahora := time.Now()
	vc := map[string]any{
		"@context":          []string{identidad.ContextoVC2},
		"id":                "urn:uuid:tck-sandbox-" + identidad.Aleatorio(12),
		"type":              []string{"VerifiableCredential", d.Tipo},
		"name":              "dataspace-tck sandbox credential: valid for testing only",
		"issuer":            e.DID,
		"validFrom":         ahora.UTC().Format(time.RFC3339),
		"validUntil":        ahora.Add(Validez).UTC().Format(time.RFC3339),
		"credentialSubject": d.Sujeto(holder, ahora),
		"iss":               e.DID, "sub": holder, "nbf": ahora.Unix(), "iat": ahora.Unix(), "exp": ahora.Add(Validez).Unix(),
		"jti": identidad.Aleatorio(12),
	}
	return e.cl.Firma(e.Kid, vc)
}

func (e *Emisor) entrega(p *proceso, defs []Definicion, acceso string) {
	ctx, fin := context.WithTimeout(red.ConBusqueda(context.Background(), e.Busqueda), 60*time.Second)
	defer fin()
	estado, nota := "ISSUED", ""
	var creds []map[string]string
	for _, d := range defs {
		vc, err := e.Emite(p.holder, d)
		if err != nil {
			estado, nota = "REJECTED", err.Error()
			break
		}
		creds = append(creds, map[string]string{"credentialType": d.Tipo, "format": FormatoVC20, "payload": vc})
	}
	err := e.envia(ctx, p, creds, estado, nota, acceso)
	e.mu.Lock()
	defer e.mu.Unlock()
	if err != nil {
		p.estado = "ERROR"
		e.Registro = append(e.Registro, fmt.Sprintf("%s: delivery failed: %v", p.holder, err))
		return
	}
	p.estado = estado
	var tipos []string
	for _, d := range defs {
		tipos = append(tipos, d.Tipo)
	}
	e.Registro = append(e.Registro, fmt.Sprintf("%s: %s %v", p.holder, estado, tipos))
}

func (e *Emisor) envia(ctx context.Context, p *proceso, creds []map[string]string, estado, nota, acceso string) error {
	doc, err := e.res.Documento(ctx, p.holder)
	if err != nil {
		return err
	}
	cs := identidad.Servicio(doc, "CredentialService")
	if cs == "" {
		return fmt.Errorf("the holder DID announces no CredentialService")
	}
	ahora := time.Now().Unix()
	tok, err := e.cl.Firma(e.Kid, map[string]any{"iss": e.DID, "sub": e.DID, "aud": p.holder, "jti": identidad.Aleatorio(12),
		"iat": ahora, "nbf": ahora, "exp": ahora + 300, "token": acceso})
	if err != nil {
		return err
	}
	m := map[string]any{"@context": []string{identidad.ContextoDCP}, "type": "CredentialMessage",
		"issuerPid": p.id, "holderPid": p.holderPid, "status": estado, "credentials": creds}
	if nota != "" {
		m["rejectionReason"] = nota
	}
	b, _ := json.Marshal(m)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, e.res.Reescribe(strings.TrimRight(cs, "/")+"/credentials"), strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := red.Cliente().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		rb, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("the holder's Credential Service answered %d: %s", res.StatusCode, rb)
	}
	return nil
}

func (e *Emisor) ids() []string { return e.IDs() }

// IDs de las definiciones que emite.
func (e *Emisor) IDs() []string {
	var out []string
	for id := range e.Definiciones {
		out = append(out, id)
	}
	return out
}

func jsonA(w http.ResponseWriter, estado int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(estado)
	_ = json.NewEncoder(w).Encode(v)
}

// Sustituye en un plan la palabra `sandbox` por el DID de este emisor (en
// `issuer.did` y en `tck_provider.issuers`) y pone sus definiciones si el
// plan no pide otras.
func (e *Emisor) Sustituye(cfg map[string]string) {
	if cfg["issuer.did"] == "sandbox" {
		cfg["issuer.did"] = e.DID
		if cfg["issuer.definitions"] == "" {
			cfg["issuer.definitions"] = strings.Join(e.ids(), ",")
		}
	}
	if v := cfg["tck_provider.issuers"]; v != "" {
		var out []string
		for _, x := range strings.Split(v, ",") {
			if strings.TrimSpace(x) == "sandbox" {
				x = e.DID
			}
			out = append(out, strings.TrimSpace(x))
		}
		cfg["tck_provider.issuers"] = strings.Join(out, ",")
	}
}
