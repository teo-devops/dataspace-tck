// SPDX-License-Identifier: Apache-2.0

// Package control: la prueba de que quien lanza un plan controla el
// participante que se va a probar.
//
// El servicio en linea hace peticiones a URLs que escribe un desconocido. Sin
// esto serviria para atacar a terceros («prueba el conector de mi
// competidor»). La identidad del dataspace ya resuelve el problema: quien
// controla un DID puede firmar con su clave o editar su documento. Hay dos
// formas de demostrarlo:
//
//   - firma: un JWT firmado con una clave del DID, con el reto en `nonce` y la
//     URL del servicio en `aud`;
//   - servicio: el reto publicado en el documento DID, en un servicio de tipo
//     DataspaceTckChallenge.
//
// El permiso que se obtiene acota el plan: solo puede apuntar al host del DID
// y a los de los servicios que el DID declara (DSP, Credential Service…), o a
// subdominios de esos mismos dominios.
package control

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/plan"
)

const (
	TipoServicio = "DataspaceTckChallenge"
	VidaReto     = 15 * time.Minute
	VidaPermiso  = time.Hour
)

type Reto struct {
	ID     string    `json:"id"`
	DID    string    `json:"did"`
	Valor  string    `json:"value"`
	Caduca time.Time `json:"expires"`
}

type Permiso struct {
	Token  string    `json:"permit"`
	DID    string    `json:"did"`
	Metodo string    `json:"method"`
	Hosts  []string  `json:"hosts"`
	Caduca time.Time `json:"expires"`
}

// Registro de retos y permisos, en memoria y con caducidad.
type Registro struct {
	Audiencia string // la URL publica del servicio: va en `aud` del JWT
	mu        sync.Mutex
	retos     map[string]*Reto
	permisos  map[string]*Permiso
}

func NuevoRegistro(audiencia string) *Registro {
	return &Registro{Audiencia: audiencia, retos: map[string]*Reto{}, permisos: map[string]*Permiso{}}
}

func (g *Registro) Reta(did string) (*Reto, error) {
	if !strings.HasPrefix(did, "did:web:") {
		return nil, errors.New("did:web only")
	}
	r := &Reto{ID: identidad.Aleatorio(9), DID: did, Valor: "tck-" + identidad.Aleatorio(18), Caduca: time.Now().Add(VidaReto)}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.limpia()
	g.retos[r.ID] = r
	return r, nil
}

// Comprueba el reto por firma (si viene jwt) o por servicio en el documento DID.
func (g *Registro) Comprueba(ctx context.Context, res *identidad.Resolutor, id, jwt string) (*Permiso, error) {
	g.mu.Lock()
	r := g.retos[id]
	g.mu.Unlock()
	if r == nil || time.Now().After(r.Caduca) {
		return nil, errors.New("challenge does not exist or has expired")
	}
	// Fresco: el reto se acaba de publicar, y una copia anterior no lo tendria.
	doc, err := res.DocumentoFresco(ctx, r.DID)
	if err != nil {
		return nil, err
	}
	metodo := ""
	if jwt != "" {
		j, err := identidad.Decodifica(jwt)
		if err != nil {
			return nil, err
		}
		aud := false
		for _, a := range j.Audiencia() {
			aud = aud || strings.TrimRight(a, "/") == strings.TrimRight(g.Audiencia, "/")
		}
		switch {
		case j.Cadena("iss") != r.DID || !strings.HasPrefix(j.Kid(), r.DID+"#"):
			return nil, fmt.Errorf("the JWT is not signed by a key of %s", r.DID)
		case j.Cadena("nonce") != r.Valor:
			return nil, errors.New("the `nonce` is not the challenge")
		case !aud:
			return nil, fmt.Errorf("`aud` must be %s", g.Audiencia)
		}
		pub, err := res.ClavePublica(ctx, j.Kid())
		if err != nil {
			return nil, err
		}
		if err := j.Verifica(pub); err != nil {
			return nil, err
		}
		metodo = "signature"
	} else {
		for _, s := range servicios(doc) {
			if s.tipo == TipoServicio && strings.Contains(s.endpoint, r.Valor) {
				metodo = "service"
			}
		}
		if metodo == "" {
			return nil, fmt.Errorf("the document of %s has no %s service with the challenge", r.DID, TipoServicio)
		}
	}
	p := &Permiso{Token: "perm-" + identidad.Aleatorio(24), DID: r.DID, Metodo: metodo, Hosts: hostsDe(r.DID, doc), Caduca: time.Now().Add(VidaPermiso)}
	g.mu.Lock()
	delete(g.retos, id)
	g.permisos[p.Token] = p
	g.mu.Unlock()
	return p, nil
}

// ClaveDestinos es donde Autoriza deja los hosts con prueba de control: el TCK
// proveedor solo empuja un PUSH a esos, porque el destino no viene en el plan
// sino en un mensaje DSP del consumidor.
const ClaveDestinos = "tck.push_destinations"

