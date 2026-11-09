// SPDX-License-Identifier: Apache-2.0

// Package dsp: casos del nivel protocolo. Hablan DSP 2025-1 directamente con
// el conector bajo prueba, sin pasar por su API de gestion.
//
// Sin identidad del dataspace (DCP) el TCK es un anonimo, y eso marca lo que
// este nivel puede afirmar hoy: que el conector publica sus versiones, y que a
// un anonimo NO le da nada. Lo que exige ser un participante de confianza
// (catalogo, negociacion, transferencia por DSP) va en el nivel interop, por
// el conductor, hasta que el TCK tenga identidad propia (docs/hoja-de-ruta.md).
package dsp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

const (
	contexto2025 = "https://w3id.org/dspace/2025/1/context.jsonld"
	refVersiones = "DSP 2025-1 §Exposure of Dataspace Protocol Versions"
)

func init() {
	caso.Registra(
		caso.Caso{
			ID: "PRO:01-01", Nivel: caso.Protocolo, Obligatorio: true,
			Titulo:     "Publishes its DSP versions at /.well-known/dspace-version",
			Referencia: refVersiones,
			Ejecutar:   versiones,
		},
		caso.Caso{
			ID: "PRO:01-02", Nivel: caso.Protocolo, Obligatorio: true,
			Titulo:     "Announces version 2025-1 at the configured path",
			Referencia: refVersiones,
			Depende:    []string{"PRO:01-01"},
			Ejecutar:   version2025,
		},
		caso.Caso{
			ID: "PRO:02-01", Nivel: caso.Protocolo, Obligatorio: true,
			Titulo:     "Does not hand out the catalog to a request without identity",
			Referencia: "DSP 2025-1 §Catalog Protocol; DCP (the consumer identifies itself with a token)",
			Ejecutar:   anonimo("catalog/request", map[string]any{"@context": []string{contexto2025}, "@type": "CatalogRequestMessage"}),
		},
		caso.Caso{
			ID: "PRO:02-02", Nivel: caso.Protocolo, Obligatorio: true,
			Titulo:     "Rejects a token it cannot verify",
			Referencia: "DCP §Verifiable Presentation Protocol (consumer self-issued token)",
			Ejecutar:   tokenFalso,
		},
		caso.Caso{
			ID: "PRO:03-01", Nivel: caso.Protocolo, Obligatorio: true,
			Titulo:     "Does not reveal whether someone else's negotiation exists",
			Referencia: "DSP 2025-1 §Contract Negotiation Protocol (GET /negotiations/:providerPid)",
			Ejecutar:   negociacionAjena,
		},
		caso.Caso{
			ID: "PRO:03-02", Nivel: caso.Protocolo, Obligatorio: true,
			Titulo:     "Protocol errors are DSP messages, not HTML pages",
			Referencia: "DSP 2025-1 §Error messages (CatalogError, ContractNegotiationError…)",
			Depende:    []string{"PRO:02-01"},
			Ejecutar:   errorTipado,
		},
	)
}

// dspURL es por donde llega el TCK al protocolo del proveedor. Suele ser la
// misma que usa el consumidor (`provider.dsp`); cuando no —un nombre interno
// de cluster que el TCK no resuelve—, el plan da `provider.dsp_tck`.
func dspURL(cx *caso.Contexto) (string, error) {
	u := strings.TrimRight(cx.Config["provider.dsp_tck"], "/")
	if u == "" {
		u = strings.TrimRight(cx.Config["provider.dsp"], "/")
	}
	if u == "" {
		return "", caso.Omitir{Motivo: "missing `provider.dsp` (the connector's versioned DSP URL, e.g. https://…/api/dsp/2025-1)"}
	}
	return u, nil
}

// La base es donde vive /.well-known: la URL DSP sin el segmento de version,
// salvo que el plan la de explicita.
func dspBase(cx *caso.Contexto) (string, error) {
	if b := strings.TrimRight(cx.Config["provider.dsp_base"], "/"); b != "" {
		return b, nil
	}
	u, err := dspURL(cx)
	if err != nil {
		return "", err
	}
	if i := strings.LastIndex(u, "/"); i > len("https://") {
		return u[:i], nil
	}
	return u, nil
}

type versionesDSP struct {
	ProtocolVersions []struct {
		Version string `json:"version"`
		Path    string `json:"path"`
		Binding string `json:"binding"`
	} `json:"protocolVersions"`
}

