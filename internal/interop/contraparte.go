// SPDX-License-Identifier: Apache-2.0

package interop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/contraparte"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/red"
	"github.com/teo-devops/dataspace-tck/internal/sandbox"
	"github.com/teo-devops/dataspace-tck/internal/sumidero"
)

// Casos IDN (el TCK obtiene identidad en el dataspace) y CON (el TCK, con esa
// identidad, es el consumidor del proveedor bajo prueba). Ver
// docs/hoja-de-ruta.md, v0.2.
func init() {
	caso.Registra(
		caso.Caso{
			ID: "IDN:01-01", Nivel: caso.Identidad, Obligatorio: true,
			Titulo:     "The TCK publishes its did:web and resolves through its public URL",
			Referencia: "did:web; DCP §Identities and DIDs",
			Ejecutar:   identidadPropia,
		},
		caso.Caso{
			ID: "IDN:02-01", Nivel: caso.Identidad,
			Titulo:     "The data space operator registers the TCK as a holder with its issuer",
			Referencia: "participant onboarding (issuer administration API; not part of DCP)",
			Depende:    []string{"IDN:01-01"},
			Ejecutar:   altaHolder,
		},
		caso.Caso{
			ID: "IDN:03-01", Nivel: caso.Identidad, Obligatorio: true,
			Titulo:     "The issuer delivers valid credentials to the TCK in its own name",
			Referencia: "DCP §Credential Issuance Protocol (CredentialRequestMessage, CredentialMessage)",
			Depende:    []string{"IDN:01-01"},
			Ejecutar:   emision,
		},
		caso.Caso{
			ID: "CON:01-01", Nivel: caso.Contraparte, Obligatorio: true,
			Titulo:     "The provider verifies the TCK's identity and shows it the dataset",
			Referencia: "DSP 2025-1 §Catalog Protocol + DCP §Verifiable Presentation Protocol",
			Depende:    []string{"IDN:03-01"},
			Ejecutar:   catalogoConIdentidad,
		},
		caso.Caso{
			ID: "CON:01-02", Nivel: caso.Contraparte, Obligatorio: true,
			Titulo:     "With no credentials in the presentation, the provider does not show the dataset",
			Referencia: "provider access policy; DCP (presentation without the requested credential)",
			Depende:    []string{"CON:01-01"},
			Ejecutar:   catalogoSinCredenciales,
		},
		caso.Caso{
			ID: "CON:02-01", Nivel: caso.Contraparte, Obligatorio: true,
			Titulo:     "The TCK negotiates over DSP up to a FINALIZED agreement",
			Referencia: "DSP 2025-1 §Contract Negotiation Protocol (consumidor)",
			Depende:    []string{"CON:01-01"},
			Ejecutar:   negociacionDirecta,
		},
		caso.Caso{
			ID: "CON:03-01", Nivel: caso.Contraparte, Obligatorio: true,
			Titulo:     "The provider starts the transfer (PULL: hands over a dataAddress; PUSH: accepts the TCK's destination)",
			Referencia: "DSP 2025-1 §Transfer Process Protocol (TransferRequestMessage, TransferStartMessage)",
			Depende:    []string{"CON:02-01"},
			Ejecutar:   transferenciaDirecta,
		},
		caso.Caso{
			ID: "CON:03-02", Nivel: caso.Contraparte, Obligatorio: true,
			Titulo:     "The data reaches the TCK complete and as expected (PULL: the TCK reads it; PUSH: the provider sends it)",
			Referencia: "integrity: size and SHA-256",
			Depende:    []string{"CON:03-01"},
			Ejecutar:   datoDirecto,
		},
		caso.Caso{
			ID: "CON:03-03", Nivel: caso.Contraparte, Obligatorio: true,
			Titulo:     "Once the transfer is terminated, access is revoked (PULL) or sending stops (PUSH)",
			Referencia: "DSP 2025-1 §Transfer Process (TransferTerminationMessage); usage control",
			Depende:    []string{"CON:03-02"},
			Ejecutar:   revocacionDirecta,
		},
	)
}

