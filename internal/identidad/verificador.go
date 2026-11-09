// SPDX-License-Identifier: Apache-2.0

package identidad

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Verificacion de un participante que se presenta ante el TCK: lo que hace un
// proveedor DCP con cada peticion DSP. Cada paso deja una linea de evidencia,
// porque cuando falla, el paso en el que falla es el diagnostico.
type Verificacion struct {
	DID   string
	Tipos []string // tipos de credencial verificados
	Pasos []string
}

func (v *Verificacion) paso(f string, a ...any) { v.Pasos = append(v.Pasos, fmt.Sprintf(f, a...)) }

// Exigencias del TCK verificador.
type Exigencias struct {
	Tipos    []string // credenciales que tiene que presentar (p. ej. MembershipCredential)
	Emisores []string // DID de emisores en los que confia el TCK
}

// VerificaPeticion valida la cabecera Authorization de una peticion DSP y
// obtiene y verifica la presentacion del que llama.
func (p *Participante) VerificaPeticion(ctx context.Context, autorizacion string, ex Exigencias, cliente *http.Client) (*Verificacion, error) {
	v := &Verificacion{}
	tok := strings.TrimPrefix(autorizacion, "Bearer ")
	if tok == "" || tok == autorizacion {
		return v, errors.New("no `Authorization: Bearer <self-issued token>`")
	}
	j, err := Decodifica(tok)
	if err != nil {
		return v, err
	}
	iss := j.Cadena("iss")
	v.DID = iss
	switch {
	case iss == "" || iss != j.Cadena("sub"):
		return v, errors.New("self-issued token: `iss` and `sub` must be the same DID")
	case !strings.HasPrefix(j.Kid(), iss+"#"):
		return v, fmt.Errorf("self-issued token: kid %q is not a key of %s", j.Kid(), iss)
	case !contiene(j.Audiencia(), p.DID):
		return v, fmt.Errorf("self-issued token: aud %v is not the TCK", j.Audiencia())
	case j.Cadena("token") == "":
		return v, errors.New("self-issued token without a `token` claim: the TCK cannot request the presentation")
	}
	if exp, ok := j.Claims["exp"].(float64); !ok || time.Unix(int64(exp), 0).Before(time.Now()) {
		return v, errors.New("self-issued token expired or without `exp`")
	}
	doc, err := p.res.Documento(ctx, iss)
	if err != nil {
		return v, err
	}
	pub, err := p.res.ClavePublica(ctx, j.Kid())
	if err != nil {
		return v, err
	}
	if err := j.Verifica(pub); err != nil {
		return v, fmt.Errorf("self-issued token: %w", err)
	}
	v.paso("self-issued token from %s: signature verified", iss)
	if !contiene(cadenas(doc["capabilityInvocation"]), j.Kid()) {
		// EDC lo exige (CapabilityInvocationValidationRule); se avisa en vez de
		// fallar porque DCP no lo hace obligatorio.
		v.paso("WARNING: %s is not in capabilityInvocation; an EDC verifier would reject it", j.Kid())
	}
	cs := Servicio(doc, "CredentialService")
	if cs == "" {
		return v, fmt.Errorf("DID %s announces no CredentialService", iss)
	}

	// La consulta de presentacion: con un token del TCK que lleva dentro el
	// token de acceso que el llamante le dio.
	ahora := time.Now().Unix()
	consulta, err := p.cl.Firma(p.Kid, map[string]any{
		"iss": p.DID, "sub": p.DID, "aud": iss, "jti": Aleatorio(12),
		"iat": ahora, "nbf": ahora, "exp": ahora + 300, "token": j.Cadena("token"),
	})
	if err != nil {
		return v, err
	}
	ambitos := make([]string, 0, len(ex.Tipos))
	for _, t := range ex.Tipos {
		ambitos = append(ambitos, "org.eclipse.dspace.dcp.vc.type:"+t+":read")
	}
	cuerpo, _ := json.Marshal(map[string]any{
		"@context": []string{"https://identity.foundation/presentation-exchange/submission/v1", ContextoDCP},
		"type":     "PresentationQueryMessage", "scope": ambitos,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, p.res.Reescribe(strings.TrimRight(cs, "/")+"/presentations/query"), strings.NewReader(string(cuerpo)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+consulta)
	resp, err := cliente.Do(req)
	if err != nil {
		return v, fmt.Errorf("%w: Credential Service of %s: %v", ErrInalcanzable, iss, err)
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return v, fmt.Errorf("presentations/query answered %d: %.200s", resp.StatusCode, b)
	}
	var pr struct {
		Presentation []json.RawMessage `json:"presentation"`
	}
	if err := json.Unmarshal(b, &pr); err != nil || len(pr.Presentation) == 0 {
		return v, fmt.Errorf("PresentationResponseMessage without `presentation`: %.200s", b)
	}
	v.paso("presentations/query %v -> %d presentation(s)", ambitos, len(pr.Presentation))

	for _, raw := range pr.Presentation {
		var vp string
		if err := json.Unmarshal(raw, &vp); err != nil {
			return v, errors.New("non-JWT presentation: the TCK only verifies JOSE VPs")
		}
		if err := p.verificaVP(ctx, v, vp, iss, ex); err != nil {
			return v, err
		}
	}
	for _, t := range ex.Tipos {
		if !contiene(v.Tipos, t) {
			return v, fmt.Errorf("it presented no valid %s from a trusted issuer %v", t, ex.Emisores)
		}
	}
	return v, nil
}

func (p *Participante) verificaVP(ctx context.Context, v *Verificacion, vp, holder string, ex Exigencias) error {
	j, err := Decodifica(vp)
	if err != nil {
		return err
	}
	pub, err := p.res.ClavePublica(ctx, j.Kid())
	if err != nil {
		return err
	}
	if !strings.HasPrefix(j.Kid(), holder+"#") || j.Verifica(pub) != nil {
		return fmt.Errorf("the presentation is not signed by %s", holder)
	}
	if j.Cadena("type") == "EnvelopedVerifiablePresentation" {
		interior := strings.TrimPrefix(j.Cadena("id"), "data:application/vp+jwt,")
		if interior == j.Cadena("id") {
			return errors.New("EnvelopedVerifiablePresentation without `id: data:application/vp+jwt,…`")
		}
		return p.verificaVP(ctx, v, interior, holder, ex)
	}
	creds := j.Claims["verifiableCredential"]
	if vpc, ok := j.Claims["vp"].(map[string]any); ok { // VC 1.1
		creds = vpc["verifiableCredential"]
	}
	lista, _ := creds.([]any)
	for _, c := range lista {
		var vcJWT string
		switch x := c.(type) {
		case string:
			vcJWT = x
		case map[string]any:
			id, _ := x["id"].(string)
			vcJWT = strings.TrimPrefix(id, "data:application/vc+jwt,")
		}
		if err := p.verificaVC(ctx, v, vcJWT, holder, ex); err != nil {
			v.paso("credential discarded: %v", err)
		}
	}
	return nil
}

func (p *Participante) verificaVC(ctx context.Context, v *Verificacion, vc, holder string, ex Exigencias) error {
	j, err := Decodifica(vc)
	if err != nil {
		return err
	}
	tipos := tiposDe(vc)
	emisor := j.Cadena("iss")
	if s, ok := j.Claims["issuer"].(string); ok && emisor == "" {
		emisor = s
	}
	if len(ex.Emisores) > 0 && !contiene(ex.Emisores, emisor) {
		return fmt.Errorf("%v from %s: untrusted issuer", tipos, emisor)
	}
	pub, err := p.res.ClavePublica(ctx, j.Kid())
	if err != nil {
		return err
	}
	if err := j.Verifica(pub); err != nil {
		return fmt.Errorf("%v: %w", tipos, err)
	}
	if s := sujeto(j); s != holder {
		return fmt.Errorf("%v issued to %s, presented by %s", tipos, s, holder)
	}
	if hasta, _ := j.Claims["validUntil"].(string); hasta != "" {
		if t, err := time.Parse(time.RFC3339, hasta); err == nil && t.Before(time.Now()) {
			return fmt.Errorf("%v expired (%s)", tipos, hasta)
		}
	}
	v.Tipos = append(v.Tipos, tipos...)
	v.paso("%v from %s: issuer signature verified, subject = %s", tipos, emisor, holder)
	return nil
}

func sujeto(j *JWT) string {
	cs := j.Claims["credentialSubject"]
	if vc, ok := j.Claims["vc"].(map[string]any); ok {
		cs = vc["credentialSubject"]
	}
	// En VC-JWT el sujeto puede ir solo en `sub`: credentialSubject.id se omite.
	var id string
	switch x := cs.(type) {
	case map[string]any:
		id, _ = x["id"].(string)
	case []any:
		if len(x) > 0 {
			m, _ := x[0].(map[string]any)
			id, _ = m["id"].(string)
		}
	}
	if id != "" {
		return id
	}
	return j.Cadena("sub")
}

func contiene(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func cadenas(v any) []string {
	var out []string
	xs, _ := v.([]any)
	for _, x := range xs {
		switch y := x.(type) {
		case string:
			out = append(out, y)
		case map[string]any:
			if id, ok := y["id"].(string); ok {
				out = append(out, id)
			}
		}
	}
	return out
}
