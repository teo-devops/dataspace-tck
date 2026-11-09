// SPDX-License-Identifier: Apache-2.0

// Package edc: conductor para la Management API v4 de Eclipse EDC (1.0.x).
//
// Es la familia que se usa en el MVD y en los escenarios de dataspace-dsgen; el
// flujo es el mismo que el de las colecciones Bruno de esos escenarios, para
// que un resultado del TCK y uno de Bruno sean comparables.
package edc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/conductor"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

const (
	contexto  = "https://w3id.org/edc/connector/management/v2"
	protocolo = "dataspace-protocol-http:2025-1"
)

func init() {
	conductor.Registra("edc-mgmt-v4", func(cfg map[string]string, prefijo string) (conductor.Conductor, error) {
		g := strings.TrimRight(cfg[prefijo+".management"], "/")
		if g == "" {
			return nil, caso.Omitir{Motivo: fmt.Sprintf("missing `%s.management` (the Management API base URL, e.g. https://…/api/mgmt)", prefijo)}
		}
		if _, err := url.ParseRequestURI(g); err != nil {
			return nil, caso.Omitir{Motivo: fmt.Sprintf("`%s.management` is not a URL: %v", prefijo, err)}
		}
		return &edc{base: g + "/v4", cab: red.Cabeceras(cfg, prefijo)}, nil
	})
}

type edc struct {
	base string
	cab  http.Header
}

func (e *edc) pide(ctx context.Context, cx *caso.Contexto, metodo, ruta string, cuerpo any, quiero int) (red.Respuesta, error) {
	r, err := red.Pide(ctx, cx, metodo, e.base+ruta, e.cab, cuerpo)
	if err != nil {
		return r, err
	}
	if r.Estado != quiero {
		return r, fmt.Errorf("%s %s: expected %d and got %d", metodo, ruta, quiero, r.Estado)
	}
	return r, nil
}

func (e *edc) Catalogo(ctx context.Context, cx *caso.Contexto, cp conductor.Contraparte) ([]conductor.Oferta, error) {
	r, err := e.pide(ctx, cx, http.MethodPost, "/catalog/request", map[string]any{
		"@context": []string{contexto}, "@type": "CatalogRequest",
		"counterPartyAddress": cp.DSP, "counterPartyId": cp.ID, "protocol": protocolo,
		"querySpec": map[string]int{"offset": 0, "limit": 100},
	}, http.StatusOK)
	if err != nil {
		return nil, err
	}
	var cat struct {
		Dataset json.RawMessage `json:"dataset"`
	}
	if err := r.JSON(&cat); err != nil {
		return nil, err
	}
	var ofertas []conductor.Oferta
	for _, d := range unoOVarios(cat.Dataset) {
		var ds struct {
			ID        string          `json:"@id"`
			HasPolicy json.RawMessage `json:"hasPolicy"`
		}
		if json.Unmarshal(d, &ds) != nil {
			continue
		}
		for _, p := range unoOVarios(ds.HasPolicy) {
			ofertas = append(ofertas, conductor.Oferta{Dataset: ds.ID, Politica: p})
		}
	}
	return ofertas, nil
}

func (e *edc) Negocia(ctx context.Context, cx *caso.Contexto, cp conductor.Contraparte, o conductor.Oferta) (string, error) {
	// EDC exige que la politica lleve el assigner (el proveedor) y el target.
	var pol map[string]any
	if err := json.Unmarshal(o.Politica, &pol); err != nil {
		return "", fmt.Errorf("unreadable offer policy: %w", err)
	}
	if _, ok := pol["assigner"]; !ok {
		pol["assigner"] = cp.ID
	}
	if _, ok := pol["target"]; !ok {
		pol["target"] = o.Dataset
	}
	r, err := e.pide(ctx, cx, http.MethodPost, "/contractnegotiations", map[string]any{
		"@context": []string{contexto}, "@type": "ContractRequest",
		"counterPartyAddress": cp.DSP, "counterPartyId": cp.ID, "protocol": protocolo,
		"policy": pol, "callbackAddresses": []any{},
	}, http.StatusOK)
	if err != nil {
		return "", err
	}
	return idDe(r)
}

func (e *edc) Negociacion(ctx context.Context, cx *caso.Contexto, id string) (string, string, string, error) {
	r, err := e.pide(ctx, cx, http.MethodGet, "/contractnegotiations/"+url.PathEscape(id), nil, http.StatusOK)
	if err != nil {
		return "", "", "", err
	}
	var n struct {
		State               string `json:"state"`
		ContractAgreementID string `json:"contractAgreementId"`
		ErrorDetail         string `json:"errorDetail"`
	}
	return n.State, n.ContractAgreementID, n.ErrorDetail, r.JSON(&n)
}

