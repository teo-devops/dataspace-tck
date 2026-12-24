// SPDX-License-Identifier: Apache-2.0

// Package proveedor: el TCK como PROVEEDOR DSP 2025-1, frente a un consumidor
// bajo prueba.
//
// Ofrece un unico dataset de dato sintetico, verifica con DCP a quien le pide
// algo (token autofirmado + presentacion) y lleva la negociacion y la
// transferencia del lado proveedor. El dato sale de la fuente sintetica, con la
// semilla del proceso: el TCK sabe su huella sin guardarlo. En PULL cuenta los
// bytes que el consumidor se lleva; en PUSH los envia al destino que el
// consumidor puso en su TransferRequestMessage y cuenta los que acepta.
package proveedor

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/datos"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/red"
	"github.com/teo-devops/dataspace-tck/internal/sumidero"
)

const (
	ContextoDSP = "https://w3id.org/dspace/2025/1/context.jsonld"
	Dataset     = "tck-sintetico"
	PrefijoPid  = "urn:uuid:tckp-" // los procesos del lado proveedor del TCK
)

// Evento: lo que el consumidor hizo y lo que el TCK le respondio.
type Evento struct {
	Tipo    string // CatalogRequest, ContractRequest, Verification, TransferRequest, Termination, Descarga, Envio…
	DID     string
	Detalle string
	Pasos   []string // la verificacion DCP, paso a paso
	Error   string
}

// Modos de DestinoPush.
const (
	PushConector = "connector" // el que publica el consumidor en su TransferRequestMessage (DSP)
	PushTCK      = "tck"       // un sumidero del TCK que emula el del consumidor y enseña lo que llega
	PushPropio   = "own"       // uno que da quien prueba: su servidor, una URL prefirmada de S3…
)

// DestinoPush elige a donde envia el TCK el dato de un PUSH. Fuera del modo
// conector el destino del consumidor se anota pero no se usa: es una
// emulacion para ver el dato, y la evidencia lo dice.
type DestinoPush struct {
	Modo      string
	Camino    string      // propio: "conector" (lo pide el consumidor en su peticion) o "tck" (lo fuerza el TCK)
	URL       string      // propio
	Metodo    string      // propio: POST (defecto) o PUT
	Cabeceras http.Header // propio
}

// MuestraSumidero es lo que el sumidero del TCK conserva del principio del dato.
const MuestraSumidero = 2048

type negociacion struct {
	ppid, cpid, consumidor, callback, acuerdo, estado string
}

type transferencia struct {
	ppid, cpid, consumidor, callback, acuerdo, formato, token, estado string
	servidos                                                          int64
	completo                                                          bool

	// Solo PUSH: a donde y con que autenticacion, y como fue el envio.
	destino   string
	declarado string // el que publico el consumidor, se use o no
	modo      string
	metodo    string
	sumidero  *sumidero.Sumidero // modo tck
	respuesta int                // HTTP del destino
	auth      http.Header
	da        map[string]any // la dataAddress tal cual llego, para EcoDestino
	enviado   bool           // el intento de envio termino, bien o mal
	envio     string         // lo que paso, para la evidencia
	corta     func()         // detiene el envio en curso
}

type Proveedor struct {
	P        *identidad.Participante
	Ex       identidad.Exigencias
	Formatos []string
	Bytes    int64
	Busqueda string

	// PermiteDestino decide si el TCK empuja un PUSH a ese host. El destino
	// lo elige el consumidor en un mensaje DSP, no esta en el plan: sin esta
	// guarda, el TCK serviria para mandar hasta 1 GiB a cualquiera. nil = libre.
	PermiteDestino func(host string) bool

	// EcoDestino: en PUSH, devolver en el TransferStartMessage la dataAddress
	// del consumidor, como hace EDC. DSP dice que el start solo la lleva en
	// PULL, asi que por defecto no va; esto existe para poder probar el resto
	// de un consumidor que depende de ese eco.
	EcoDestino bool
	// GraciaPush: lo que se espera tras el TransferStartMessage antes de empujar.
	// El consumidor lo procesa en diferido y DSP no da forma de preguntarle: si
	// su plano de datos lo rechaza, solo se sabe porque llega su termination. En
	// EDC tarda menos de un segundo.
	GraciaPush time.Duration

	// Push: a donde va el dato de un PUSH. Por defecto, al destino que publique
	// el consumidor, que es lo que dice DSP.
	Push DestinoPush

	oferta    string
	mu        sync.Mutex
	cambio    *sync.Cond
	negs      map[string]*negociacion
	tps       map[string]*transferencia
	sumideros map[string]*sumidero.Sumidero
	evs       []Evento
}