func participante(cx *caso.Contexto) (*identidad.Participante, *identidad.Resolutor) {
	p, _ := cx.Objetos["tck.participante"].(*identidad.Participante)
	r, _ := cx.Objetos["tck.resolutor"].(*identidad.Resolutor)
	return p, r
}

func resolutor(cx *caso.Contexto) *identidad.Resolutor {
	if _, r := participante(cx); r != nil {
		return r
	}
	var reglas []string
	for _, x := range strings.Split(cx.Config["rewrites"], ",") {
		if x = strings.TrimSpace(x); x != "" {
			reglas = append(reglas, x)
		}
	}
	r := identidad.NuevoResolutor(cx.Config["identity.did_http"] == "true", reglas, red.Cliente())
	r.Busqueda = cx.Config["network.search_domain"]
	return r
}

func identidadPropia(ctx context.Context, cx *caso.Contexto) error {
	if err := requiere(cx, "tck.public"); err != nil {
		return caso.Omitir{Motivo: "missing `tck.public`: the URL connectors use to reach the TCK (to resolve its DID and send messages back)"}
	}
	res := resolutor(cx)
	p, err := identidad.Nuevo(cx.Config["tck.public"])
	if err != nil {
		return err
	}
	identidad.Alta(p, res)
	cx.AlCerrar(func() { identidad.Baja(p) })
	cx.Objetos["tck.participante"], cx.Objetos["tck.resolutor"] = p, res
	cx.Anota("identity", "TCK DID: %s (ephemeral key, dies with the run)", p.DID)
	doc, err := res.Documento(ctx, p.DID)
	if err != nil {
		return fmt.Errorf("%w: the TCK cannot resolve itself through %s: %v", caso.ErrSinRespuesta, cx.Config["tck.public"], err)
	}
	if identidad.Servicio(doc, "CredentialService") == "" {
		return fmt.Errorf("%w: the DID document announces no CredentialService", caso.ErrSinRespuesta)
	}
	return nil
}

func altaHolder(ctx context.Context, cx *caso.Contexto) error {
	u := cx.Config["issuer.registration.url"]
	if u == "" {
		return caso.Omitir{Motivo: "no `issuer.registration.url`: the data space operator has to register the TCK's DID as a holder before IDN:03-01"}
	}
	p, _ := participante(cx)
	cab := red.Cabeceras(cx.Config, "issuer.registration")
	if tu := cx.Config["issuer.registration.oauth.url"]; tu != "" {
		tok, err := red.TokenOAuth(ctx, cx, tu, cx.Config["issuer.registration.oauth.client"], cx.Config["issuer.registration.oauth.secret"])
		if err != nil {
			return err
		}
		cab.Set("Authorization", "Bearer "+tok)
	}
	r, err := red.Pide(ctx, cx, http.MethodPost, u, cab,
		map[string]string{"did": p.DID, "holderId": p.DID, "name": "dataspace-tck " + p.ID})
	if err != nil {
		return err
	}
	if r.Estado/100 != 2 {
		cx.Compartido["idn.alta"] = "falla"
		if r.Estado == http.StatusUnauthorized || r.Estado == http.StatusForbidden {
			return fmt.Errorf("holder registration: the issuer administration API answered %d to %s. Check how it authenticates: an EDC IssuerService usually expects OAuth2 (client credentials), not a connector's Management API X-Api-Key", r.Estado, autenticacionAlta(cx))
		}
		return fmt.Errorf("holder registration: answered %d", r.Estado)
	}
	return nil
}

// autenticacionAlta: como se presento el TCK en el alta, sin revelar secretos.
func autenticacionAlta(cx *caso.Contexto) string {
	if cx.Config["issuer.registration.oauth.url"] != "" {
		return "an OAuth2 token for client `" + cx.Config["issuer.registration.oauth.client"] + "`"
	}
	var cabs []string
	for k := range red.Cabeceras(cx.Config, "issuer.registration") {
		cabs = append(cabs, k)
	}
	if len(cabs) > 0 {
		return "the header " + strings.Join(cabs, ", ")
	}
	return "no authentication"
}

