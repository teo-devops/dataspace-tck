// SPDX-License-Identifier: Apache-2.0

// Package contraparte: el TCK como CONSUMIDOR DSP 2025-1, con su propia
// identidad DCP, frente al proveedor bajo prueba.
//
// Es el «virtual connector» de los TCK de upstream, pero autenticado de
// verdad: cada peticion lleva un token autofirmado por el DID del TCK, y el
// proveedor tiene que ir a por su presentacion y verificarla. Asi una empresa
// prueba su proveedor sin tener un segundo conector, y se prueba de paso que
// aplica DCP y sus politicas de acceso.
//
// Los mensajes que el proveedor devuelve (acuerdo, eventos, inicio de
// transferencia) llegan al callbackAddress del TCK: <base del DID>/dsp.
package contraparte

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/red"
	"github.com/teo-devops/dataspace-tck/internal/sumidero"
)

const ContextoDSP = "https://w3id.org/dspace/2025/1/context.jsonld"

// Mensaje recibido del proveedor en el callback.
type Mensaje struct {
	Ruta   string
	Tipo   string
	Cuerpo map[string]any
	Token  string // "verified", o por que no
}

type proceso struct {
	proveedorPid string
	llegan       chan Mensaje
}

// Cliente DSP del TCK frente a un proveedor.
type Cliente struct {
	P           *identidad.Participante
	Res         *identidad.Resolutor
	DSP         string // URL DSP del proveedor, tal como la alcanza el TCK
	ProveedorID string

	mu        sync.Mutex
	procesos  map[string]*proceso // consumerPid -> proceso
	recibidos []Mensaje
	formatos  map[string][]string           // dataset -> `format` de sus distribuciones
	sumideros map[string]*sumidero.Sumidero // id -> destino de un PUSH

	// Contiene es el texto que el dato tiene que traer (esperado.contiene):
	// un sumidero lo busca mientras el dato pasa, porque despues ya no esta.
	Contiene string
}

// Formatos de transferencia que el catalogo ofrece para un dataset (los
// `format` de sus `distribution`), tal como los vio el ultimo Catalogo.
func (c *Cliente) Formatos(dataset string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.formatos[dataset]
}

func Nuevo(p *identidad.Participante, res *identidad.Resolutor, dsp, proveedorID string) *Cliente {
	c := &Cliente{P: p, Res: res, DSP: strings.TrimRight(dsp, "/"), ProveedorID: proveedorID, procesos: map[string]*proceso{}, sumideros: map[string]*sumidero.Sumidero{}}
	p.DSP = http.HandlerFunc(c.recibe)
	return c
}

// Callback que se anuncia al proveedor.
func (c *Cliente) Callback() string { return c.P.Base + "/dsp" }

// Recibidos devuelve y vacia los mensajes recibidos (evidencia).
func (c *Cliente) Recibidos() []Mensaje {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := c.recibidos
	c.recibidos = nil
	return m
}

func (c *Cliente) pide(ctx context.Context, cx *caso.Contexto, metodo, ruta string, cuerpo any) (red.Respuesta, error) {
	tok, err := c.P.TokenAutoemitido(c.ProveedorID)
	if err != nil {
		return red.Respuesta{}, err
	}
	cx.Secreto(tok)
	return red.Pide(ctx, cx, metodo, c.DSP+ruta, http.Header{"Authorization": {"Bearer " + tok}}, cuerpo)
}

// ----------------------------------------------------------------- catalogo

// Catalogo pide el catalogo por DSP. Devuelve el codigo y, si es 200, las
// ofertas de cada dataset (dataset -> ofertas tal cual).
func (c *Cliente) Catalogo(ctx context.Context, cx *caso.Contexto) (int, map[string][]map[string]any, error) {
	r, err := c.pide(ctx, cx, http.MethodPost, "/catalog/request", map[string]any{
		"@context": []string{ContextoDSP}, "@type": "CatalogRequestMessage", // sin `filter`: EDC 1.0 lo lee como QuerySpec y un [] da 400
	})
	if err != nil || r.Estado != http.StatusOK {
		return r.Estado, nil, err
	}
	var cat map[string]any
	if err := r.JSON(&cat); err != nil {
		return r.Estado, nil, err
	}
	out := map[string][]map[string]any{}
	formatos := map[string][]string{}
	for _, d := range lista(cat["dataset"]) {
		dm, _ := d.(map[string]any)
		id, _ := dm["@id"].(string)
		for _, dist := range lista(dm["distribution"]) {
			dd, _ := dist.(map[string]any)
			switch f := dd["format"].(type) {
			case string:
				formatos[id] = append(formatos[id], f)
			case map[string]any:
				if s, ok := f["@id"].(string); ok {
					formatos[id] = append(formatos[id], s)
				}
			}
		}
		for _, pol := range lista(dm["hasPolicy"]) {
			if pm, ok := pol.(map[string]any); ok {
				out[id] = append(out[id], pm)
			}
		}
		if _, ok := out[id]; !ok && id != "" {
			out[id] = nil
		}
	}
	c.mu.Lock()
	c.formatos = formatos
	c.mu.Unlock()
	return r.Estado, out, nil
}