func Nuevo(p *identidad.Participante, ex identidad.Exigencias, formatos []string, bytes int64, busqueda string) *Proveedor {
	b := base64.RawStdEncoding.EncodeToString
	pv := &Proveedor{P: p, Ex: ex, Formatos: formatos, Bytes: bytes, Busqueda: busqueda, GraciaPush: 2 * time.Second,
		// Con la forma de los ids de oferta de EDC (def:asset:uuid en base64).
		oferta: b([]byte("tck-def")) + ":" + b([]byte(Dataset)) + ":" + b([]byte(identidad.Aleatorio(9))),
		negs:   map[string]*negociacion{}, tps: map[string]*transferencia{}, sumideros: map[string]*sumidero.Sumidero{}}
	pv.cambio = sync.NewCond(&pv.mu)
	p.Proveedor = pv
	return pv
}

// DSP es la URL DSP del TCK proveedor.
func (pv *Proveedor) DSP() string { return pv.P.Base + "/dsp" }

// ----------------------------------------------------------------- eventos

func (pv *Proveedor) anota(e Evento) {
	pv.mu.Lock()
	pv.evs = append(pv.evs, e)
	pv.cambio.Broadcast()
	pv.mu.Unlock()
}

// Eventos devuelve y vacia los eventos (evidencia).
func (pv *Proveedor) Eventos() []Evento {
	pv.mu.Lock()
	defer pv.mu.Unlock()
	e := pv.evs
	pv.evs = nil
	return e
}

// Espera hasta que cond sea cierta (con el mutex tomado) o venza el plazo.
func (pv *Proveedor) Espera(ctx context.Context, max time.Duration, cond func() bool) bool {
	fin := time.Now().Add(max)
	t := time.AfterFunc(max, func() { pv.mu.Lock(); pv.cambio.Broadcast(); pv.mu.Unlock() })
	defer t.Stop()
	pv.mu.Lock()
	defer pv.mu.Unlock()
	for !cond() {
		if time.Now().After(fin) || ctx.Err() != nil {
			return false
		}
		pv.cambio.Wait()
	}
	return true
}

// TokenDe devuelve el token de acceso de una transferencia (para que el TCK
// compruebe la revocacion con el token de verdad).
func (pv *Proveedor) TokenDe(ppid string) string {
	pv.mu.Lock()
	defer pv.mu.Unlock()
	if t := pv.tps[ppid]; t != nil {
		return t.token
	}
	return ""
}

// Estado de lo que ha pasado con un consumidor, para los casos.
type Estado struct {
	Negociaciones  map[string]string // ppid -> estado
	Transferencias []EstadoTP
}

type EstadoTP struct {
	PPID, CPID, Estado, Formato string
	Servidos                    int64
	Completo                    bool
	Semilla                     string
	Destino                     string // PUSH: a donde envio el TCK
	Declarado                   string // PUSH: el que publico el consumidor
	Modo, Metodo                string // PUSH
	Respuesta                   int    // PUSH: HTTP del destino
	Enviado                     bool   // PUSH: el envio termino
	Envio                       string // PUSH: como fue
	Auth                        []string
	Sumidero                    *sumidero.Sumidero // PUSH en modo tck
}

// Mira devuelve el estado para un consumidor; llamar con el mutex tomado (dentro de Espera) o fuera.
func (pv *Proveedor) mira(did string) Estado {
	e := Estado{Negociaciones: map[string]string{}}
	for k, n := range pv.negs {
		if n.consumidor == did {
			e.Negociaciones[k] = n.estado
		}
	}
	for _, t := range pv.tps {
		if t.consumidor == did {
			var auth []string
			for k := range t.auth {
				auth = append(auth, k)
			}
			e.Transferencias = append(e.Transferencias, EstadoTP{PPID: t.ppid, CPID: t.cpid, Estado: t.estado, Formato: t.formato,
				Servidos: t.servidos, Completo: t.completo, Semilla: t.ppid, Destino: t.destino, Declarado: t.declarado,
				Modo: t.modo, Metodo: t.metodo, Respuesta: t.respuesta, Enviado: t.enviado, Envio: t.envio, Auth: auth, Sumidero: t.sumidero})
		}
	}
	return e
}

// EsperaEstado espera a que el estado de `did` cumpla cond.
func (pv *Proveedor) EsperaEstado(ctx context.Context, did string, max time.Duration, cond func(Estado) bool) (Estado, bool) {
	var e Estado
	ok := pv.Espera(ctx, max, func() bool { e = pv.mira(did); return cond(e) })
	return e, ok
}

// ------------------------------------------------------------------- HTTP

