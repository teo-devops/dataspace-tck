// SPDX-License-Identifier: Apache-2.0

// Package conductor: como el TCK le pide a un conector que haga algo.
//
// DSP estandariza lo que se dicen dos conectores, pero no como se le ordena a
// uno que empiece: cada implementacion tiene su API de gestion (la de EDC, la
// de Tractus-X, la de TNO TSG…). Un conductor traduce las cinco ordenes que
// necesita el nivel interop a la API de una familia de conectores. Es el mismo
// papel que los endpoints `negotiation.initiate.url` / `transfer.initiate.url`
// del dsp-tck de upstream, pero sin exigir al conector que exponga nada nuevo.
package conductor

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/teo-devops/dataspace-tck/internal/caso"
)

// Contraparte es el otro conector, tal como lo ve DSP.
type Contraparte struct {
	DSP string // URL DSP versionada
	ID  string // participantId (un DID en un dataspace con DCP)
}

// Oferta de un dataset del catalogo: el @id del dataset y la politica tal cual,
// para devolverla sin tocar al negociar.
type Oferta struct {
	Dataset  string
	Politica json.RawMessage
}

// Conductor es una familia de API de gestion.
type Conductor interface {
	Catalogo(ctx context.Context, cx *caso.Contexto, cp Contraparte) ([]Oferta, error)
	Negocia(ctx context.Context, cx *caso.Contexto, cp Contraparte, o Oferta) (id string, err error)
	Negociacion(ctx context.Context, cx *caso.Contexto, id string) (estado, acuerdo, detalle string, err error)
	// metadatos: lo que el consumidor pide a su plano de datos (en EDC,
	// dataplaneMetadata.properties; p. ej. `destino` en un PUSH).
	Transfiere(ctx context.Context, cx *caso.Contexto, cp Contraparte, dataset, acuerdo, tipo string, metadatos map[string]string) (id string, err error)
	Transferencia(ctx context.Context, cx *caso.Contexto, id string) (estado, detalle string, err error)
	Termina(ctx context.Context, cx *caso.Contexto, id string) error
	// Vias: las vias de transferencia que el conector tiene, de sus planos de
	// datos registrados. DSP no fija la lista: cada plano de datos trae las suyas.
	Vias(ctx context.Context, cx *caso.Contexto) ([]Via, error)
}

// Via es un formato de transferencia (`transferType` en EDC, `format` en el
// catalogo DSP) y el plano de datos que lo sirve.
type Via struct {
	Formato string `json:"format"`
	Plano   string `json:"data_plane"`
	Estado  string `json:"state,omitempty"`
}

// Fabrica crea un conductor a partir de la configuracion bajo un prefijo
// (`consumer`), que es donde estan su URL de gestion y sus cabeceras.
type Fabrica func(cfg map[string]string, prefijo string) (Conductor, error)

var familias = map[string]Fabrica{}

func Registra(nombre string, f Fabrica) { familias[nombre] = f }

// Para devuelve el conductor que declara `<prefijo>.driver`.
func Para(cfg map[string]string, prefijo string) (Conductor, error) {
	n := cfg[prefijo+".driver"]
	if n == "" {
		return nil, caso.Omitir{Motivo: fmt.Sprintf("missing `%s.driver` (one of: %v)", prefijo, Familias())}
	}
	f, ok := familias[n]
	if !ok {
		return nil, caso.Omitir{Motivo: fmt.Sprintf("unknown driver `%s` (available: %v)", n, Familias())}
	}
	return f(cfg, prefijo)
}

func Familias() []string {
	out := make([]string, 0, len(familias))
	for n := range familias {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