func emision(ctx context.Context, cx *caso.Contexto) error {
	if err := requiere(cx, "issuer.did", "issuer.definitions"); err != nil {
		return err
	}
	// Sin alta el emisor no conoce al TCK y responde «Participant not found»:
	// eso es consecuencia de IDN:02-01, no algo nuevo que diagnosticar.
	if cx.Compartido["idn.alta"] == "falla" {
		return caso.Omitir{Motivo: "IDN:02-01 did not register the TCK with the issuer: without registration, the issuer delivers no credentials"}
	}
	p, res := participante(cx)
	defs := strings.Split(cx.Config["issuer.definitions"], ",")
	e, err := p.PideCredenciales(ctx, res, cx.Config["issuer.did"], defs, red.Cliente())
	if errors.Is(err, identidad.ErrInalcanzable) {
		return fmt.Errorf("%w: %v", caso.ErrSinRespuesta, err)
	}
	if err != nil {
		return err
	}
	cx.Anota("issuance", "delivered: %v", e.Tipos)
	// Lo que el emisor firma tiene que ser verificable y estar a nombre del TCK:
	// si no, ningun proveedor deberia aceptarlo.
	for _, c := range p.Credenciales() {
		j, err := identidad.Decodifica(c.JWT)
		if err != nil {
			return fmt.Errorf("credential %s unreadable: %w", c.Tipo, err)
		}
		if iss := emisorDe(j); iss != cx.Config["issuer.did"] {
			return fmt.Errorf("credential %s issued by %q, not by %s", c.Tipo, iss, cx.Config["issuer.did"])
		}
		if s := sujetoDe(j); s != p.DID {
			return fmt.Errorf("credential %s is for %q, not for the TCK (%s)", c.Tipo, s, p.DID)
		}
		pub, err := res.ClavePublica(ctx, j.Kid())
		if err != nil {
			cx.Anota("issuance", "%s: signature the TCK cannot verify (%v)", c.Tipo, err)
			continue
		}
		if err := j.Verifica(pub); err != nil {
			return fmt.Errorf("credential %s: %w", c.Tipo, err)
		}
		cx.Anota("issuance", "%s: issuer signature verified, subject = TCK", c.Tipo)
	}
	if len(p.Credenciales()) == 0 {
		return fmt.Errorf("the issuer said ISSUED but delivered no credential")
	}
	return nil
}

// VC 2.0 JOSE: los claims son la credencial; en 1.1, van bajo `vc`.
func emisorDe(j *identidad.JWT) string {
	if s := j.Cadena("iss"); s != "" {
		return s
	}
	switch v := j.Claims["issuer"].(type) {
	case string:
		return v
	case map[string]any:
		s, _ := v["id"].(string)
		return s
	}
	return ""
}

func sujetoDe(j *identidad.JWT) string {
	cs := j.Claims["credentialSubject"]
	if vc, ok := j.Claims["vc"].(map[string]any); ok {
		cs = vc["credentialSubject"]
	}
	// En VC-JWT el sujeto puede ir solo en `sub`: credentialSubject.id se omite.
	var id string
	switch v := cs.(type) {
	case map[string]any:
		id, _ = v["id"].(string)
	case []any:
		if len(v) > 0 {
			m, _ := v[0].(map[string]any)
			id, _ = m["id"].(string)
		}
	}
	if id != "" {
		return id
	}
	return j.Cadena("sub")
}

