// SPDX-License-Identifier: Apache-2.0

package interop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/conductor"
	"github.com/teo-devops/dataspace-tck/internal/control"
	"github.com/teo-devops/dataspace-tck/internal/datos"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/proveedor"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

// Casos PRV: el TCK es el PROVEEDOR y el conector bajo prueba el consumidor.
// El TCK le da las ordenes por su API de gestion (el conductor): pedir el
// catalogo, negociar, transferir y terminar.
func init() {
	caso.Registra(
		caso.Caso{
			ID: "PRV:01-01", Nivel: caso.Proveedor, Obligatorio: true,
			Titulo:     "The consumer identifies itself to the TCK with DCP and gets its catalog",
			Referencia: "DSP 2025-1 §Catalog Protocol + DCP §Verifiable Presentation Protocol (holder)",
			Depende:    []string{"IDN:01-01"},
			Ejecutar:   prvCatalogo,
		},
		caso.Caso{
			ID: "PRV:02-01", Nivel: caso.Proveedor, Obligatorio: true,
			Titulo:     "The consumer negotiates with the TCK, verifies the agreement and reaches FINALIZED",
			Referencia: "DSP 2025-1 §Contract Negotiation Protocol (consumer)",
			Depende:    []string{"PRV:01-01", "IDN:03-01"},
			Ejecutar:   prvNegociacion,
		},
		caso.Caso{
			ID: "PRV:03-01", Nivel: caso.Proveedor, Obligatorio: true,
			Titulo:     "The consumer requests the transfer and the TCK starts it (PULL: hands over its dataAddress; PUSH: accepts its destination)",
			Referencia: "DSP 2025-1 §Transfer Process Protocol (TransferRequestMessage, TransferStartMessage)",
			Depende:    []string{"PRV:02-01"},
			Ejecutar:   prvTransferencia,
		},
		caso.Caso{
			ID: "PRV:03-02", Nivel: caso.Proveedor, Obligatorio: true,
			Titulo:     "The TCK's synthetic data reaches the consumer complete",
			Referencia: "integrity: the TCK counts what it served and knows the hash without keeping the data",
			Depende:    []string{"PRV:03-01"},
			Ejecutar:   prvDato,
		},
		caso.Caso{
			ID: "PRV:03-03", Nivel: caso.Proveedor, Obligatorio: true,
			Titulo:     "The transfer is closed over DSP (PULL: the TCK revokes access; PUSH: the consumer accepts the end)",
			Referencia: "DSP 2025-1 §Transfer Process (TransferTerminationMessage, TransferCompletionMessage)",
			Depende:    []string{"PRV:03-02"},
			Ejecutar:   prvTermina,
		},
	)
}

func provTCK(cx *caso.Contexto) (*proveedor.Proveedor, error) {
	if pv, ok := cx.Objetos["tck.proveedor"].(*proveedor.Proveedor); ok {
		return pv, nil
	}
	p, _ := participante(cx)
	lista := func(clave, defecto string) []string {
		v := cx.Config[clave]
		if v == "" {
			v = defecto
		}
		var out []string
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
		return out
	}
	formatoDefecto := cx.Config["transfer.type"]
	if formatoDefecto == "" {
		formatoDefecto = "HttpData-PULL"
	}
	bytes, _ := strconv.ParseInt(cx.Config["tck_provider.bytes"], 10, 64)
	if bytes <= 0 {
		bytes = 1 << 20
	}
	if bytes > datos.Maximo {
		return nil, caso.Omitir{Motivo: "`tck_provider.bytes` supera 1 GiB"}
	}
	ex := identidad.Exigencias{
		Tipos:    lista("tck_provider.requires", "MembershipCredential"),
		Emisores: lista("tck_provider.issuers", cx.Config["issuer.did"]),
	}
	pv := proveedor.Nuevo(p, ex, lista("tck_provider.formats", formatoDefecto), bytes, cx.Config["network.search_domain"])
	pv.EcoDestino = cx.Config["tck_provider.edc_push_compat"] == "true"
	pd, err := destinoPush(cx)
	if err != nil {
		return nil, err
	}
	pv.Push = pd
	// Con prueba de control, el servicio deja aqui los hosts de los DID
	// probados: un PUSH solo sale hacia ellos. Sin la clave (CLI, despliegue
	// propio sin control) el destino es libre.
	if hs, ok := cx.Config[control.ClaveDestinos]; ok {
		permitidos := lista(control.ClaveDestinos, "")
		pv.PermiteDestino = func(h string) bool { return hs != "" && control.Permitido(h, permitidos) }
	}
	cx.Objetos["tck.proveedor"] = pv
	cx.Anota("provider", "TCK provider at %s; requires %v from %v; formats %v; %d bytes per transfer",
		pv.DSP(), ex.Tipos, ex.Emisores, pv.Formatos, bytes)
	return pv, nil
}