// ServeHTTP atiende /dsp/... (lado proveedor) y /datos/<ppid>.
func (pv *Proveedor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ruta := strings.Trim(r.URL.Path, "/")
	if id, ok := strings.CutPrefix(ruta, "sink/"); ok {
		pv.mu.Lock()
		s := pv.sumideros[id]
		pv.mu.Unlock()
		if s == nil {
			http.NotFound(w, r)
			return
		}
		s.ServeHTTP(w, r)
		return
	}
	if strings.HasPrefix(ruta, "data/") {
		pv.datos(w, r, strings.TrimPrefix(ruta, "data/"))
		return
	}
	ruta = strings.TrimPrefix(ruta, "dsp/")
	if r.Method == http.MethodGet && ruta == ".well-known/dspace-version" {
		jsonA(w, 200, map[string]any{"protocolVersions": []map[string]string{{"version": "2025-1", "path": "/", "binding": "HTTPS"}}})
		return
	}
	// Todo lo demas exige identidad: la verificacion DCP completa, como haria
	// cualquier proveedor del dataspace.
	v, err := pv.P.VerificaPeticion(red.ConBusqueda(r.Context(), pv.Busqueda), r.Header.Get("Authorization"), pv.Ex, red.Cliente())
	if err != nil {
		pv.anota(Evento{Tipo: "Rejected", DID: v.DID, Detalle: r.Method + " " + ruta, Pasos: v.Pasos, Error: err.Error()})
		errorDSP(w, 401, "Unauthorized: "+err.Error())
		return
	}
	var cuerpo map[string]any
	if r.Method == http.MethodPost {
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&cuerpo); err != nil {
			errorDSP(w, 400, "JSON ilegible")
			return
		}
	}
	partes := strings.Split(ruta, "/")
	switch {
	case ruta == "catalog/request":
		pv.anota(Evento{Tipo: "CatalogRequest", DID: v.DID, Pasos: v.Pasos})
		jsonA(w, 200, pv.catalogo())
	case ruta == "negotiations/request":
		pv.pideNegociacion(w, v, cuerpo)
	case len(partes) == 4 && partes[0] == "negotiations" && partes[2] == "agreement" && partes[3] == "verification":
		pv.verificacion(w, v, partes[1])
	case len(partes) == 3 && partes[0] == "negotiations" && partes[2] == "termination":
		pv.terminaNegociacion(w, v, partes[1])
	case len(partes) == 2 && partes[0] == "negotiations" && r.Method == http.MethodGet:
		pv.estadoNegociacion(w, v, partes[1])
	case ruta == "transfers/request":
		pv.pideTransferencia(w, v, cuerpo)
	case len(partes) == 3 && partes[0] == "transfers":
		pv.cambiaTransferencia(w, v, partes[1], partes[2])
	case len(partes) == 2 && partes[0] == "transfers" && r.Method == http.MethodGet:
		pv.estadoTransferencia(w, v, partes[1])
	default:
		errorDSP(w, 404, "unknown DSP path: "+ruta)
	}
}

func (pv *Proveedor) politica() map[string]any {
	return map[string]any{"@id": pv.oferta, "@type": "Offer", "assigner": pv.P.DID,
		"permission": []map[string]any{{"action": "use"}}}
}

func (pv *Proveedor) catalogo() map[string]any {
	srv := map[string]any{"@id": "tck-dsp", "@type": "DataService", "endpointURL": pv.DSP()}
	var dist []map[string]any
	for _, f := range pv.Formatos {
		dist = append(dist, map[string]any{"@type": "Distribution", "format": f, "accessService": srv})
	}
	return map[string]any{
		"@context": []string{ContextoDSP}, "@id": "urn:uuid:tck-catalog", "@type": "Catalog",
		"participantId": pv.P.DID, "service": []any{srv},
		"dataset": []map[string]any{{"@id": Dataset, "@type": "Dataset", "hasPolicy": []any{pv.politica()}, "distribution": dist}},
	}
}

func (pv *Proveedor) pideNegociacion(w http.ResponseWriter, v *identidad.Verificacion, m map[string]any) {
	cpid, _ := m["consumerPid"].(string)
	cb, _ := m["callbackAddress"].(string)
	oferta, _ := m["offer"].(map[string]any)
	id, _ := oferta["@id"].(string)
	ev := Evento{Tipo: "ContractRequest", DID: v.DID, Pasos: v.Pasos}
	switch {
	case cpid == "" || cb == "":
		ev.Error = "ContractRequestMessage without consumerPid or callbackAddress"
	case id != pv.oferta:
		ev.Error = fmt.Sprintf("offer %q is not the catalog's (%s)", id, pv.oferta)
	}
	if ev.Error != "" {
		pv.anota(ev)
		errorDSP(w, 400, ev.Error)
		return
	}
	n := &negociacion{ppid: PrefijoPid + identidad.Aleatorio(12), cpid: cpid, consumidor: v.DID, callback: strings.TrimRight(cb, "/"), estado: "REQUESTED"}
	pv.mu.Lock()
	pv.negs[n.ppid] = n
	pv.mu.Unlock()
	ev.Detalle = "negotiation " + n.ppid
	pv.anota(ev)
	jsonA(w, 201, map[string]any{"@context": []string{ContextoDSP}, "@type": "ContractNegotiation",
		"providerPid": n.ppid, "consumerPid": cpid, "state": "REQUESTED"})
	go pv.acuerda(n)
}