// Autoriza un plan con los permisos dados (cabecera, separados por comas).
// Sin permisos, solo el nivel protocolo. Con ellos, todas las URLs del plan
// tienen que caer en hosts de los DID autorizados, y los DID de los
// participantes que el plan prueba tienen que ser de esos.
func (g *Registro) Autoriza(p *plan.Plan, tokens string) error {
	g.mu.Lock()
	var ps []*Permiso
	for _, t := range strings.Split(tokens, ",") {
		if pm := g.permisos[strings.TrimSpace(t)]; pm != nil && time.Now().Before(pm.Caduca) {
			ps = append(ps, pm)
		}
	}
	g.mu.Unlock()
	if len(ps) == 0 {
		for _, n := range p.Niveles {
			if n != caso.Protocolo {
				return fmt.Errorf("without proof of DID control only the protocol level is allowed (requested: %v)", p.Niveles)
			}
		}
	}
	dids := map[string]bool{}
	var hosts []string
	for _, pm := range ps {
		dids[pm.DID] = true
		hosts = append(hosts, pm.Hosts...)
	}
	for _, k := range []string{"provider.id", "consumer.id", "participant.did"} {
		if v := p.Config[k]; v != "" && len(ps) > 0 && !dids[v] {
			return fmt.Errorf("`%s` = %s has no proof of control", k, v)
		}
	}
	for _, k := range p.Claves() {
		v := p.Config[k]
		for _, u := range strings.Split(v, ",") {
			u = strings.TrimSpace(u)
			if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
				continue
			}
			pu, err := url.Parse(strings.ReplaceAll(u, "{tp}", "x"))
			if err != nil {
				return fmt.Errorf("`%s`: invalid URL", k)
			}
			if k == "push.url" && len(ps) > 0 && Prefirmada(pu) {
				continue // la firma la puso el dueño del bucket: es su permiso
			}
			if len(ps) == 0 || !Permitido(pu.Hostname(), hosts) {
				if len(ps) == 0 && strings.HasPrefix(k, "provider.dsp") {
					continue // el sondeo anonimo de protocolo
				}
				return fmt.Errorf("`%s` points to %s, which no DID with proof of control declares", k, pu.Hostname())
			}
		}
	}
	// Lo pisa siempre: un plan no puede ampliarse a si mismo los destinos.
	p.Config[ClaveDestinos] = strings.Join(hosts, ",")
	return nil
}

func (g *Registro) limpia() {
	ahora := time.Now()
	for k, r := range g.retos {
		if ahora.After(r.Caduca) {
			delete(g.retos, k)
		}
	}
	for k, p := range g.permisos {
		if ahora.After(p.Caduca) {
			delete(g.permisos, k)
		}
	}
}

type servicio struct{ tipo, endpoint string }

func servicios(doc map[string]any) []servicio {
	var out []servicio
	ss, _ := doc["service"].([]any)
	for _, s := range ss {
		m, _ := s.(map[string]any)
		t, _ := m["type"].(string)
		switch ep := m["serviceEndpoint"].(type) {
		case string:
			out = append(out, servicio{t, ep})
		case map[string]any:
			for _, v := range ep {
				if sv, ok := v.(string); ok {
					out = append(out, servicio{t, sv})
				}
			}
		}
	}
	return out
}

// hostsDe: el host del did:web y los de sus servicios.
func hostsDe(did string, doc map[string]any) []string {
	var out []string
	h := strings.Split(strings.TrimPrefix(did, "did:web:"), ":")[0]
	h, _ = url.PathUnescape(h)
	out = append(out, strings.Split(h, ":")[0])
	for _, s := range servicios(doc) {
		if u, err := url.Parse(s.endpoint); err == nil && u.Hostname() != "" {
			out = append(out, u.Hostname())
		}
	}
	return out
}

// Permitido: el mismo host, o un subdominio del dominio registrable de alguno
// (aproximado como las dos ultimas etiquetas; un host sin puntos solo vale tal cual).
func Permitido(host string, hosts []string) bool {
	for _, h := range hosts {
		if host == h {
			return true
		}
		if base := dominio(h); base != "" && (host == base || strings.HasSuffix(host, "."+base)) {
			return true
		}
	}
	return false
}

func dominio(h string) string {
	partes := strings.Split(h, ".")
	if len(partes) < 2 || net(h) {
		return ""
	}
	return strings.Join(partes[len(partes)-2:], ".")
}

func net(h string) bool { // una IP no tiene dominio registrable
	for _, c := range h {
		if (c < '0' || c > '9') && c != '.' && c != ':' {
			return false
		}
	}
	return true
}

// Prefirmada: una URL de un almacenamiento de objetos conocido que lleva su
// firma en la query. Solo la puede fabricar el dueño del bucket, asi que es un
// permiso suyo para escribir ahi, aunque el host no sea de ningun DID.
func Prefirmada(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	var conocido bool
	for _, suf := range []string{".amazonaws.com", "storage.googleapis.com", ".blob.core.windows.net",
		".r2.cloudflarestorage.com", ".digitaloceanspaces.com"} {
		conocido = conocido || h == strings.TrimPrefix(suf, ".") || strings.HasSuffix(h, suf)
	}
	q := u.Query()
	firmada := q.Get("X-Amz-Signature") != "" || q.Get("X-Goog-Signature") != "" || q.Get("sig") != "" || q.Get("Signature") != ""
	return conocido && firmada && u.Scheme == "https"
}