func provTCKSiHay(cx *caso.Contexto) *proveedor.Proveedor {
	pv, _ := provTCK(cx)
	return pv
}

// prvTerminaPush: en PUSH quien cierra es el proveedor, con
// TransferCompletionMessage. El consumidor tiene que aceptarlo y, si el TCK
// lo conduce, quedar en COMPLETED.
func prvTerminaPush(ctx context.Context, cx *caso.Contexto) error {
	pv, _ := provTCK(cx)
	did, ppid := cx.Config["consumer.id"], cx.Compartido["prv.ppid"]
	e, ok := pv.EsperaEstado(ctx, did, 30*time.Second, func(e proveedor.Estado) bool {
		for _, t := range e.Transferencias {
			if t.PPID == ppid && (t.Estado == "COMPLETED" || t.Estado == "TERMINATED") {
				return true
			}
		}
		return false
	})
	anotaProveedor(cx, pv)
	var estado string
	for _, t := range e.Transferencias {
		if t.PPID == ppid {
			estado = t.Estado
		}
	}
	if !ok || estado != "COMPLETED" {
		return fmt.Errorf("the consumer did not accept the TCK's TransferCompletionMessage (TCK state: %s)", estado)
	}
	c, err := conductorConsumidor(cx)
	if err != nil {
		return err
	}
	if cx.Compartido["prv.tp"] == "" {
		return fmt.Errorf("the consumer's transfer is not on record")
	}
	var est, det string
	err = espera(ctx, cx, func() (bool, error) {
		est, det, err = c.Transferencia(ctx, cx, cx.Compartido["prv.tp"])
		return err != nil || est == "COMPLETED" || est == "TERMINATED", err
	})
	if err != nil || est != "COMPLETED" {
		return fmt.Errorf("the TCK closed the transfer, but the consumer has it in %s %s", est, det)
	}
	cx.Anota("consumer", "transfer %s in COMPLETED", cx.Compartido["prv.tp"])
	return nil
}

// destinoPush lee `push.destination` (connector | tck | own) y, para own,
// `push.url`, `push.method` y `push.headers.*`.
func destinoPush(cx *caso.Contexto) (proveedor.DestinoPush, error) {
	d := proveedor.DestinoPush{Modo: cx.Config["push.destination"]}
	switch d.Modo {
	case "", proveedor.PushConector, proveedor.PushTCK:
	case proveedor.PushPropio:
		d.URL, d.Metodo = strings.TrimSpace(cx.Config["push.url"]), strings.ToUpper(cx.Config["push.method"])
		u, err := url.Parse(d.URL)
		if d.URL == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return d, caso.Omitir{Motivo: "`push.destination` = own needs `push.url` with an http(s) URL"}
		}
		if d.Metodo != "" && d.Metodo != http.MethodPost && d.Metodo != http.MethodPut {
			return d, caso.Omitir{Motivo: "`push.method` must be POST or PUT"}
		}
		d.Cabeceras = red.Cabeceras(cx.Config, "push")
		d.Camino = cx.Config["push.path"]
		if d.Camino != "" && d.Camino != proveedor.PushConector && d.Camino != proveedor.PushTCK {
			return d, caso.Omitir{Motivo: "`push.path` must be connector or tck"}
		}
	default:
		return d, caso.Omitir{Motivo: fmt.Sprintf("`push.destination` = %q; must be connector, tck or own", d.Modo)}
	}
	return d, nil
}