func (pv *Proveedor) acuerda(n *negociacion) {
	time.Sleep(200 * time.Millisecond) // que el consumidor haya guardado su lado
	ag := "urn:uuid:tck-agreement-" + identidad.Aleatorio(9)
	pol := pv.politica()
	delete(pol, "@id")
	pol["@id"], pol["@type"], pol["target"], pol["assignee"] = ag, "Agreement", Dataset, n.consumidor
	pol["timestamp"] = time.Now().UTC().Format(time.RFC3339)
	pv.mu.Lock()
	n.acuerdo, n.estado = ag, "AGREED"
	pv.mu.Unlock()
	pv.envia(n.consumidor, n.callback+"/negotiations/"+n.cpid+"/agreement", "ContractAgreementMessage", map[string]any{
		"@context": []string{ContextoDSP}, "@type": "ContractAgreementMessage",
		"providerPid": n.ppid, "consumerPid": n.cpid, "agreement": pol, "callbackAddress": pv.DSP(),
	})
}

func (pv *Proveedor) negociacion(v *identidad.Verificacion, ppid string) *negociacion {
	pv.mu.Lock()
	defer pv.mu.Unlock()
	n := pv.negs[ppid]
	if n == nil || n.consumidor != v.DID {
		return nil // de otro participante: como si no existiera
	}
	return n
}

func (pv *Proveedor) verificacion(w http.ResponseWriter, v *identidad.Verificacion, ppid string) {
	n := pv.negociacion(v, ppid)
	if n == nil {
		errorDSP(w, 404, "unknown negotiation")
		return
	}
	pv.mu.Lock()
	n.estado = "VERIFIED"
	pv.mu.Unlock()
	pv.anota(Evento{Tipo: "ContractAgreementVerification", DID: v.DID, Detalle: ppid})
	w.WriteHeader(200)
	go func() {
		time.Sleep(200 * time.Millisecond)
		pv.envia(n.consumidor, n.callback+"/negotiations/"+n.cpid+"/events", "ContractNegotiationEventMessage(FINALIZED)", map[string]any{
			"@context": []string{ContextoDSP}, "@type": "ContractNegotiationEventMessage",
			"providerPid": n.ppid, "consumerPid": n.cpid, "eventType": "FINALIZED",
		})
		pv.mu.Lock()
		n.estado = "FINALIZED"
		pv.cambio.Broadcast()
		pv.mu.Unlock()
	}()
}

func (pv *Proveedor) terminaNegociacion(w http.ResponseWriter, v *identidad.Verificacion, ppid string) {
	if n := pv.negociacion(v, ppid); n != nil {
		pv.mu.Lock()
		n.estado = "TERMINATED"
		pv.mu.Unlock()
	}
	pv.anota(Evento{Tipo: "ContractNegotiationTermination", DID: v.DID, Detalle: ppid})
	w.WriteHeader(200)
}

func (pv *Proveedor) estadoNegociacion(w http.ResponseWriter, v *identidad.Verificacion, ppid string) {
	n := pv.negociacion(v, ppid)
	if n == nil {
		errorDSP(w, 404, "unknown negotiation")
		return
	}
	pv.mu.Lock()
	defer pv.mu.Unlock()
	jsonA(w, 200, map[string]any{"@context": []string{ContextoDSP}, "@type": "ContractNegotiation",
		"providerPid": n.ppid, "consumerPid": n.cpid, "state": n.estado})
}