// ------------------------------------------------------------- negociacion

// Negocia envia ContractRequestMessage con la oferta del catalogo y espera el
// acuerdo; lo verifica y espera FINALIZED. Devuelve el id del acuerdo.
func (c *Cliente) Negocia(ctx context.Context, cx *caso.Contexto, dataset string, oferta map[string]any) (string, error) {
	cpid := "urn:uuid:tck-" + identidad.Aleatorio(12)
	pr := c.alta(cpid)
	o := map[string]any{}
	for k, v := range oferta {
		o[k] = v
	}
	o["@type"], o["target"] = "Offer", dataset
	if _, ok := o["assigner"]; !ok {
		o["assigner"] = c.ProveedorID
	}
	r, err := c.pide(ctx, cx, http.MethodPost, "/negotiations/request", map[string]any{
		"@context": []string{ContextoDSP}, "@type": "ContractRequestMessage",
		"consumerPid": cpid, "offer": o, "callbackAddress": c.Callback(),
	})
	if err != nil {
		return "", err
	}
	if r.Estado/100 != 2 {
		return "", fmt.Errorf("ContractRequestMessage: answered %d", r.Estado)
	}
	var neg map[string]any
	_ = r.JSON(&neg)
	pr.proveedorPid, _ = neg["providerPid"].(string)

	acuerdo, err := c.espera(ctx, pr, "ContractAgreementMessage", 60*time.Second)
	if err != nil {
		return "", err
	}
	if p, _ := acuerdo.Cuerpo["providerPid"].(string); p != "" {
		pr.proveedorPid = p
	}
	ag, _ := acuerdo.Cuerpo["agreement"].(map[string]any)
	agID, _ := ag["@id"].(string)
	if agID == "" {
		return "", errors.New("ContractAgreementMessage without `agreement.@id`")
	}
	r, err = c.pide(ctx, cx, http.MethodPost, "/negotiations/"+pr.proveedorPid+"/agreement/verification", map[string]any{
		"@context": []string{ContextoDSP}, "@type": "ContractAgreementVerificationMessage",
		"consumerPid": cpid, "providerPid": pr.proveedorPid,
	})
	if err != nil {
		return "", err
	}
	if r.Estado/100 != 2 {
		return "", fmt.Errorf("ContractAgreementVerificationMessage: answered %d", r.Estado)
	}
	ev, err := c.espera(ctx, pr, "ContractNegotiationEventMessage", 60*time.Second)
	if err != nil {
		return "", err
	}
	if t, _ := ev.Cuerpo["eventType"].(string); t != "FINALIZED" {
		return "", fmt.Errorf("event %q; expected FINALIZED", t)
	}
	return agID, nil
}

// ----------------------------------------------------------- transferencia

// DireccionDatos de la transferencia: en PULL, la del TransferStartMessage
// (de donde lee el TCK); en PUSH, el sumidero al que se envia el dato.
type DireccionDatos struct {
	Endpoint string
	Token    string
	Sumidero *sumidero.Sumidero
}

// EDCEndpoint: el nombre con el que EDC lleva el endpoint en endpointProperties.
const EDCEndpoint = "https://w3id.org/edc/v0.0.1/ns/endpoint"

// EsPush: en PUSH el proveedor envia el dato a un destino del consumidor.
func EsPush(formato string) bool { return strings.HasSuffix(formato, "-PUSH") }