// conductorConsumidor: como el TCK le da ordenes al consumidor. Sin el no hay
// prueba, porque nadie le diria que pida nada. Con solo la URL de gestion se
// supone EDC (edc-mgmt-v4).
func conductorConsumidor(cx *caso.Contexto) (conductor.Conductor, error) {
	if cx.Config["consumer.driver"] == "" && cx.Config["consumer.management"] != "" {
		cx.Config["consumer.driver"] = "edc-mgmt-v4"
	}
	if cx.Config["consumer.driver"] == "" {
		return nil, caso.Omitir{Motivo: "testing a consumer needs its management API: `consumer.management` is missing"}
	}
	return conductor.Para(cx.Config, "consumer")
}

// esperaTCK: lo que el TCK espera a ver en su lado lo que el consumidor ya
// hizo por su API de gestion.
const esperaTCK = 2 * time.Minute

func anotaProveedor(cx *caso.Contexto, pv *proveedor.Proveedor) {
	for _, e := range pv.Eventos() {
		d := e.Tipo
		if e.DID != "" && strings.HasPrefix(e.Tipo, "Send") {
			d += " to " + e.DID
		} else if e.DID != "" {
			d += " from " + e.DID
		}
		if e.Detalle != "" {
			d += ": " + e.Detalle
		}
		if e.Error != "" {
			d += " — ERROR: " + e.Error
		}
		cx.Anota("TCK provider", "%s", d)
		for _, p := range e.Pasos {
			cx.Anota("DCP", "%s", p)
		}
	}
}

func prvCatalogo(ctx context.Context, cx *caso.Contexto) error {
	if err := requiere(cx, "consumer.id"); err != nil {
		return err
	}
	pv, err := provTCK(cx)
	if err != nil {
		return err
	}
	p, _ := participante(cx)
	did := cx.Config["consumer.id"]
	c, err := conductorConsumidor(cx)
	if err != nil {
		return err
	}
	cp := conductor.Contraparte{DSP: pv.DSP(), ID: p.DID}
	var visto, rechazo bool
	var motivo string
	ofertas, err := c.Catalogo(ctx, cx, cp)
	evs := pv.Eventos()
	for _, e := range evs {
		if e.DID != did {
			continue
		}
		if e.Tipo == "CatalogRequest" {
			visto = true
		}
		if e.Tipo == "Rejected" {
			rechazo, motivo = true, e.Error
		}
		cx.Anota("TCK provider", "%s from %s %s", e.Tipo, e.DID, e.Error)
		for _, s := range e.Pasos {
			cx.Anota("DCP", "%s", s)
		}
	}
	if rechazo && !visto {
		return fmt.Errorf("the TCK could not verify the consumer's identity: %s", motivo)
	}
	if !visto {
		return fmt.Errorf("consumer %s did not request the TCK's catalog", did)
	}
	if err != nil {
		return fmt.Errorf("the TCK delivered its catalog, but the consumer did not process it: %w", err)
	}
	for _, o := range ofertas {
		if o.Dataset == proveedor.Dataset {
			cx.Compartido["prv.oferta"] = string(o.Politica)
			return nil
		}
	}
	return fmt.Errorf("the consumer cannot find `%s` in the TCK's catalog (%d offers): it does not understand its DCAT/ODRL", proveedor.Dataset, len(ofertas))
}