func (pv *Proveedor) pideTransferencia(w http.ResponseWriter, v *identidad.Verificacion, m map[string]any) {
	cpid, _ := m["consumerPid"].(string)
	cb, _ := m["callbackAddress"].(string)
	ag, _ := m["agreementId"].(string)
	f, _ := m["format"].(string)
	ev := Evento{Tipo: "TransferRequest", DID: v.DID}
	var declarado, origen, motivo string
	var auth http.Header
	pv.mu.Lock()
	var acordado bool
	for _, n := range pv.negs {
		acordado = acordado || (n.acuerdo == ag && n.consumidor == v.DID && n.estado == "FINALIZED")
	}
	pv.mu.Unlock()
	switch {
	case cpid == "" || cb == "":
		ev.Error = "TransferRequestMessage without consumerPid or callbackAddress"
	case !acordado:
		ev.Error = fmt.Sprintf("agreement %q does not exist, is not finalized or belongs to another participant", ag)
	case !contiene(pv.Formatos, f):
		ev.Error = fmt.Sprintf("format %q not offered (%v)", f, pv.Formatos)
	case EsPush(f):
		conector := pv.Push.Modo == "" || pv.Push.Modo == PushConector || pv.PideElConector()
		declarado, origen, auth, motivo = pv.destinoDe(m["dataAddress"], conector)
		if conector {
			ev.Error = motivo
		}
	}
	if ev.Error != "" {
		pv.anota(ev)
		errorDSP(w, 400, ev.Error)
		return
	}
	t := &transferencia{ppid: PrefijoPid + identidad.Aleatorio(12), cpid: cpid, consumidor: v.DID,
		callback: strings.TrimRight(cb, "/"), acuerdo: ag, formato: f, token: identidad.Aleatorio(24), estado: "REQUESTED"}
	ev.Detalle = "transfer " + t.ppid + " (" + f + ")"
	if EsPush(f) {
		t.da, _ = m["dataAddress"].(map[string]any)
		t.declarado = declarado
		if declarado != "" {
			ev.Detalle += "; your connector published the destination " + SinQuery(declarado) + " (" + origen + ")"
		} else {
			ev.Detalle += "; your connector published no destination: " + motivo
		}
		pv.eligeDestino(t, auth)
		switch {
		case pv.PideElConector() && declarado != pv.Push.URL:
			ev.Detalle += "; it was asked for " + SinQuery(pv.Push.URL) + " and published another one: the TCK sends to the published one, as DSP says"
		case pv.PideElConector():
			ev.Detalle += "; it is the destination it was asked for (dataplaneMetadata.destino)"
		case t.modo != PushConector:
			ev.Detalle += "; by the tester's choice, the TCK sends to " + SinQuery(t.destino) + " (" + t.modo + ")"
		}
		if len(t.auth) > 0 {
			for k := range t.auth {
				ev.Detalle += ", with header " + k
			}
		} else {
			ev.Detalle += ", without authentication"
		}
	}
	pv.mu.Lock()
	pv.tps[t.ppid] = t
	pv.mu.Unlock()
	pv.anota(ev)
	jsonA(w, 201, map[string]any{"@context": []string{ContextoDSP}, "@type": "TransferProcess",
		"providerPid": t.ppid, "consumerPid": cpid, "state": "REQUESTED"})
	if t.destino != "" {
		go pv.arrancaPush(t)
		return
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		end := pv.P.Base + "/data/" + t.ppid
		pv.mu.Lock()
		t.estado = "STARTED"
		pv.cambio.Broadcast()
		pv.mu.Unlock()
		// La forma de EDR que leen los planos de datos de EDC y sus adaptadores:
		// endpoint + access_token. authorization y authType son los nombres de
		// DSP 2025-1 y Data Plane Signaling: un plano de datos que solo lea esos
		// llamaria sin token (401).
		pv.envia(t.consumidor, t.callback+"/transfers/"+t.cpid+"/start", "TransferStartMessage", map[string]any{
			"@context": []string{ContextoDSP}, "@type": "TransferStartMessage", "providerPid": t.ppid, "consumerPid": t.cpid,
			"dataAddress": map[string]any{"@type": "DataAddress", "endpointType": "http", "endpoint": end,
				"endpointProperties": []map[string]string{
					{"@type": "EndpointProperty", "name": "access_token", "value": t.token},
					{"@type": "EndpointProperty", "name": "authorization", "value": t.token},
					{"@type": "EndpointProperty", "name": "authType", "value": "bearer"},
					{"@type": "EndpointProperty", "name": "https://w3id.org/edc/v0.0.1/ns/type", "value": "http"},
					{"@type": "EndpointProperty", "name": "https://w3id.org/edc/v0.0.1/ns/endpoint", "value": end},
				}},
		})
	}()
}

// EsPush dice si un formato DSP es de empuje (`HttpData-PUSH`, `HttpDataBento-PUSH`…).
func EsPush(formato string) bool { return strings.HasSuffix(strings.ToUpper(formato), "-PUSH") }

// EDCEndpoint es la propiedad en la que EDC lee el destino de un PUSH.
const EDCEndpoint = "https://w3id.org/edc/v0.0.1/ns/endpoint"

// destinoDe saca de la dataAddress del TransferRequestMessage a donde empujar
// y con que cabecera. DSP pone la direccion en `endpoint`; EDC, ademas, en la
// propiedad EDCEndpoint. Se aceptan las dos y se anota de cual salio, porque
// un consumidor que solo use la de EDC no habla DSP.
func (pv *Proveedor) destinoDe(x any, exigePermiso bool) (destino, origen string, auth http.Header, motivo string) {
	da, _ := x.(map[string]any)
	if da == nil {
		return "", "", nil, "PUSH TransferRequestMessage without dataAddress: the consumer has to say where to send the data"
	}
	props := map[string]string{}
	ps, _ := da["endpointProperties"].([]any)
	for _, p := range ps {
		m, _ := p.(map[string]any)
		n, _ := m["name"].(string)
		v, _ := m["value"].(string)
		if n != "" {
			props[n] = v
		}
	}
	destino, _ = da["endpoint"].(string)
	origen = "DSP `endpoint`"
	if destino == "" {
		destino, origen = props[EDCEndpoint], "only in the EDC property "+EDCEndpoint+", not in the DSP `endpoint`"
	}
	destino = strings.TrimSpace(destino)
	u, err := url.Parse(destino)
	switch {
	case destino == "":
		return "", "", nil, "the PUSH TransferRequestMessage dataAddress has no `endpoint`: the TCK does not know where to send the data"
	case err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https"):
		return "", "", nil, fmt.Sprintf("PUSH destination %q is not an http(s) URL", destino)
	// El que se le pidio al conector ya paso la guarda del plan (puede ser una
	// URL prefirmada, que no es de ningun DID).
	case exigePermiso && pv.PermiteDestino != nil && destino != pv.Push.URL && !pv.PermiteDestino(u.Hostname()):
		return "", "", nil, fmt.Sprintf("PUSH destination %s is not on any host of the DID with proof of control; the TCK only sends to those", u.Hostname())
	}
	auth = http.Header{}
	switch {
	case props["access_token"] != "":
		auth.Set("Authorization", "Bearer "+props["access_token"])
	case props["authorization"] != "":
		// En Data Plane Signaling el esquema va aparte, en authType.
		valor := props["authorization"]
		if strings.EqualFold(props["authType"], "bearer") && !strings.HasPrefix(strings.ToLower(valor), "bearer ") {
			valor = "Bearer " + valor
		}
		auth.Set("Authorization", valor)
	case props["authKey"] != "" && props["authCode"] != "":
		auth.Set(props["authKey"], props["authCode"])
	}
	return destino, origen, auth, ""
}