func leeVersiones(ctx context.Context, cx *caso.Contexto) (*versionesDSP, error) {
	base, err := dspBase(cx)
	if err != nil {
		return nil, err
	}
	r, err := red.Pide(ctx, cx, http.MethodGet, base+"/.well-known/dspace-version", nil, nil)
	if err != nil {
		return nil, err
	}
	if r.Estado != http.StatusOK {
		return nil, fmt.Errorf("expected 200 and got %d", r.Estado)
	}
	var v versionesDSP
	if err := r.JSON(&v); err != nil {
		return nil, err
	}
	return &v, nil
}

func versiones(ctx context.Context, cx *caso.Contexto) error {
	v, err := leeVersiones(ctx, cx)
	if err != nil {
		return err
	}
	if len(v.ProtocolVersions) == 0 {
		return fmt.Errorf("`protocolVersions` empty or missing")
	}
	for _, p := range v.ProtocolVersions {
		if p.Version == "" || p.Path == "" {
			return fmt.Errorf("a `protocolVersions` entry without `version` or `path`: %+v", p)
		}
	}
	return nil
}

func version2025(ctx context.Context, cx *caso.Contexto) error {
	v, err := leeVersiones(ctx, cx)
	if err != nil {
		return err
	}
	u, _ := dspURL(cx)
	for _, p := range v.ProtocolVersions {
		if p.Version != "2025-1" {
			continue
		}
		if !strings.HasSuffix(u, strings.TrimRight(p.Path, "/")) {
			return fmt.Errorf("announces 2025-1 at `%s`, but the plan uses it at %s: a consumer following the announcement would not get there", p.Path, u)
		}
		if p.Binding != "" && !strings.EqualFold(p.Binding, "HTTPS") {
			return fmt.Errorf("binding `%s`; the only one defined in 2025-1 is HTTPS", p.Binding)
		}
		return nil
	}
	return fmt.Errorf("does not announce version 2025-1")
}

func anonimo(ruta string, cuerpo map[string]any) func(context.Context, *caso.Contexto) error {
	return func(ctx context.Context, cx *caso.Contexto) error {
		u, err := dspURL(cx)
		if err != nil {
			return err
		}
		r, err := red.Pide(ctx, cx, http.MethodPost, u+"/"+ruta, nil, cuerpo)
		if err != nil {
			return err
		}
		cx.Compartido["dsp.error.anonimo"] = string(r.Cuerpo)
		return rechazo(r.Estado)
	}
}

func tokenFalso(ctx context.Context, cx *caso.Contexto) error {
	u, err := dspURL(cx)
	if err != nil {
		return err
	}
	// Un JWT bien formado, firmado con nada: alg none. Si el conector lo acepta,
	// cualquiera puede hacerse pasar por cualquiera.
	falso := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0." +
		"eyJpc3MiOiJkaWQ6d2ViOnRjay5pbnZhbGlkIiwic3ViIjoiZGlkOndlYjp0Y2suaW52YWxpZCJ9."
	cab := http.Header{"Authorization": {"Bearer " + falso}}
	r, err := red.Pide(ctx, cx, http.MethodPost, u+"/catalog/request", cab,
		map[string]any{"@context": []string{contexto2025}, "@type": "CatalogRequestMessage"})
	if err != nil {
		return err
	}
	return rechazo(r.Estado)
}

func negociacionAjena(ctx context.Context, cx *caso.Contexto) error {
	u, err := dspURL(cx)
	if err != nil {
		return err
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	r, err := red.Pide(ctx, cx, http.MethodGet, u+"/negotiations/urn:uuid:tck-"+hex.EncodeToString(b), nil, nil)
	if err != nil {
		return err
	}
	// 401/403 (no sabe quien eres) o 404 (no existe para ti) son correctos;
	// un 200 o un 5xx no.
	if r.Estado == http.StatusNotFound {
		return nil
	}
	return rechazo(r.Estado)
}

func errorTipado(ctx context.Context, cx *caso.Contexto) error {
	cuerpo := cx.Compartido["dsp.error.anonimo"]
	if strings.HasPrefix(strings.TrimSpace(cuerpo), "<") {
		return fmt.Errorf("the rejection is HTML, not a DSP error message")
	}
	if !strings.Contains(cuerpo, "Error") || !strings.Contains(cuerpo, "@type") {
		return fmt.Errorf("the rejection is not a typed DSP message (`@type: …Error`): %.200s", cuerpo)
	}
	return nil
}

func rechazo(estado int) error {
	switch {
	case estado == http.StatusUnauthorized || estado == http.StatusForbidden:
		return nil
	case estado >= 200 && estado < 300:
		return fmt.Errorf("answered %d to an unidentified caller: it hands data to an anonymous party", estado)
	case estado >= 500:
		return fmt.Errorf("answered %d: an internal error for an unauthenticated request", estado)
	default:
		return fmt.Errorf("answered %d; expected 401 or 403", estado)
	}
}