func prvNegociacion(ctx context.Context, cx *caso.Contexto) error {
	pv, _ := provTCK(cx)
	p, _ := participante(cx)
	did := cx.Config["consumer.id"]
	c, err := conductorConsumidor(cx)
	if err != nil {
		return err
	}
	{
		var oferta = conductor.Oferta{Dataset: proveedor.Dataset, Politica: json.RawMessage(cx.Compartido["prv.oferta"])}
		id, err := c.Negocia(ctx, cx, conductor.Contraparte{DSP: pv.DSP(), ID: p.DID}, oferta)
		if err != nil {
			anotaProveedor(cx, pv)
			return err
		}
		var estado, acuerdo, det string
		err = espera(ctx, cx, func() (bool, error) {
			estado, acuerdo, det, err = c.Negociacion(ctx, cx, id)
			return err != nil || estado == "FINALIZED" || estado == "TERMINATED", err
		})
		anotaProveedor(cx, pv)
		if err != nil || estado != "FINALIZED" {
			return fmt.Errorf("the consumer did not reach FINALIZED (state %s %s): did it accept the TCK's identity when it received the agreement?", estado, det)
		}
		cx.Compartido["prv.acuerdo"] = acuerdo
	}
	e, ok := pv.EsperaEstado(ctx, did, esperaTCK, func(e proveedor.Estado) bool {
		for _, s := range e.Negociaciones {
			if s == "FINALIZED" {
				return true
			}
		}
		return false
	})
	anotaProveedor(cx, pv)
	if !ok {
		return fmt.Errorf("the TCK did not see the agreement being verified (negotiations: %v)", e.Negociaciones)
	}
	return nil
}

func prvTransferencia(ctx context.Context, cx *caso.Contexto) error {
	pv, _ := provTCK(cx)
	p, _ := participante(cx)
	did := cx.Config["consumer.id"]
	c, err := conductorConsumidor(cx)
	if err != nil {
		return err
	}
	{
		// Con varios formatos ofrecidos, el de `transfer.type` si es uno de ellos.
		formato := pv.Formatos[0]
		for _, f := range pv.Formatos {
			if f == cx.Config["transfer.type"] {
				formato = f
			}
		}
		// Las vias que tiene el consumidor: si no tiene la elegida, el control
		// plane de EDC acabara en «No dataplane found» sin decir cual faltaba.
		if vs, err := c.Vias(ctx, cx); err == nil {
			var tiene []string
			for _, v := range vs {
				tiene = append(tiene, v.Formato+" ("+v.Plano+")")
				if v.Formato == formato {
					tiene = nil
					break
				}
			}
			if tiene != nil {
				return fmt.Errorf("your connector has no data plane for %s; its transfer types are %v. Pick one of them, or register a data plane that serves it", formato, tiene)
			}
			cx.Anota("consumer", "it has a data plane for %s", formato)
		} else {
			cx.Anota("consumer", "could not read its transfer types (%v); carrying on", err)
		}
		var meta map[string]string
		if proveedor.EsPush(formato) && pv.PideElConector() {
			meta = map[string]string{"destino": pv.Push.URL}
			cx.Anota("consumer", "transfer %s requested through its management API, with dataplaneMetadata.destino = %s", formato, proveedor.SinQuery(pv.Push.URL))
		} else {
			cx.Anota("consumer", "transfer %s requested through its management API", formato)
		}
		tp, err := c.Transfiere(ctx, cx, conductor.Contraparte{DSP: pv.DSP(), ID: p.DID}, proveedor.Dataset,
			cx.Compartido["prv.acuerdo"], formato, meta)
		if err != nil {
			anotaProveedor(cx, pv)
			return err
		}
		cx.Compartido["prv.tp"] = tp
		var estado, det string
		// En PUSH el TCK envia y cierra enseguida: el consumidor puede pasar
		// de REQUESTED a COMPLETED sin que se le vea en STARTED.
		err = espera(ctx, cx, func() (bool, error) {
			estado, det, err = c.Transferencia(ctx, cx, tp)
			return err != nil || estado == "STARTED" || estado == "COMPLETED" || estado == "TERMINATED", err
		})
		if err != nil || (estado != "STARTED" && estado != "COMPLETED") {
			motivo := rechazoTransferencia(cx, pv)
			if lista := rechazoDeDestino(det); lista && meta != nil {
				motivo = ". Your connector rejected the requested destination: its data plane only accepts the hosts on its allow-list " +
					"of destinations. Add your destination's host there, or pick «Forced by the TCK», which does not touch your connector"
			} else if proveedor.EsPush(formato) && estado == "TERMINATED" && motivo == "" && !pv.EcoDestino {
				motivo = ". The TCK accepted the request and sent it a TransferStartMessage without a dataAddress, which is what DSP 2025-1 requires for PUSH " +
					"(it only goes with PULL). EDC as a provider does send one (it echoes back its own destination), and some consumers depend on that: " +
					"EDC copies it to its data plane's /started, and a data plane that requires an endpoint there fails. " +
					"To test the rest of the transfer, run again choosing, in the web's «Advanced settings», the PUSH start «Like EDC» " +
					"(in the plan, `tck_provider.edc_push_compat` = true)"
			}
			return fmt.Errorf("the consumer's transfer did not reach STARTED (%s %s)%s", estado, det, motivo)
		}
	}
	arrancada := func(t proveedor.EstadoTP) bool {
		return t.Estado == "STARTED" || t.Estado == "COMPLETED" || (t.Modo != "" && t.Enviado)
	}
	e, ok := pv.EsperaEstado(ctx, did, esperaTCK, func(e proveedor.Estado) bool {
		for _, t := range e.Transferencias {
			if arrancada(t) {
				return true
			}
		}
		return false
	})
	if !ok {
		return fmt.Errorf("the TCK did not get to start any transfer (%v)%s", e.Transferencias, rechazoTransferencia(cx, pv))
	}
	anotaProveedor(cx, pv)
	for _, t := range e.Transferencias {
		if arrancada(t) && (cx.Compartido["prv.tp"] == "" || t.CPID == cx.Compartido["prv.tp"]) {
			cx.Compartido["prv.ppid"] = t.PPID
		}
	}
	if cx.Compartido["prv.ppid"] == "" {
		cx.Compartido["prv.ppid"] = e.Transferencias[len(e.Transferencias)-1].PPID
	}
	return nil
}