// eligeDestino fija a donde va el dato segun DestinoPush.
func (pv *Proveedor) eligeDestino(t *transferencia, auth http.Header) {
	t.modo, t.metodo = pv.Push.Modo, http.MethodPost
	switch pv.Push.Modo {
	case PushTCK:
		tok := identidad.Aleatorio(24)
		t.sumidero = sumidero.Nuevo(identidad.Aleatorio(12), tok, "").ConMuestra(MuestraSumidero)
		pv.mu.Lock()
		pv.sumideros[t.sumidero.ID] = t.sumidero
		pv.mu.Unlock()
		t.destino = pv.P.Base + "/sink/" + t.sumidero.ID
		t.auth = http.Header{"Authorization": {"Bearer " + tok}}
	case PushPropio:
		t.destino, t.auth = pv.Push.URL, pv.Push.Cabeceras.Clone()
		if pv.PideElConector() {
			// El destino es el que publique el consumidor. Si es el pedido,
			// con el metodo y la cabecera que dio quien prueba (una URL
			// prefirmada pide PUT); si no, a pelo, como cualquier proveedor.
			t.destino = t.declarado
			if t.declarado != pv.Push.URL {
				t.auth = auth
				break
			}
		}
		if pv.Push.Metodo != "" {
			t.metodo = strings.ToUpper(pv.Push.Metodo)
		}
	default:
		t.modo, t.destino, t.auth = PushConector, t.declarado, auth
	}
}

// PideElConector: el destino propio se lo pide el consumidor a su plano de
// datos, y llega al TCK por DSP como cualquier otro.
func (pv *Proveedor) PideElConector() bool {
	return pv.Push.Modo == PushPropio && pv.Push.Camino != "tck"
}

// SinQuery quita la query de una URL para enseñarla: en una URL prefirmada
// (S3, SAS de Azure) es la credencial.
func SinQuery(u string) string {
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		return u[:i] + "?…"
	}
	return u
}

// arrancaPush: TransferStartMessage sin dataAddress (en PUSH el destino ya lo
// dio el consumidor), el envio del dato, y el cierre por DSP: completion si
// el consumidor lo acepto entero, termination si no.
func (pv *Proveedor) arrancaPush(t *transferencia) {
	time.Sleep(200 * time.Millisecond)
	pv.mu.Lock()
	t.estado = "STARTED"
	pv.cambio.Broadcast()
	pv.mu.Unlock()
	start := map[string]any{"@context": []string{ContextoDSP}, "@type": "TransferStartMessage", "providerPid": t.ppid, "consumerPid": t.cpid}
	tipo := "TransferStartMessage (without dataAddress, as DSP requires for PUSH)"
	if pv.EcoDestino && t.da != nil {
		start["dataAddress"] = t.da
		tipo = "TransferStartMessage (echoing the consumer's dataAddress, EDC compatibility)"
	}
	if err := pv.envia(t.consumidor, t.callback+"/transfers/"+t.cpid+"/start", tipo, start); err != nil {
		pv.cierraPush(t, 0, "data not sent: the consumer did not accept the TransferStartMessage", false)
		return
	}
	terminada := func() bool { return t.estado == "TERMINATED" }
	if pv.Espera(context.Background(), pv.GraciaPush, terminada) {
		pv.sinEnvio(t, 0, "data not sent: the consumer terminated the transfer after the TransferStartMessage")
		return
	}
	n, estado, err := pv.empuja(t)
	pv.mu.Lock()
	cortado := terminada()
	pv.mu.Unlock()
	if cortado && err != nil {
		pv.sinEnvio(t, n, fmt.Sprintf("send cut short: the consumer terminated the transfer with %d of %d bytes sent", n, pv.Bytes))
		return
	}
	ok := err == nil && estado/100 == 2 && n == pv.Bytes
	var que string
	switch {
	case t.destino == "":
		que = "no destination: your connector published none"
	case err != nil:
		que = fmt.Sprintf("%s to %s: %d of %d bytes sent, then failed: %v", t.metodo, SinQuery(t.destino), n, pv.Bytes, err)
	default:
		que = fmt.Sprintf("%s to %s: %d of %d bytes, the destination answered %d", t.metodo, SinQuery(t.destino), n, pv.Bytes, estado)
	}
	pv.mu.Lock()
	t.respuesta = estado
	pv.mu.Unlock()
	pv.cierraPush(t, n, que, ok)
}

