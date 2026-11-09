// SPDX-License-Identifier: Apache-2.0

// Package interop: casos de los niveles interop e integridad.
//
// El consumidor bajo prueba recorre el ciclo completo de DSP contra el
// proveedor —catalogo, negociacion, transferencia— y el TCK comprueba el
// resultado y el dato. Es el flujo de las colecciones Bruno de los escenarios,
// convertido en casos con identificador, dependencias y evidencia.
package interop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/conductor"
	"github.com/teo-devops/dataspace-tck/internal/datos"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

func init() {
	caso.Registra(
		caso.Caso{
			ID: "INT:01-01", Nivel: caso.Interop, Obligatorio: true,
			Titulo:     "The consumer gets the provider's catalog and the dataset has an offer",
			Referencia: "DSP 2025-1 §Catalog Protocol",
			Ejecutar:   catalogo,
		},
		caso.Caso{
			ID: "INT:02-01", Nivel: caso.Interop, Obligatorio: true,
			Titulo:     "The negotiation reaches FINALIZED with an agreement",
			Referencia: "DSP 2025-1 §Contract Negotiation Protocol (FINALIZED state)",
			Depende:    []string{"INT:01-01"},
			Ejecutar:   negociacion,
		},
		caso.Caso{
			ID: "INT:03-01", Nivel: caso.Interop, Obligatorio: true,
			Titulo:     "The transfer starts (PULL: STARTED; PUSH: STARTED or COMPLETED)",
			Referencia: "DSP 2025-1 §Transfer Process Protocol",
			Depende:    []string{"INT:02-01"},
			Ejecutar:   transferencia,
		},
		caso.Caso{
			ID: "DAT:01-01", Nivel: caso.Integridad, Obligatorio: true,
			Titulo:     "Without the EDR token, the data endpoint hands out nothing",
			Referencia: "DSP 2025-1 §Transfer Process: dataAddress with authorization; provider sovereignty",
			Depende:    []string{"INT:03-01"},
			Ejecutar:   sinToken,
		},
		caso.Caso{
			ID: "DAT:01-02", Nivel: caso.Integridad, Obligatorio: true,
			Titulo:     "With the EDR token the data arrives, complete and as expected",
			Referencia: "integrity: size and SHA-256 against what the provider publishes",
			Depende:    []string{"INT:03-01"},
			Ejecutar:   conToken,
		},
		caso.Caso{
			ID: "DAT:01-03", Nivel: caso.Integridad, Obligatorio: true,
			Titulo:     "Once the transfer is terminated, the same token no longer opens the data",
			Referencia: "DSP 2025-1 §Transfer Process (TERMINATED); usage control",
			Depende:    []string{"DAT:01-02"},
			Ejecutar:   tokenCaduca,
		},
	)
}

func requiere(cx *caso.Contexto, claves ...string) error {
	var faltan []string
	for _, k := range claves {
		if strings.TrimSpace(cx.Config[k]) == "" {
			faltan = append(faltan, "`"+k+"`")
		}
	}
	if len(faltan) > 0 {
		return caso.Omitir{Motivo: "missing " + strings.Join(faltan, ", ")}
	}
	return nil
}

func contraparteDe(cx *caso.Contexto) conductor.Contraparte {
	return conductor.Contraparte{DSP: cx.Config["provider.dsp"], ID: cx.Config["provider.id"]}
}

// espera repite paso hasta que diga que ha terminado o se agoten los intentos.
func espera(ctx context.Context, cx *caso.Contexto, paso func() (bool, error)) error {
	intentos, _ := strconv.Atoi(cx.Config["wait.attempts"])
	if intentos <= 0 {
		intentos = 30
	}
	ms, _ := strconv.Atoi(cx.Config["wait.ms"])
	if ms <= 0 {
		ms = 2000
	}
	for i := 0; i < intentos; i++ {
		listo, err := paso()
		if err != nil || listo {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(ms) * time.Millisecond):
		}
	}
	return fmt.Errorf("gave up waiting (%d attempts of %d ms)", intentos, ms)
}

func catalogo(ctx context.Context, cx *caso.Contexto) error {
	if err := requiere(cx, "provider.dsp", "provider.id", "transfer.dataset"); err != nil {
		return err
	}
	c, err := conductor.Para(cx.Config, "consumer")
	if err != nil {
		return err
	}
	ofertas, err := c.Catalogo(ctx, cx, contraparteDe(cx))
	if err != nil {
		return err
	}
	ds := cx.Config["transfer.dataset"]
	for _, o := range ofertas {
		if o.Dataset == ds {
			cx.Compartido["oferta"] = string(o.Politica)
			cx.Anota("catalog", "%d offer(s) in total; dataset %s has an offer", len(ofertas), ds)
			return nil
		}
	}
	return fmt.Errorf("dataset `%s` is not in the catalog the consumer sees (%d offers): does it not exist, or does its access policy exclude this consumer?", ds, len(ofertas))
}