// rechazoDeDestino: el plano de datos del consumidor no acepto el destino
// pedido (hay planos de datos que lo dicen asi en el errorDetail que copia EDC).
func rechazoDeDestino(det string) bool {
	d := strings.ToLower(det)
	return strings.Contains(d, "not allowed") || strings.Contains(d, "no está permitido")
}

// rechazoTransferencia anota los eventos del TCK y devuelve, si lo hubo, por
// que rechazo el TransferRequestMessage: es la causa que hay que leer primero.
func rechazoTransferencia(cx *caso.Contexto, pv *proveedor.Proveedor) string {
	evs := pv.Eventos()
	var motivo string
	for _, e := range evs {
		if e.Tipo == "TransferRequest" && e.Error != "" {
			motivo = ": the TCK rejected the TransferRequestMessage because " + e.Error
		}
	}
	for _, e := range evs {
		d := e.Tipo
		if e.Detalle != "" {
			d += ": " + e.Detalle
		}
		if e.Error != "" {
			d += " — ERROR: " + e.Error
		}
		cx.Anota("TCK provider", "%s", d)
	}
	return motivo
}

// prvDato: en PULL el TCK lee por el lado del consumidor (su EDR y su plano de
// datos, con las plantillas `transfer.edr`/`transfer.data`) y
// comprueba la huella de lo que llega y de lo que sirvio.
func prvDato(ctx context.Context, cx *caso.Contexto) error {
	pv, _ := provTCK(cx)
	did := cx.Config["consumer.id"]
	ppid := cx.Compartido["prv.ppid"]
	huella, _ := datos.HuellaSintetico(ppid, pv.Bytes)
	if t, ok := tpDe(pv, did, ppid); ok && t.Modo != "" {
		return prvDatoPush(ctx, cx, pv, did, ppid, huella)
	}
	if cx.Config["transfer.edr"] == "" {
		return caso.Omitir{Motivo: "with PULL the TCK downloads the data through your data plane, as your application would: the EDR template (`transfer.edr`) is missing"}
	}
	{
		tp := cx.Compartido["prv.tp"]
		u := strings.ReplaceAll(cx.Config["transfer.edr"], "{tp}", tp)
		var r red.Respuesta
		err := espera(ctx, cx, func() (bool, error) {
			var e error
			r, e = red.Pide(ctx, cx, http.MethodGet, u, nil, nil)
			return e == nil && r.Estado == http.StatusOK, nil
		})
		if err != nil {
			return fmt.Errorf("the consumer publishes no EDR for %s: %w", tp, err)
		}
		var da struct {
			Endpoint   string                         `json:"endpoint"`
			Properties []struct{ Name, Value string } `json:"endpointProperties"`
		}
		_ = r.JSON(&da)
		var tok string
		for _, p := range da.Properties {
			if p.Name == "access_token" {
				tok = p.Value
			}
		}
		cx.Secreto(tok)
		dst := da.Endpoint
		if t := cx.Config["transfer.data"]; t != "" {
			dst = strings.ReplaceAll(t, "{tp}", tp)
		}
		var v *datos.Resultado
		var st int
		err = espera(ctx, cx, func() (bool, error) {
			var e error
			st, v, e = descarga(ctx, cx, dst, tok)
			return v != nil, e
		})
		if err != nil {
			anotaProveedor(cx, pv)
			return fmt.Errorf("through the consumer's data plane: %w (last HTTP %d)", err, st)
		}
		if v.Bytes != pv.Bytes || v.SHA256 != huella {
			return fmt.Errorf("%d bytes arrived with sha256 %s; the TCK served %d with %s", v.Bytes, v.SHA256, pv.Bytes, huella)
		}
	}
	_, ok := pv.EsperaEstado(ctx, did, esperaTCK, func(e proveedor.Estado) bool {
		for _, t := range e.Transferencias {
			if t.PPID == ppid && t.Completo {
				return true
			}
		}
		return false
	})
	anotaProveedor(cx, pv)
	if !ok {
		return fmt.Errorf("the TCK did not get to serve the complete data for %s", ppid)
	}
	cx.Anota("integrity", "served complete: %d bytes, sha256 %s", pv.Bytes, huella)
	return nil
}