// sinEnvio anota un envio que no se hizo o no acabo porque el consumidor cerro
// por su lado. No se le contesta con otro cierre: la transferencia ya termino.
func (pv *Proveedor) sinEnvio(t *transferencia, n int64, que string) {
	pv.mu.Lock()
	t.servidos, t.completo, t.enviado, t.envio = n, false, true, que
	pv.cambio.Broadcast()
	pv.mu.Unlock()
	pv.anota(Evento{Tipo: "SendData", DID: t.consumidor, Detalle: t.ppid + ": " + que, Error: "the data did not arrive complete"})
}

func (pv *Proveedor) cierraPush(t *transferencia, n int64, que string, ok bool) {
	pv.mu.Lock()
	t.servidos, t.completo, t.enviado, t.envio = n, ok, true, que
	pv.cambio.Broadcast()
	pv.mu.Unlock()
	ev := Evento{Tipo: "SendData", DID: t.consumidor, Detalle: t.ppid + ": " + que}
	if !ok {
		ev.Error = "the data did not arrive complete"
	}
	pv.anota(ev)
	base := map[string]any{"@context": []string{ContextoDSP}, "providerPid": t.ppid, "consumerPid": t.cpid}
	if ok {
		base["@type"] = "TransferCompletionMessage"
		// El consumidor puede no haber llegado aun a STARTED (EDC lo hace en
		// diferido, tras avisar a su plano de datos) y rechaza un completion
		// prematuro (ver `prematuro`). Se reintenta un rato antes de darlo por malo.
		var err error
		for i := 0; i < 15; i++ {
			time.Sleep(time.Second)
			pv.mu.Lock()
			terminada := t.estado == "TERMINATED" // el consumidor la cerro por su lado
			pv.mu.Unlock()
			if terminada {
				return
			}
			err = pv.envia(t.consumidor, t.callback+"/transfers/"+t.cpid+"/completion", "TransferCompletionMessage", base)
			if !prematuro(err) {
				break
			}
		}
		if err == nil {
			pv.mu.Lock()
			t.estado = "COMPLETED"
			pv.cambio.Broadcast()
			pv.mu.Unlock()
		}
		return
	}
	base["@type"], base["code"], base["reason"] = "TransferTerminationMessage", "500", []string{que}
	pv.envia(t.consumidor, t.callback+"/transfers/"+t.cpid+"/termination", "TransferTerminationMessage", base)
	pv.mu.Lock()
	t.estado = "TERMINATED"
	pv.cambio.Broadcast()
	pv.mu.Unlock()
}