// Transfiere envia TransferRequestMessage y espera TransferStartMessage.
func (c *Cliente) Transfiere(ctx context.Context, cx *caso.Contexto, acuerdo, formato string) (string, DireccionDatos, error) {
	cpid := "urn:uuid:tck-" + identidad.Aleatorio(12)
	pr := c.alta(cpid)
	msg := map[string]any{
		"@context": []string{ContextoDSP}, "@type": "TransferRequestMessage",
		"consumerPid": cpid, "agreementId": acuerdo, "format": formato, "callbackAddress": c.Callback(),
	}
	// En PUSH el destino lo pone el consumidor en su TransferRequestMessage
	// (DSP 2025-1 §Transfer Process: dataAddress). Es un sumidero del TCK con
	// un token propio, que el plano de datos del proveedor manda como Bearer.
	var sum *sumidero.Sumidero
	if EsPush(formato) {
		tok := identidad.Aleatorio(24)
		sum = sumidero.Nuevo(identidad.Aleatorio(12), tok, c.Contiene)
		c.mu.Lock()
		c.sumideros[sum.ID] = sum
		c.mu.Unlock()
		cx.Secreto(tok)
		// El destino va dos veces: en `endpoint`, como dice DSP, y como
		// endpointProperty edc:endpoint, que es lo unico que lee EDC 1.0 de
		// proveedor (JsonObjectToDataAddressDspaceTransformer ignora `endpoint`;
		// un EDC consumidor manda las dos y por eso entre EDC funciona).
		destino := c.P.Base + "/dsp/sink/" + sum.ID
		msg["dataAddress"] = map[string]any{
			"@type": "DataAddress", "endpointType": "https://w3id.org/idsa/v4.1/HTTP",
			"endpoint": destino,
			"endpointProperties": []map[string]any{
				{"@type": "EndpointProperty", "name": EDCEndpoint, "value": destino},
				// access_token lo lee EDC; authorization y authType son los de Data Plane Signaling.
				{"@type": "EndpointProperty", "name": "access_token", "value": tok},
				{"@type": "EndpointProperty", "name": "authorization", "value": tok},
				{"@type": "EndpointProperty", "name": "authType", "value": "bearer"},
			},
		}
	}
	r, err := c.pide(ctx, cx, http.MethodPost, "/transfers/request", msg)
	if err != nil {
		return cpid, DireccionDatos{}, err
	}
	if r.Estado/100 != 2 {
		return cpid, DireccionDatos{}, fmt.Errorf("TransferRequestMessage: answered %d", r.Estado)
	}
	var tp map[string]any
	_ = r.JSON(&tp)
	pr.proveedorPid, _ = tp["providerPid"].(string)
	ini, err := c.espera(ctx, pr, "TransferStartMessage", 90*time.Second)
	if err != nil {
		return cpid, DireccionDatos{}, err
	}
	if p, _ := ini.Cuerpo["providerPid"].(string); p != "" {
		pr.proveedorPid = p
	}
	if sum != nil {
		// En PUSH no hay nada que leer: el dato viene de camino al sumidero.
		return cpid, DireccionDatos{Endpoint: c.P.Base + "/dsp/sink/" + sum.ID, Sumidero: sum}, nil
	}
	da, _ := ini.Cuerpo["dataAddress"].(map[string]any)
	if da == nil {
		return cpid, DireccionDatos{}, errors.New("TransferStartMessage without dataAddress: a PULL cannot read the data")
	}
	d := DireccionDatos{}
	d.Endpoint, _ = da["endpoint"].(string)
	for _, p := range lista(da["endpointProperties"]) {
		pm, _ := p.(map[string]any)
		n, _ := pm["name"].(string)
		v, _ := pm["value"].(string)
		if n == "authorization" || n == "access_token" || strings.HasSuffix(n, "/authorization") {
			d.Token = strings.TrimPrefix(v, "Bearer ")
		}
		if d.Endpoint == "" && strings.HasSuffix(n, "endpoint") {
			d.Endpoint = v
		}
	}
	if d.Endpoint == "" {
		return cpid, d, errors.New("dataAddress without endpoint")
	}
	cx.Secreto(d.Token)
	return cpid, d, nil
}