func (e *edc) Transfiere(ctx context.Context, cx *caso.Contexto, cp conductor.Contraparte, dataset, acuerdo, tipo string, destino map[string]string) (string, error) {
	cuerpo := map[string]any{
		"@context": []string{contexto}, "@type": "TransferRequest",
		"assetId": dataset, "counterPartyAddress": cp.DSP, "connectorId": cp.ID,
		"contractId": acuerdo, "protocol": protocolo, "transferType": tipo,
	}
	// Lo que el consumidor le pide a su plano de datos, como `destino` en un
	// PUSH: va en dataplaneMetadata, que EDC copia al /prepare. El antiguo
	// `dataDestination` lo descarta la expansion JSON-LD de la API v4 sin
	// avisar. Y sin `@type` se pierde `properties`, tambien en silencio.
	if len(destino) > 0 {
		props := map[string]any{}
		for k, v := range destino {
			props[k] = v
		}
		cuerpo["dataplaneMetadata"] = map[string]any{"@type": "DataplaneMetadata", "properties": props}
	}
	r, err := e.pide(ctx, cx, http.MethodPost, "/transferprocesses", cuerpo, http.StatusOK)
	if err != nil {
		return "", err
	}
	return idDe(r)
}

func (e *edc) Transferencia(ctx context.Context, cx *caso.Contexto, id string) (string, string, error) {
	r, err := e.pide(ctx, cx, http.MethodGet, "/transferprocesses/"+url.PathEscape(id), nil, http.StatusOK)
	if err != nil {
		return "", "", err
	}
	var t struct {
		State       string `json:"state"`
		ErrorDetail string `json:"errorDetail"`
	}
	return t.State, t.ErrorDetail, r.JSON(&t)
}

func (e *edc) Termina(ctx context.Context, cx *caso.Contexto, id string) error {
	r, err := red.Pide(ctx, cx, http.MethodPost, e.base+"/transferprocesses/"+url.PathEscape(id)+"/terminate", e.cab,
		map[string]any{"@context": []string{contexto}, "@type": "TerminateTransfer", "reason": "dataspace-tck"})
	if err != nil {
		return err
	}
	if r.Estado != http.StatusOK && r.Estado != http.StatusNoContent {
		return fmt.Errorf("terminate: answered %d", r.Estado)
	}
	return nil
}

// Vias: GET /v4/dataplanes, un `allowedTransferTypes` por plano registrado.
// Es lo que mira el control plane para elegir plano, con igualdad exacta.
func (e *edc) Vias(ctx context.Context, cx *caso.Contexto) ([]conductor.Via, error) {
	r, err := e.pide(ctx, cx, http.MethodGet, "/dataplanes", nil, http.StatusOK)
	if err != nil {
		return nil, err
	}
	var planos []struct {
		ID      string   `json:"@id"`
		State   string   `json:"state"`
		Tipos   []string `json:"allowedTransferTypes"`
		Antiguo []string `json:"https://w3id.org/edc/v0.0.1/ns/allowedTransferTypes"`
	}
	if err := r.JSON(&planos); err != nil {
		return nil, fmt.Errorf("GET /dataplanes: unreadable response: %w", err)
	}
	var out []conductor.Via
	for _, p := range planos {
		for _, t := range append(p.Tipos, p.Antiguo...) {
			out = append(out, conductor.Via{Formato: t, Plano: p.ID, Estado: p.State})
		}
	}
	return out, nil
}

func idDe(r red.Respuesta) (string, error) {
	var x struct {
		ID string `json:"@id"`
	}
	if err := r.JSON(&x); err != nil {
		return "", err
	}
	if x.ID == "" {
		return "", fmt.Errorf("the response carries no `@id`")
	}
	return x.ID, nil
}

// JSON-LD compactado: un valor unico viene como objeto y varios como lista.
func unoOVarios(raw json.RawMessage) []json.RawMessage {
	s := strings.TrimSpace(string(raw))
	switch {
	case s == "" || s == "null":
		return nil
	case strings.HasPrefix(s, "["):
		var xs []json.RawMessage
		_ = json.Unmarshal(raw, &xs)
		return xs
	default:
		return []json.RawMessage{raw}
	}
}
