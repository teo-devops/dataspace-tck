// SPDX-License-Identifier: Apache-2.0

package identidad

import (
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/red"
)

// ErrInalcanzable: no se llego al documento DID (red, DNS). No dice nada del
// DID en si.
var ErrInalcanzable = errors.New("DID inalcanzable")

// Resolutor de did:web, con reescrituras: dentro de un cluster los DID usan
// nombres de Service (`issuerservice:10016`) que el TCK, desde fuera, alcanza
// por otra URL (un port-forward, un ingress). Una reescritura `host:puerto=URL`
// cambia el destino de la peticion; nunca el DID ni lo que se firma.
type Resolutor struct {
	HTTP         bool   // did:web sobre http (como `edc.iam.did.web.use.https=false`)
	Busqueda     string // dominio de busqueda para hosts cortos (ver red.ConBusqueda)
	reescrituras map[string]string
	cliente      *http.Client
	mu           sync.Mutex
	cache        map[string]enCache
}

// VidaCache: cuanto se reutiliza un documento DID. El resolutor del servicio
// vive lo que el proceso; sin caducidad, la cache crecia sin fin y un documento
// cambiado (un reto publicado) no se veia hasta reiniciar.
const VidaCache = 5 * time.Minute

type enCache struct {
	doc    map[string]any
	caduca time.Time
}

// NuevoResolutor. `reglas` son cadenas `host:puerto=http://destino`.
func NuevoResolutor(usarHTTP bool, reglas []string, cliente *http.Client) *Resolutor {
	r := &Resolutor{HTTP: usarHTTP, reescrituras: map[string]string{}, cliente: cliente, cache: map[string]enCache{}}
	for _, regla := range reglas {
		if k, v, ok := strings.Cut(strings.TrimSpace(regla), "="); ok {
			r.reescrituras[strings.ToLower(k)] = strings.TrimRight(v, "/")
		}
	}
	return r
}

// Reescribe una URL si su host:puerto tiene regla.
func (r *Resolutor) Reescribe(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	if dst, ok := r.reescrituras[strings.ToLower(p.Host)]; ok {
		return dst + p.RequestURI()
	}
	return u
}

// URLDocumento: did:web:host%3Apuerto:a:b -> http(s)://host:puerto/a/b/did.json
func (r *Resolutor) URLDocumento(did string) (string, error) {
	if !strings.HasPrefix(did, "did:web:") {
		return "", fmt.Errorf("did:web only: %s", did)
	}
	partes := strings.Split(strings.TrimPrefix(did, "did:web:"), ":")
	host, err := url.PathUnescape(partes[0])
	if err != nil || host == "" {
		return "", fmt.Errorf("invalid DID host: %s", did)
	}
	esquema := "https"
	if r.HTTP {
		esquema = "http"
	}
	ruta := "/.well-known"
	if len(partes) > 1 {
		ruta = "/" + strings.Join(partes[1:], "/")
	}
	return r.Reescribe(esquema + "://" + host + ruta + "/did.json"), nil
}

func (r *Resolutor) Documento(ctx context.Context, did string) (map[string]any, error) {
	r.mu.Lock()
	if e, ok := r.cache[did]; ok && time.Now().Before(e.caduca) {
		r.mu.Unlock()
		return e.doc, nil
	}
	r.mu.Unlock()
	return r.DocumentoFresco(ctx, did)
}

// DocumentoFresco lo pide siempre, sin mirar la cache (y la renueva): para lo
// que acaba de cambiar quien controla el DID, como un reto publicado.
func (r *Resolutor) DocumentoFresco(ctx context.Context, did string) (map[string]any, error) {
	u, err := r.URLDocumento(did)
	if err != nil {
		return nil, err
	}
	// El resolutor se usa tambien desde los handlers HTTP del TCK, cuyo ctx no
	// es el de la ejecucion: el dominio de busqueda va con el resolutor.
	req, _ := http.NewRequestWithContext(red.ConBusqueda(ctx, r.Busqueda), http.MethodGet, u, nil)
	resp, err := r.cliente.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s (%s): %v", ErrInalcanzable, did, u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", u, resp.StatusCode)
	}
	var d map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&d); err != nil {
		return nil, fmt.Errorf("unreadable DID document at %s: %w", u, err)
	}
	if d["id"] != did {
		return nil, fmt.Errorf("the document at %s claims to be %v, not %s", u, d["id"], did)
	}
	r.mu.Lock()
	ahora := time.Now()
	for k, e := range r.cache {
		if ahora.After(e.caduca) {
			delete(r.cache, k)
		}
	}
	r.cache[did] = enCache{d, ahora.Add(VidaCache)}
	r.mu.Unlock()
	return d, nil
}

// ClavePublica de un kid `did#fragmento`.
func (r *Resolutor) ClavePublica(ctx context.Context, kid string) (crypto.PublicKey, error) {
	did, frag, _ := strings.Cut(kid, "#")
	d, err := r.Documento(ctx, did)
	if err != nil {
		return nil, err
	}
	vms, _ := d["verificationMethod"].([]any)
	for _, v := range vms {
		m, _ := v.(map[string]any)
		id, _ := m["id"].(string)
		if id == kid || id == "#"+frag {
			jwk, _ := m["publicKeyJwk"].(map[string]any)
			if jwk == nil {
				return nil, fmt.Errorf("%s does not publish the key as publicKeyJwk", kid)
			}
			return ClaveDeJWK(jwk)
		}
	}
	return nil, fmt.Errorf("%s is not in the DID document", kid)
}

// ---------------------------------------------------------------- registro

// Los participantes vivos, por id de ejecucion. Al terminar se dan de baja y
// su DID deja de resolverse: no queda nada.
var (
	regMu    sync.Mutex
	registro = map[string]*Participante{}
)

func Alta(p *Participante, res *Resolutor) {
	p.res = res
	regMu.Lock()
	registro[p.ID] = p
	regMu.Unlock()
}

func Baja(p *Participante) {
	regMu.Lock()
	delete(registro, p.ID)
	regMu.Unlock()
}

// Rutas atiende /tck/<id>/... de todos los participantes vivos.
func Rutas() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resto := strings.TrimPrefix(r.URL.Path, "/tck/")
		id, sub, _ := strings.Cut(resto, "/")
		regMu.Lock()
		p := registro[id]
		regMu.Unlock()
		if p == nil {
			http.NotFound(w, r)
			return
		}
		p.Sirve(w, r, sub)
	})
}