func negociacion(ctx context.Context, cx *caso.Contexto) error {
	c, err := conductor.Para(cx.Config, "consumer")
	if err != nil {
		return err
	}
	o := conductor.Oferta{Dataset: cx.Config["transfer.dataset"], Politica: json.RawMessage(cx.Compartido["oferta"])}
	id, err := c.Negocia(ctx, cx, contraparteDe(cx), o)
	if err != nil {
		return err
	}
	var ultimo, detalle string
	err = espera(ctx, cx, func() (bool, error) {
		estado, acuerdo, d, err := c.Negociacion(ctx, cx, id)
		ultimo, detalle = estado, d
		if err != nil {
			return false, err
		}
		switch estado {
		case "FINALIZED":
			if acuerdo == "" {
				return false, fmt.Errorf("FINALIZED without contractAgreementId")
			}
			cx.Compartido["acuerdo"] = acuerdo
			return true, nil
		case "TERMINATED":
			return false, fmt.Errorf("the negotiation ended without an agreement: %s", d)
		}
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("%w (last state %s %s)", err, ultimo, detalle)
	}
	return nil
}

func transferencia(ctx context.Context, cx *caso.Contexto) error {
	if err := requiere(cx, "transfer.type"); err != nil {
		return err
	}
	c, err := conductor.Para(cx.Config, "consumer")
	if err != nil {
		return err
	}
	destino := map[string]string{}
	for k, v := range cx.Config {
		if strings.HasPrefix(k, "transfer.destination.") {
			destino[strings.TrimPrefix(k, "transfer.destination.")] = v
		}
	}
	tipo := cx.Config["transfer.type"]
	id, err := c.Transfiere(ctx, cx, contraparteDe(cx), cx.Config["transfer.dataset"], cx.Compartido["acuerdo"], tipo, destino)
	if err != nil {
		return err
	}
	cx.Compartido["tp"] = id
	push := strings.HasSuffix(strings.ToUpper(tipo), "-PUSH")
	var ultimo, detalle string
	err = espera(ctx, cx, func() (bool, error) {
		estado, d, err := c.Transferencia(ctx, cx, id)
		ultimo, detalle = estado, d
		if err != nil {
			return false, err
		}
		switch {
		case estado == "STARTED", push && estado == "COMPLETED":
			return true, nil
		case estado == "TERMINATED":
			return false, fmt.Errorf("the transfer was terminated: %s", d)
		}
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("%w (last state %s %s)", err, ultimo, detalle)
	}
	return nil
}

// --------------------------------------------------------------- integridad

func plantilla(cx *caso.Contexto, clave string) (string, error) {
	t := cx.Config[clave]
	if t == "" {
		return "", caso.Omitir{Motivo: fmt.Sprintf("missing `%s` (URL with {tp} = the consumer's process id)", clave)}
	}
	return strings.ReplaceAll(t, "{tp}", cx.Compartido["tp"]), nil
}

// edr obtiene el endpoint y el token de acceso del EDR, en la forma DataAddress
// de EDC (`endpoint` + `endpointProperties[access_token]`).
func edr(ctx context.Context, cx *caso.Contexto) (endpoint, token string, err error) {
	if t, ok := cx.Compartido["edr.token"]; ok {
		return cx.Compartido["edr.endpoint"], t, nil
	}
	u, err := plantilla(cx, "transfer.edr")
	if err != nil {
		return "", "", err
	}
	var r red.Respuesta
	err = espera(ctx, cx, func() (bool, error) {
		var e error
		r, e = red.Pide(ctx, cx, http.MethodGet, u, red.Cabeceras(cx.Config, "transfer.edr"), nil)
		return e == nil && r.Estado == http.StatusOK, nil
	})
	if err != nil {
		return "", "", fmt.Errorf("no EDR at %s: %w", u, err)
	}
	endpoint, token, err = leeEDR(r.Cuerpo)
	if err != nil {
		return "", "", err
	}
	cx.Secreto(token)
	cx.Compartido["edr.endpoint"], cx.Compartido["edr.token"] = endpoint, token
	return endpoint, token, nil
}

// leeEDR entiende las formas en que un plano de datos entrega la direccion: la
// DataAddress suelta o dentro de `dataAddress`, y el token como `access_token`
// (EDC) o `authorization` (Data Plane Signaling).
func leeEDR(cuerpo []byte) (endpoint, token string, err error) {
	type direccion struct {
		Endpoint   string `json:"endpoint"`
		Properties []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"endpointProperties"`
	}
	var doc struct {
		direccion
		Envuelta *direccion `json:"dataAddress"`
	}
	if err := json.Unmarshal(cuerpo, &doc); err != nil {
		return "", "", fmt.Errorf("the EDR is not JSON: %w", err)
	}
	da := doc.direccion
	if doc.Envuelta != nil {
		da = *doc.Envuelta
	}
	for _, p := range da.Properties {
		if p.Name == "access_token" || p.Name == "authorization" || strings.HasSuffix(p.Name, "/authorization") {
			token = p.Value
		}
	}
	if token == "" {
		return "", "", fmt.Errorf("the EDR carries no access token")
	}
	return da.Endpoint, token, nil
}

// urlDatos: la del plan si la hay (cuando el endpoint del EDR es un nombre
// interno del cluster del proveedor), y si no, la que anuncia el EDR.
func urlDatos(cx *caso.Contexto, endpoint string) (string, error) {
	if cx.Config["transfer.data"] != "" {
		return plantilla(cx, "transfer.data")
	}
	if endpoint == "" {
		return "", caso.Omitir{Motivo: "the EDR announces no endpoint and `transfer.data` is missing"}
	}
	return endpoint, nil
}

func descarga(ctx context.Context, cx *caso.Contexto, u, token string) (int, *datos.Resultado, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := red.Cliente().Do(req)
	if err != nil {
		cx.Anota("GET "+u, "no response: %v", err)
		return 0, nil, fmt.Errorf("%w: %v", caso.ErrSinRespuesta, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		cx.Anota("GET "+u, "-> %d (token: %v)", res.StatusCode, token != "")
		return res.StatusCode, nil, nil
	}
	v, err := datos.Verifica(res.Body, cx.Config["expected.contains"])
	if err != nil {
		return res.StatusCode, nil, err
	}
	// Del dato solo se anota la huella: el contenido no sale del proceso.
	cx.Anota("GET "+u, "-> 200, %d bytes, sha256 %s", v.Bytes, v.SHA256)
	return res.StatusCode, &v, nil
}

func sinToken(ctx context.Context, cx *caso.Contexto) error {
	endpoint, _, err := edr(ctx, cx)
	if err != nil {
		return err
	}
	u, err := urlDatos(cx, endpoint)
	if err != nil {
		return err
	}
	st, _, err := descarga(ctx, cx, u, "")
	if err != nil {
		return err
	}
	if st == http.StatusUnauthorized || st == http.StatusForbidden {
		return nil
	}
	return fmt.Errorf("without a token it answered %d; expected 401 or 403", st)
}

func conToken(ctx context.Context, cx *caso.Contexto) error {
	endpoint, token, err := edr(ctx, cx)
	if err != nil {
		return err
	}
	u, err := urlDatos(cx, endpoint)
	if err != nil {
		return err
	}
	var v *datos.Resultado
	var st int
	// El proxy de datos puede tardar un momento en publicar la ruta.
	err = espera(ctx, cx, func() (bool, error) {
		var e error
		st, v, e = descarga(ctx, cx, u, token)
		return v != nil, e
	})
	if err != nil {
		return fmt.Errorf("with the token: %w (last HTTP %d)", err, st)
	}
	if v.Bytes == 0 {
		return fmt.Errorf("200 without a body: the transfer delivered no data")
	}
	if err := comparaEsperado(cx, v); err != nil {
		return err
	}
	cx.Compartido["descarga.ok"] = "1"
	return nil
}

func comparaEsperado(cx *caso.Contexto, v *datos.Resultado) error {
	sha := strings.ToLower(cx.Config["expected.sha256"])
	bytes, _ := strconv.ParseInt(cx.Config["expected.bytes"], 10, 64)
	if s := cx.Config["expected.seed"]; s != "" && sha == "" {
		h, err := datos.HuellaSintetico(s, bytes)
		if err != nil {
			return err
		}
		sha = h
	}
	if bytes > 0 && v.Bytes != bytes {
		return fmt.Errorf("%d bytes arrived; expected %d", v.Bytes, bytes)
	}
	if sha != "" && v.SHA256 != sha {
		return fmt.Errorf("SHA-256 %s; expected %s: the data arrived altered or is something else", v.SHA256, sha)
	}
	if c := cx.Config["expected.contains"]; c != "" && !v.Contiene {
		return fmt.Errorf("the data does not contain `%s` in its first 64 KiB: is it the right source?", c)
	}
	if sha == "" && bytes == 0 && cx.Config["expected.contains"] == "" {
		cx.Anota("integrity", "no `expected.*` in the plan: only checking that something arrives")
	}
	return nil
}

func tokenCaduca(ctx context.Context, cx *caso.Contexto) error {
	c, err := conductor.Para(cx.Config, "consumer")
	if err != nil {
		return err
	}
	endpoint, token, err := edr(ctx, cx)
	if err != nil {
		return err
	}
	u, err := urlDatos(cx, endpoint)
	if err != nil {
		return err
	}
	if err := c.Termina(ctx, cx, cx.Compartido["tp"]); err != nil {
		return err
	}
	var st int
	err = espera(ctx, cx, func() (bool, error) {
		var e error
		st, _, e = descarga(ctx, cx, u, token)
		// 4xx: la ruta ya no existe o el token no vale. 503: ruta retirada en
		// un plano de datos que aun no la olvido. Cualquier otro 5xx se espera.
		return e == nil && (st >= 400 && st < 500 || st == http.StatusServiceUnavailable), nil
	})
	if err != nil {
		return fmt.Errorf("after termination, the token still opens the data (last HTTP %d)", st)
	}
	return nil
}