func cliente(cx *caso.Contexto) (*contraparte.Cliente, error) {
	if c, ok := cx.Objetos["tck.cliente"].(*contraparte.Cliente); ok {
		return c, nil
	}
	if err := requiere(cx, "provider.id"); err != nil {
		return nil, err
	}
	dsp := cx.Config["provider.dsp_tck"]
	if dsp == "" {
		dsp = cx.Config["provider.dsp"]
	}
	p, res := participante(cx)
	c := contraparte.Nuevo(p, res, res.Reescribe(dsp), cx.Config["provider.id"])
	cx.Objetos["tck.cliente"] = c
	return c, nil
}

func datasetCON(cx *caso.Contexto) string {
	if d := cx.Config["counterpart.dataset"]; d != "" {
		return d
	}
	return cx.Config["transfer.dataset"]
}

// anotaIdentidad deja como evidencia lo que el proveedor hizo con la identidad
// del TCK: que presentacion pidio y si se le pudo verificar. Devuelve esas
// consultas, porque leerlas las vacia.
func anotaIdentidad(cx *caso.Contexto) []identidad.Consulta {
	p, _ := participante(cx)
	qs := p.Consultas()
	for _, q := range qs {
		cx.Anota("DCP", "%s asked for %v; signer %s; %d credential(s) delivered", q.Verificador, q.Ambitos, q.Firma, q.Entregadas)
	}
	if c, ok := cx.Objetos["tck.cliente"].(*contraparte.Cliente); ok {
		for _, m := range c.Recibidos() {
			cx.Anota("callback", "%s at %s; provider token: %s", m.Tipo, m.Ruta, m.Token)
		}
	}
	return qs
}

func catalogoConIdentidad(ctx context.Context, cx *caso.Contexto) error {
	ds := datasetCON(cx)
	if ds == "" {
		return caso.Omitir{Motivo: "missing `counterpart.dataset` (or `transfer.dataset`)"}
	}
	c, err := cliente(cx)
	if err != nil {
		return err
	}
	// El DID del proveedor va en `aud` del token del TCK: con una errata (un
	// punto final copiado de un texto) el proveedor responde un 401 mudo. Que
	// resuelva es lo minimo, y ademas es lo que DCP le exige al proveedor.
	id := cx.Config["provider.id"]
	if id == cx.Config["issuer.did"] {
		return fmt.Errorf("`provider.id` is the issuer's DID (%s), not the provider's: the TCK puts it in its token's `aud` and the provider would reject it", id)
	}
	if _, res := participante(cx); res != nil {
		doc, err := res.DocumentoFresco(ctx, id)
		if err != nil {
			return fmt.Errorf("`provider.id` (%q) does not resolve as a DID: %v. It must be exactly the provider's DID: the TCK puts it in its token's `aud`", id, err)
		}
		// Un participante DCP declara su Credential Service; un emisor no.
		if identidad.Servicio(doc, "CredentialService") == "" {
			return fmt.Errorf("`provider.id` (%s) declares no CredentialService, so it is not a participant's DID (is it an issuer's?). It must be the provider's DID", id)
		}
	}
	st, cat, err := c.Catalogo(ctx, cx)
	qs := anotaIdentidad(cx)
	if err != nil {
		return err
	}
	if st != http.StatusOK {
		return fmt.Errorf("the provider answered %d to the identified TCK: %s", st, porQueRechaza(cx, st, qs))
	}
	ofertas, ok := cat[ds]
	if !ok || len(ofertas) == 0 {
		return fmt.Errorf("the catalog (%d datasets) does not show `%s` to the TCK with credentials", len(cat), ds)
	}
	b, _ := json.Marshal(ofertas[0])
	cx.Compartido["con.oferta"] = string(b)
	if fs := c.Formatos(ds); len(fs) > 0 {
		cx.Compartido["con.formatos"] = strings.Join(fs, ",")
		cx.Anota("catalog", "`%s` is offered in formats %v", ds, fs)
	}
	return nil
}