func tpDe(pv *proveedor.Proveedor, did, ppid string) (proveedor.EstadoTP, bool) {
	e, _ := pv.EsperaEstado(context.Background(), did, 0, func(proveedor.Estado) bool { return true })
	for _, t := range e.Transferencias {
		if t.PPID == ppid {
			return t, true
		}
	}
	return proveedor.EstadoTP{}, false
}

// prvDatoPush: el TCK envia el dato al destino elegido y deja en el resultado
// lo que llego (Recibido). En su sumidero lo ve entero; en un destino ajeno
// solo sabe lo que este acepto, y deja la huella y la descarga para comparar.
func prvDatoPush(ctx context.Context, cx *caso.Contexto, pv *proveedor.Proveedor, did, ppid, huella string) error {
	e, _ := pv.EsperaEstado(ctx, did, esperaTCK, func(e proveedor.Estado) bool {
		for _, t := range e.Transferencias {
			if t.PPID == ppid && t.Enviado {
				return true
			}
		}
		return false
	})
	anotaProveedor(cx, pv)
	var tp proveedor.EstadoTP
	for _, x := range e.Transferencias {
		if x.PPID == ppid {
			tp = x
		}
	}
	rec := &caso.Recibido{Destino: proveedor.SinQuery(tp.Destino), Modo: tp.Modo, Metodo: tp.Metodo, Estado: tp.Respuesta,
		Bytes: tp.Servidos, Esperados: pv.Bytes, SHA256: huella, Cabeceras: tp.Auth,
		Descarga: fmt.Sprintf("api/v1/source?seed=%s&bytes=%d", url.QueryEscape(ppid), pv.Bytes)}
	cx.Recibido = rec
	if !tp.Enviado {
		return fmt.Errorf("the TCK did not get to send the data to %s", rec.Destino)
	}
	if tp.Sumidero != nil {
		// Lo que el sumidero vio, no lo que el TCK cree haber enviado.
		ls := tp.Sumidero.Llegadas()
		if len(ls) == 0 {
			return fmt.Errorf("the data did not reach the TCK sink: %s", tp.Envio)
		}
		l := ls[len(ls)-1]
		rec.Bytes, rec.Llegado, rec.Cabeceras, rec.Muestra = l.Resultado.Bytes, l.Resultado.SHA256, l.Cabeceras, string(l.Muestra)
		rec.Nota = "Emulation: the data went to the TCK sink instead of your connector's destination"
		if tp.Declarado != "" {
			rec.Nota += " (" + proveedor.SinQuery(tp.Declarado) + ")"
		}
		cx.Anota("TCK sink", "%s %d bytes, sha256 %s, headers %v", l.Metodo, l.Resultado.Bytes, l.Resultado.SHA256, l.Cabeceras)
		if l.Error != "" || l.Resultado.Bytes != pv.Bytes || l.Resultado.SHA256 != huella {
			return fmt.Errorf("%d bytes with sha256 %s reached the sink; the TCK sent %d with %s %s",
				l.Resultado.Bytes, l.Resultado.SHA256, pv.Bytes, huella, l.Error)
		}
		cx.Anota("integrity", "arrived complete: %d bytes, sha256 %s, same as sent", pv.Bytes, huella)
		return nil
	}
	if pv.PideElConector() && tp.Declarado != pv.Push.URL {
		return fmt.Errorf("your connector was asked for destination %s and published %s: it does not honour dataplaneMetadata.destino",
			proveedor.SinQuery(pv.Push.URL), proveedor.SinQuery(tp.Declarado))
	}
	if !tp.Completo {
		return fmt.Errorf("the data did not reach the destination complete: %s", tp.Envio)
	}
	rec.Nota = "The TCK cannot see this destination: compare the hash there, or download the sent data here"
	switch {
	case pv.PideElConector():
		rec.Nota += ". Your connector asked for it (dataplaneMetadata.destino) and its data plane published it: the real path of a PUSH"
	case tp.Modo == proveedor.PushPropio && tp.Declarado != "":
		rec.Nota += ". Your connector published " + proveedor.SinQuery(tp.Declarado) + "; the TCK ignored it and used yours"
	}
	cx.Anota("integrity", "sent complete and accepted: %d bytes, sha256 %s (%s)", pv.Bytes, huella, tp.Envio)
	return nil
}