// Termina la transferencia desde el consumidor.
func (c *Cliente) Termina(ctx context.Context, cx *caso.Contexto, cpid string) error {
	c.mu.Lock()
	pr := c.procesos[cpid]
	c.mu.Unlock()
	if pr == nil || pr.proveedorPid == "" {
		return errors.New("there is no transfer to terminate")
	}
	r, err := c.pide(ctx, cx, http.MethodPost, "/transfers/"+pr.proveedorPid+"/termination", map[string]any{
		"@context": []string{ContextoDSP}, "@type": "TransferTerminationMessage",
		"consumerPid": cpid, "providerPid": pr.proveedorPid, "code": "tck",
	})
	if err != nil {
		return err
	}
	if r.Estado/100 != 2 {
		return fmt.Errorf("TransferTerminationMessage: answered %d", r.Estado)
	}
	return nil
}

// ---------------------------------------------------------------- callbacks

func (c *Cliente) alta(cpid string) *proceso {
	pr := &proceso{llegan: make(chan Mensaje, 8)}
	c.mu.Lock()
	c.procesos[cpid] = pr
	c.mu.Unlock()
	return pr
}

func (c *Cliente) espera(ctx context.Context, pr *proceso, tipo string, max time.Duration) (Mensaje, error) {
	limite := time.After(max)
	for {
		select {
		case m := <-pr.llegan:
			if m.Tipo == tipo {
				return m, nil
			}
			if strings.HasSuffix(m.Tipo, "TerminationMessage") {
				return m, fmt.Errorf("the provider terminated the process: %v", m.Cuerpo["reason"])
			}
		case <-limite:
			return Mensaje{}, fmt.Errorf("%s did not arrive within %s: can the provider reach the TCK callback (%s)?", tipo, max, c.Callback())
		case <-ctx.Done():
			return Mensaje{}, ctx.Err()
		}
	}
}

// recibe atiende POST /negotiations/{cpid}/... y /transfers/{cpid}/...
func (c *Cliente) recibe(w http.ResponseWriter, r *http.Request) {
	// El destino de un PUSH cuelga de la misma base que los callbacks DSP,
	// pero no es DSP: lo protege su propio token, no el del proveedor.
	if id, ok := strings.CutPrefix(r.URL.Path, "/sink/"); ok {
		c.mu.Lock()
		s := c.sumideros[id]
		c.mu.Unlock()
		if s == nil {
			http.NotFound(w, r)
			return
		}
		s.ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	partes := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(partes) < 3 {
		http.NotFound(w, r)
		return
	}
	cpid := partes[1]
	estado := c.verificaToken(r)
	var cuerpo map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&cuerpo); err != nil {
		http.Error(w, "JSON ilegible", http.StatusBadRequest)
		return
	}
	tipo, _ := cuerpo["@type"].(string)
	m := Mensaje{Ruta: r.URL.Path, Tipo: tipo, Cuerpo: cuerpo, Token: estado}
	c.mu.Lock()
	c.recibidos = append(c.recibidos, m)
	pr := c.procesos[cpid]
	c.mu.Unlock()
	if strings.HasPrefix(estado, "rejected") {
		http.Error(w, estado, http.StatusUnauthorized)
		return
	}
	if pr == nil {
		http.Error(w, "unknown process", http.StatusNotFound)
		return
	}
	select {
	case pr.llegan <- m:
	default:
	}
	w.WriteHeader(http.StatusOK)
}

// verificaToken: el proveedor tambien se identifica al llamarnos. Se exige que
// el token vaya dirigido al TCK y venga del proveedor; la firma, si su DID es
// resoluble desde el TCK.
func (c *Cliente) verificaToken(r *http.Request) string {
	cab := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if cab == "" {
		return "rejected: no token"
	}
	j, err := identidad.Decodifica(cab)
	if err != nil {
		return "rejected: " + err.Error()
	}
	if j.Cadena("iss") != c.ProveedorID {
		return fmt.Sprintf("rejected: iss %q is not the provider", j.Cadena("iss"))
	}
	ok := false
	for _, a := range j.Audiencia() {
		ok = ok || a == c.P.DID
	}
	if !ok {
		return fmt.Sprintf("rejected: aud %v is not the TCK", j.Audiencia())
	}
	pub, err := c.Res.ClavePublica(r.Context(), j.Kid())
	if err != nil {
		return "accepted without verifying the signature: " + err.Error()
	}
	if err := j.Verifica(pub); err != nil {
		return "rejected: " + err.Error()
	}
	return "verified"
}

func lista(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case nil:
		return nil
	default:
		return []any{x}
	}
}