func catalogoSinCredenciales(ctx context.Context, cx *caso.Contexto) error {
	c, err := cliente(cx)
	if err != nil {
		return err
	}
	p, _ := participante(cx)
	p.PresentaVacia(true)
	defer p.PresentaVacia(false)
	st, cat, err := c.Catalogo(ctx, cx)
	anotaIdentidad(cx)
	if err != nil {
		return err
	}
	if st == http.StatusUnauthorized || st == http.StatusForbidden {
		return nil
	}
	if st != http.StatusOK {
		return fmt.Errorf("answered %d: neither a clear rejection nor a catalog", st)
	}
	if ofertas := cat[datasetCON(cx)]; len(ofertas) > 0 {
		return fmt.Errorf("shows `%s` with an offer to a caller that presented no credential: the access policy is not enforced", datasetCON(cx))
	}
	return nil
}

func negociacionDirecta(ctx context.Context, cx *caso.Contexto) error {
	c, err := cliente(cx)
	if err != nil {
		return err
	}
	var oferta map[string]any
	if err := json.Unmarshal([]byte(cx.Compartido["con.oferta"]), &oferta); err != nil {
		return err
	}
	ag, err := c.Negocia(ctx, cx, datasetCON(cx), oferta)
	qs := anotaIdentidad(cx)
	if err != nil {
		if f := faltan(cx, qs); f != "" {
			return fmt.Errorf("%w: %s", err, f)
		}
		return err
	}
	cx.Compartido["con.acuerdo"] = ag
	return nil
}

func transferenciaDirecta(ctx context.Context, cx *caso.Contexto) error {
	formato := cx.Config["counterpart.format"]
	if formato == "" {
		formato = cx.Config["transfer.type"]
	}
	// El catalogo dice en que formatos se ofrece el dataset: sin formato en el
	// plan se usa el primero PULL; con uno que no esta, se dice cuales hay en
	// vez de mandar un TransferRequestMessage que el proveedor rechazara.
	var ofrecidos []string
	if v := cx.Compartido["con.formatos"]; v != "" {
		ofrecidos = strings.Split(v, ",")
	}
	if formato == "" {
		// PULL primero (es lo que mas conectores soportan); si el dataset solo
		// se ofrece en PUSH, PUSH.
		for _, sufijo := range []string{"-PULL", "-PUSH"} {
			for _, f := range ofrecidos {
				if formato == "" && strings.HasSuffix(f, sufijo) {
					formato = f
				}
			}
		}
		if formato != "" {
			cx.Anota("format", "no `counterpart.format` in the plan: using %s, from the catalog", formato)
		}
	}
	if len(ofrecidos) > 0 {
		pide := "the plan sets no format"
		if f := cx.Config["counterpart.format"]; f != "" {
			pide = "the plan asks for " + f
		}
		cx.Anota("catalog", "`%s` is offered in %v; %s", datasetCON(cx), ofrecidos, pide)
	}
	if formato == "" {
		if len(ofrecidos) > 0 {
			return caso.Omitir{Motivo: fmt.Sprintf("the catalog offers `%s` in %v and none of them is PULL or PUSH", datasetCON(cx), ofrecidos)}
		}
		return caso.Omitir{Motivo: "missing `counterpart.format` (or `transfer.type`)"}
	}
	if len(ofrecidos) > 0 && !contieneTexto(ofrecidos, formato) {
		return fmt.Errorf("`counterpart.format` is %s, but the catalog offers `%s` only in %v: use one of those", formato, datasetCON(cx), ofrecidos)
	}
	c, err := cliente(cx)
	if err != nil {
		return err
	}
	c.Contiene = cx.Config["expected.contains"]
	cpid, d, err := c.Transfiere(ctx, cx, cx.Compartido["con.acuerdo"], formato)
	anotaIdentidad(cx)
	cx.Compartido["con.tp"] = cpid
	if err != nil {
		return err
	}
	if d.Sumidero != nil {
		cx.Objetos["con.sumidero"] = d.Sumidero
		cx.Anota("destination", "PUSH to %s, with a token of its own for this transfer; the provider accepted and moved to STARTED", d.Endpoint)
		cx.Anota("destination", "the destination goes in `endpoint` (DSP) and also as endpointProperty %s: an EDC 1.0 provider only reads the latter", contraparte.EDCEndpoint)
		return nil
	}
	_, res := participante(cx)
	cx.Compartido["con.endpoint"], cx.Compartido["con.token"] = res.Reescribe(d.Endpoint), d.Token
	cx.Anota("dataAddress", "endpoint %s (token: %v)", d.Endpoint, d.Token != "")
	return nil
}