func prvTermina(ctx context.Context, cx *caso.Contexto) error {
	if t, ok := tpDe(provTCKSiHay(cx), cx.Config["consumer.id"], cx.Compartido["prv.ppid"]); ok && t.Modo != "" {
		return prvTerminaPush(ctx, cx)
	}
	pv, _ := provTCK(cx)
	p, _ := participante(cx)
	did := cx.Config["consumer.id"]
	ppid := cx.Compartido["prv.ppid"]
	c, err := conductorConsumidor(cx)
	if err != nil {
		return err
	}
	if err := c.Termina(ctx, cx, cx.Compartido["prv.tp"]); err != nil {
		return err
	}
	_, ok := pv.EsperaEstado(ctx, did, esperaTCK, func(e proveedor.Estado) bool {
		for _, t := range e.Transferencias {
			if t.PPID == ppid && t.Estado == "TERMINATED" {
				return true
			}
		}
		return false
	})
	anotaProveedor(cx, pv)
	if !ok {
		return fmt.Errorf("the consumer sent no TransferTerminationMessage to the TCK")
	}
	// Y el acceso queda cerrado: el TCK lo comprueba contra si mismo.
	// Con el token REAL de la transferencia: uno inventado daria 401 siempre.
	st, _, err := descarga(ctx, cx, p.Base+"/data/"+ppid, pv.TokenDe(ppid))
	if err != nil {
		return err
	}
	if st != http.StatusUnauthorized && st != http.StatusForbidden {
		return fmt.Errorf("after termination, the data endpoint answers %d", st)
	}
	return nil
}
