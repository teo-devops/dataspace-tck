// SPDX-License-Identifier: Apache-2.0

// Package red es el unico sitio por el que el TCK sale a la red.
//
// En modo servidor el TCK hace peticiones a URLs que escribe un desconocido.
// Sin una guarda eso es un SSRF de manual: «prueba mi conector en
// http://169.254.169.254/…». Por eso, salvo que se diga lo contrario, no se
// conecta a direcciones privadas, de loopback ni link-local, y la comprobacion
// se hace sobre la IP ya resuelta, no sobre el nombre (DNS rebinding).
package red

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
)

// Cerrada mientras nadie diga lo contrario: olvidar Configura no puede abrirla.
var permitePrivada = false

// Configura la guarda. La CLI la deja abierta (pruebas en local, KinD); el
// servidor la cierra salvo que se arranque con --red-privada.
func Configura(privada bool) { permitePrivada = privada }

// ErrDestinoProhibido: la guarda rechazo la direccion.
var ErrDestinoProhibido = errors.New("destination not allowed: private, loopback or link-local address")

func controla(_, direccion string, _ syscall.RawConn) error {
	if permitePrivada {
		return nil
	}
	host, _, err := net.SplitHostPort(direccion)
	if err != nil {
		return err
	}
	if prohibida(net.ParseIP(host)) {
		return fmt.Errorf("%w (%s)", ErrDestinoProhibido, host)
	}
	return nil
}

// Rangos que no son privados para la biblioteca estandar, pero tampoco Internet.
// 100.64/10 es donde algunas nubes publican sus metadatos.
var rangosEspeciales = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{
		"0.0.0.0/8",       // «esta red»: en Linux, 0.x llega a la propia maquina
		"100.64.0.0/10",   // CGNAT
		"192.0.0.0/24",    // asignaciones de protocolo
		"192.0.2.0/24",    // documentacion
		"198.18.0.0/15",   // pruebas de rendimiento
		"198.51.100.0/24", // documentacion
		"203.0.113.0/24",  // documentacion
		"240.0.0.0/4",     // reservado, con 255.255.255.255
		"2001:db8::/32",   // documentacion
	} {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		out = append(out, n)
	}
	return out
}()

// Prefijos IPv6 que llevan una IPv4 dentro: se juzga la de dentro, que es a
// donde acaba llegando la peticion.
var nat64 = &net.IPNet{IP: net.ParseIP("64:ff9b::"), Mask: net.CIDRMask(96, 128)}
var seisAcuatro = &net.IPNet{IP: net.ParseIP("2002::"), Mask: net.CIDRMask(16, 128)}

func prohibida(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	for _, n := range rangosEspeciales {
		if n.Contains(ip) {
			return true
		}
	}
	if nat64.Contains(ip) {
		return prohibida(net.IP(ip.To16()[12:16]))
	}
	if seisAcuatro.Contains(ip) {
		return prohibida(net.IP(ip.To16()[2:6]))
	}
	return false
}

type claveBusqueda struct{}

// ConBusqueda: dominio de busqueda de la ejecucion, como `search` en
// resolv.conf. Un host sin puntos (`keycloak`) se conecta como
// `keycloak.<dominio>`, pero la peticion conserva su Host: lo que firma un
// emisor con el nombre corto sigue valiendo. Es lo que hace falta cuando el TCK
// vive en otro namespace que los conectores y sus DID usan nombres cortos.
func ConBusqueda(ctx context.Context, dominio string) context.Context {
	if dominio == "" {
		return ctx
	}
	return context.WithValue(ctx, claveBusqueda{}, strings.Trim(dominio, "."))
}

func marca(ctx context.Context, red, dir string, d *net.Dialer) (net.Conn, error) {
	if dom, _ := ctx.Value(claveBusqueda{}).(string); dom != "" {
		if host, puerto, err := net.SplitHostPort(dir); err == nil && !strings.Contains(host, ".") &&
			!strings.Contains(host, ":") && host != "localhost" {
			dir = net.JoinHostPort(host+"."+dom, puerto)
		}
	}
	return d.DialContext(ctx, red, dir)
}

// Cliente HTTP con limites: nada de esperar para siempre a un conector colgado.
func Cliente() *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: controla}
	return &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			DialContext:           func(ctx context.Context, r, dir string) (net.Conn, error) { return marca(ctx, r, dir, d) },
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			MaxIdleConns:          8,
		},
		// Una redireccion podria llevar a un destino que la guarda no vio en
		// el plan; el dialer la vuelve a comprobar igualmente.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

// Cabeceras devuelve las cabeceras declaradas bajo un prefijo del plan, p. ej.
// `consumer.headers.X-Api-Key` -> X-Api-Key.
func Cabeceras(cfg map[string]string, prefijo string) http.Header {
	h := http.Header{}
	p := prefijo + ".headers."
	for k, v := range cfg {
		if strings.HasPrefix(k, p) {
			h.Set(strings.TrimPrefix(k, p), v)
		}
	}
	return h
}

// Respuesta de una peticion JSON.
type Respuesta struct {
	Estado int
	Cuerpo []byte
}

// JSON decodifica el cuerpo en v.
func (r Respuesta) JSON(v any) error {
	if err := json.Unmarshal(r.Cuerpo, v); err != nil {
		return fmt.Errorf("response %d is not JSON: %s", r.Estado, recorta(r.Cuerpo, 300))
	}
	return nil
}

// Pide hace una peticion, la anota como evidencia y devuelve el cuerpo (hasta
// 4 MiB: lo que se guarda en memoria son respuestas de control, no datos).
func Pide(ctx context.Context, cx *caso.Contexto, metodo, url string, cab http.Header, cuerpo any) (Respuesta, error) {
	var rd io.Reader
	var enviado []byte
	if cuerpo != nil {
		b, err := json.Marshal(cuerpo)
		if err != nil {
			return Respuesta{}, err
		}
		enviado, rd = b, bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, url, rd)
	if err != nil {
		return Respuesta{}, err
	}
	for k, vs := range cab {
		req.Header[k] = vs
	}
	if cuerpo != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	res, err := Cliente().Do(req)
	if err != nil {
		cx.Anota(metodo+" "+url, "no response: %v", err)
		return Respuesta{}, fmt.Errorf("%w: %v", caso.ErrSinRespuesta, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	cx.Anota(metodo+" "+url, "-> %d %s | sent: %s", res.StatusCode, recorta(b, 600), recorta(enviado, 400))
	return Respuesta{Estado: res.StatusCode, Cuerpo: b}, nil
}

// TokenOAuth obtiene un token por client_credentials (el de una API de
// administracion protegida con OAuth2, como la del emisor en el MVD).
func TokenOAuth(ctx context.Context, cx *caso.Contexto, u, cliente, secreto string) (string, error) {
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {cliente}, "client_secret": {secreto}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := Cliente().Do(req)
	if err != nil {
		cx.Anota("POST "+u, "no response: %v", err)
		return "", fmt.Errorf("%w: %v", caso.ErrSinRespuesta, err)
	}
	defer res.Body.Close()
	var t struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&t)
	cx.Anota("POST "+u, "-> %d (token OAuth2: %v)", res.StatusCode, t.AccessToken != "")
	if res.StatusCode != http.StatusOK || t.AccessToken == "" {
		return "", fmt.Errorf("could not obtain an OAuth2 token from %s (HTTP %d)", u, res.StatusCode)
	}
	cx.Secreto(t.AccessToken)
	return t.AccessToken, nil
}

func recorta(b []byte, n int) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