func datoDirecto(ctx context.Context, cx *caso.Contexto) error {
	if s, ok := cx.Objetos["con.sumidero"].(*sumidero.Sumidero); ok {
		return datoPush(ctx, cx, s)
	}
	u, tok := cx.Compartido["con.endpoint"], cx.Compartido["con.token"]
	var st int
	var ok bool
	err := espera(ctx, cx, func() (bool, error) {
		var e error
		s, v, e := descarga(ctx, cx, u, tok)
		st = s
		if e != nil || v == nil {
			return false, e
		}
		if v.Bytes == 0 {
			return false, fmt.Errorf("200 without a body")
		}
		ok = true
		return true, comparaEsperado(cx, v)
	})
	if err != nil {
		return fmt.Errorf("%w (ultimo HTTP %d)", err, st)
	}
	if !ok {
		return fmt.Errorf("no data")
	}
	return nil
}

func revocacionDirecta(ctx context.Context, cx *caso.Contexto) error {
	c, err := cliente(cx)
	if err != nil {
		return err
	}
	if err := c.Termina(ctx, cx, cx.Compartido["con.tp"]); err != nil {
		return err
	}
	if s, ok := cx.Objetos["con.sumidero"].(*sumidero.Sumidero); ok {
		return finPush(ctx, cx, s)
	}
	u, tok := cx.Compartido["con.endpoint"], cx.Compartido["con.token"]
	var st int
	err = espera(ctx, cx, func() (bool, error) {
		s, _, e := descarga(ctx, cx, u, tok)
		st = s
		return e == nil && (s >= 400 && s < 500 || s == http.StatusServiceUnavailable), nil
	})
	if err != nil {
		return fmt.Errorf("after termination, the token still opens the data (last HTTP %d)", st)
	}
	return nil
}

// porQueRechaza: el 404 (o 401) de un proveedor no dice por que; lo que el TCK
// vio desde su lado si. Sin esto, «no acepto su identidad» deja a la persona
// adivinando entre DID, token, emisor y politica.
func porQueRechaza(cx *caso.Contexto, st int, qs []identidad.Consulta) string {
	p, _ := participante(cx)
	emisor := cx.Config["issuer.did"]
	var tipos []string
	for _, c := range p.Credenciales() {
		tipos = append(tipos, c.Tipo)
	}
	if len(qs) == 0 {
		// Un 404/405 sin consulta casi nunca es identidad: la peticion no llego
		// al endpoint DSP (otro puerto, otra ruta). Un conector DSP que rechaza
		// identidad lo hace despues de pedir la presentacion.
		if st == http.StatusNotFound || st == http.StatusMethodNotAllowed {
			return fmt.Sprintf("it never asked for the TCK's presentation, and a %d like this usually means `provider.dsp` (%s) is not the DSP endpoint: check the port and the path (in EDC, web.http.protocol.port and .path, plus the version: …/api/dsp/2025-1)", st, cx.Config["provider.dsp"])
		}
		return fmt.Sprintf("it never asked for the TCK's presentation, so it rejected its self-issued token (the `aud` is %s: it must be its exact DID) or could not resolve the TCK's did:web", cx.Config["provider.id"])
	}
	if f := faltan(cx, qs); f != "" {
		return f
	}
	m := fmt.Sprintf("the TCK presented %v issued by %s and was still rejected: most likely your connector does not trust that issuer (edc.iam.trustedissuer.*) or the dataset policy requires another credential", tipos, emisor)
	if sandbox.Activo != nil && emisor == sandbox.Activo.DID {
		m += ". It is the sandbox issuer: either your connector trusts it, or the TCK uses your data space's issuer (`issuer.*` with its registration)"
	}
	return m
}