// empuja el flujo sintetico al destino y cuenta lo que sale.
func (pv *Proveedor) empuja(t *transferencia) (int64, int, error) {
	if t.destino == "" {
		return 0, 0, fmt.Errorf("no destination")
	}
	src, err := datos.NuevoSintetico(t.ppid, pv.Bytes)
	if err != nil {
		return 0, 0, err
	}
	c := &contador{r: src}
	ctx, fin := context.WithTimeout(red.ConBusqueda(context.Background(), pv.Busqueda), 10*time.Minute)
	defer fin()
	pv.mu.Lock()
	t.corta = fin
	yaTerminada := t.estado == "TERMINATED"
	pv.mu.Unlock()
	if yaTerminada {
		fin()
	}
	req, err := http.NewRequestWithContext(ctx, t.metodo, t.destino, c)
	if err != nil {
		return 0, 0, err
	}
	req.ContentLength = pv.Bytes
	req.Header.Set("Content-Type", datos.TipoSintetico) // salvo que las cabeceras de quien prueba digan otro
	for k, v := range t.auth {
		req.Header[k] = v
	}
	cl := red.Cliente()
	cl.Timeout = 10 * time.Minute // hasta 1 GiB: el minuto general no basta
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := cl.Do(req)
	if err != nil {
		return c.n, 0, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	res.Body.Close()
	return c.n, res.StatusCode, nil
}

type contador struct {
	r io.Reader
	n int64
}

func (c *contador) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (pv *Proveedor) transferencia(v *identidad.Verificacion, ppid string) *transferencia {
	pv.mu.Lock()
	defer pv.mu.Unlock()
	t := pv.tps[ppid]
	if t == nil || t.consumidor != v.DID {
		return nil
	}
	return t
}

func (pv *Proveedor) cambiaTransferencia(w http.ResponseWriter, v *identidad.Verificacion, ppid, que string) {
	t := pv.transferencia(v, ppid)
	if t == nil {
		errorDSP(w, 404, "unknown transfer")
		return
	}
	estados := map[string]string{"termination": "TERMINATED", "completion": "COMPLETED", "suspension": "SUSPENDED"}
	e, ok := estados[que]
	if !ok {
		errorDSP(w, 404, "unknown action: "+que)
		return
	}
	pv.mu.Lock()
	t.estado = e
	if e == "TERMINATED" && t.corta != nil {
		t.corta()
	}
	pv.cambio.Broadcast()
	pv.mu.Unlock()
	pv.anota(Evento{Tipo: "Transfer" + strings.ToUpper(que[:1]) + que[1:], DID: v.DID, Detalle: ppid})
	w.WriteHeader(200)
}

func (pv *Proveedor) estadoTransferencia(w http.ResponseWriter, v *identidad.Verificacion, ppid string) {
	t := pv.transferencia(v, ppid)
	if t == nil {
		errorDSP(w, 404, "unknown transfer")
		return
	}
	pv.mu.Lock()
	defer pv.mu.Unlock()
	jsonA(w, 200, map[string]any{"@context": []string{ContextoDSP}, "@type": "TransferProcess",
		"providerPid": t.ppid, "consumerPid": t.cpid, "state": t.estado})
}

// datos sirve el flujo sintetico de una transferencia: solo con su token y
// mientras este STARTED. La semilla es el ppid: el TCK conoce la huella.
func (pv *Proveedor) datos(w http.ResponseWriter, r *http.Request, ppid string) {
	pv.mu.Lock()
	t := pv.tps[ppid]
	pv.mu.Unlock()
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	switch {
	case t == nil:
		http.NotFound(w, r)
		return
	case tok == "" || tok != t.token:
		pv.anota(Evento{Tipo: "DownloadRejected", Detalle: ppid + ": no token or someone else's token"})
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	case t.estado != "STARTED":
		pv.anota(Evento{Tipo: "DownloadRejected", Detalle: ppid + ": transfer " + t.estado})
		http.Error(w, "transfer "+t.estado, http.StatusForbidden)
		return
	}
	src, _ := datos.NuevoSintetico(t.ppid, pv.Bytes)
	w.Header().Set("Content-Type", datos.TipoSintetico)
	w.Header().Set("Content-Length", strconv.FormatInt(pv.Bytes, 10))
	if r.Method == http.MethodHead {
		return
	}
	n, _ := io.Copy(w, src)
	pv.mu.Lock()
	t.servidos += n
	if n == pv.Bytes {
		t.completo = true
	}
	pv.cambio.Broadcast()
	pv.mu.Unlock()
	pv.anota(Evento{Tipo: "Download", Detalle: fmt.Sprintf("%s: %d of %d bytes", ppid, n, pv.Bytes)})
}

// Reintentos de un mensaje que el consumidor contesta con 503. EDC 1.0.0 lo
// usa para «todavia no»: el mensaje llego antes que el acuse del anterior
// (#6248), la entidad esta en lease (#6217) o la verificacion del token no se
// pudo completar (#6226). Es la señal de que reintente, no un rechazo.
var (
	reintentos503 = 10
	espera503     = 500 * time.Millisecond
)

// envia un mensaje al callback del consumidor, con el token del TCK. Cada
// intento lleva un token nuevo: EDC registra el jti y rechazaria el repetido.
func (pv *Proveedor) envia(aud, url, tipo string, cuerpo any) error {
	ev := Evento{Tipo: "Send " + tipo, DID: aud, Detalle: url}
	b, _ := json.Marshal(cuerpo)
	var err error
	for intento := 0; ; intento++ {
		var estado int
		estado, err = pv.enviaUna(aud, url, b, &ev)
		if estado != http.StatusServiceUnavailable || intento >= reintentos503 {
			break
		}
		time.Sleep(espera503)
	}
	if err != nil {
		ev.Error = err.Error()
	}
	pv.anota(ev)
	return err
}

func (pv *Proveedor) enviaUna(aud, url string, b []byte, ev *Evento) (int, error) {
	tok, err := pv.P.TokenAutoemitido(aud)
	if err != nil {
		return 0, err
	}
	ctx, fin := context.WithTimeout(red.ConBusqueda(context.Background(), pv.Busqueda), 30*time.Second)
	defer fin()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := red.Cliente().Do(req)
	if err != nil {
		return 0, err
	}
	rb, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	res.Body.Close()
	ev.Detalle += fmt.Sprintf(" -> %d", res.StatusCode)
	if res.StatusCode/100 != 2 {
		return res.StatusCode, fmt.Errorf("the consumer answered %d: %.300s", res.StatusCode, rb)
	}
	return res.StatusCode, nil
}

// prematuro: lo que un consumidor EDC contesta a un TransferCompletionMessage
// que llega antes de que el haya pasado a STARTED. Hasta 1.0.0-RC9 era 409;
// en 1.0.0 es 400 (#6222, codigos alineados con el binding DSP) o 503 (#6272).
func prematuro(err error) bool {
	if err == nil {
		return false
	}
	for _, c := range []string{"answered 409", "answered 400", "answered 503"} {
		if strings.Contains(err.Error(), c) {
			return true
		}
	}
	return false
}

func errorDSP(w http.ResponseWriter, estado int, motivo string) {
	jsonA(w, estado, map[string]any{"@context": []string{ContextoDSP}, "@type": "Error",
		"code": strconv.Itoa(estado), "reason": []string{motivo}})
}

func jsonA(w http.ResponseWriter, estado int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(estado)
	_ = json.NewEncoder(w).Encode(v)
}

func contiene(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