// faltan: el proveedor pidio credenciales que el TCK no tiene. EDC rechaza la
// presentacion entera si devuelve menos de las que pidio («Number of requested
// credentials does not match…»), y por DSP solo se ve un 401. Lo normal es que
// a `issuer.definitions` le falte la definicion de esa credencial.
func faltan(cx *caso.Contexto, qs []identidad.Consulta) string {
	p, _ := participante(cx)
	tiene := map[string]bool{}
	var tipos []string
	for _, c := range p.Credenciales() {
		tiene[c.Tipo] = true
		tipos = append(tipos, c.Tipo)
	}
	var falta []string
	for _, q := range qs {
		for _, a := range q.Ambitos {
			// org.eclipse.dspace.dcp.vc.type:<Tipo>:read
			partes := strings.Split(a, ":")
			if len(partes) == 3 && !tiene[partes[1]] && !contieneTexto(falta, partes[1]) {
				falta = append(falta, partes[1])
			}
		}
	}
	if len(falta) == 0 {
		return ""
	}
	return fmt.Sprintf("the provider also asked for %v and the TCK only holds %v: add that credential's definition at issuer %s to `issuer.definitions`",
		falta, tipos, cx.Config["issuer.did"])
}

func contieneTexto(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// datoPush espera a que el proveedor envie el dato al sumidero y lo compara con
// lo esperado. Cada envio queda como evidencia, con las cabeceras que trajo
// (sin sus valores): es como se ve que hace el plano de datos con el destino.
func datoPush(ctx context.Context, cx *caso.Contexto, s *sumidero.Sumidero) error {
	var buenas []sumidero.Llegada
	err := espera(ctx, cx, func() (bool, error) {
		buenas = buenas[:0]
		for _, l := range s.Llegadas() {
			if l.Error == "" {
				buenas = append(buenas, l)
			}
		}
		return len(buenas) > 0, nil
	})
	for _, l := range s.Llegadas() {
		if l.Error != "" {
			cx.Anota("sink", "%s rejected: %s (headers %v)", l.Metodo, l.Error, l.Cabeceras)
			continue
		}
		cx.Anota("sink", "%s of %d bytes, sha256 %s (headers %v)", l.Metodo, l.Resultado.Bytes, l.Resultado.SHA256, l.Cabeceras)
	}
	if err != nil {
		if ls := s.Llegadas(); len(ls) > 0 {
			return fmt.Errorf("the provider sent to the sink but the TCK rejected it: %s", ls[len(ls)-1].Error)
		}
		return fmt.Errorf("the provider sent nothing to the TCK's PUSH destination: %w", err)
	}
	if len(buenas) > 1 {
		// Varios envios: la huella de cada uno no es la del dato entero.
		cx.Anota("sink", "the data arrived in %d sends; comparing the last one", len(buenas))
	}
	v := buenas[len(buenas)-1].Resultado
	if v.Bytes == 0 {
		return fmt.Errorf("the provider sent an empty body")
	}
	return comparaEsperado(cx, &v)
}

// finPush: tras terminar, el proveedor no tiene que seguir enviando. El TCK
// cierra el sumidero (lo que llegue despues se rechaza y se anota) y vigila un
// rato. En un envio unico es poco lo que se puede afirmar: que la terminacion
// se acepto y que no llego nada mas.
func finPush(ctx context.Context, cx *caso.Contexto, s *sumidero.Sumidero) error {
	antes := len(s.Llegadas())
	s.Cierra()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(3 * time.Second):
	}
	tarde := s.Llegadas()[antes:]
	if len(tarde) > 0 {
		return fmt.Errorf("after termination, the provider kept sending to the destination (%d send(s))", len(tarde))
	}
	cx.Anota("sink", "termination accepted; nothing else reached the destination in 3 s, which is already closed")
	return nil
}
