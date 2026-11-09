// SPDX-License-Identifier: Apache-2.0

// Package plan lee lo que quien prueba declara: que conectores, donde, con que
// credenciales, y que casos quiere correr.
//
// El plan es JSON y se aplana a claves con punto (`provider.dsp`,
// `consumer.headers.X-Api-Key`), igual que las propiedades `dataspacetck.*`
// de los TCK de upstream: un caso pide una clave y, si falta, se omite diciendo
// cual. No hay esquema que mantener aparte de los propios casos.
package plan

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/teo-devops/dataspace-tck/internal/caso"
)

// Plan es la entrada de una ejecucion. Nada de el se guarda al terminar.
type Plan struct {
	Nombre   string
	Niveles  []caso.Nivel
	Casos    []string // patrones de ID (`INT:*`, `PRO:01-01`); vacio = todos los de los niveles
	Config   map[string]string
	Secretos []string
}

// Lee un plan. Limita el tamaño: en el servidor llega de fuera.
var variable = regexp.MustCompile(`\$\{TCK_[A-Z0-9_]+\}`)

// Expande sustituye ${TCK_*} por el entorno, para no dejar credenciales en un plan
// del disco. Falta una variable: error, no una cabecera vacia que acabaria en un
// 401 sin explicacion. Solo lo llama la CLI: en `serve` el plan lo escribe un
// desconocido, y expandirlo le dejaria leer el entorno del servidor.
func Expande(crudo []byte) ([]byte, error) {
	var faltan []string
	out := variable.ReplaceAllFunc(crudo, func(m []byte) []byte {
		nombre := string(m[2 : len(m)-1])
		valor, ok := os.LookupEnv(nombre)
		if !ok {
			faltan = append(faltan, nombre)
			return m
		}
		// El valor va dentro de una cadena JSON: comillas y barras escapadas.
		cifrado, _ := json.Marshal(valor)
		return cifrado[1 : len(cifrado)-1]
	})
	if len(faltan) > 0 {
		return nil, fmt.Errorf("the plan uses undefined variables: %s", strings.Join(faltan, ", "))
	}
	return out, nil
}

func Lee(r io.Reader) (*Plan, error) {
	var crudo map[string]any
	dec := json.NewDecoder(io.LimitReader(r, 256<<10))
	dec.UseNumber()
	if err := dec.Decode(&crudo); err != nil {
		return nil, fmt.Errorf("the plan is not valid JSON: %w", err)
	}
	p := &Plan{Config: map[string]string{}}
	for _, viejo := range [][2]string{{"nombre", "name"}, {"niveles", "levels"}, {"casos", "cases"}} {
		if v, ok := crudo[viejo[0]]; ok {
			if _, ya := crudo[viejo[1]]; !ya {
				crudo[viejo[1]] = v
			}
			delete(crudo, viejo[0])
		}
	}
	if n, ok := crudo["name"].(string); ok {
		p.Nombre = n
	}
	for _, n := range lista(crudo["levels"]) {
		p.Niveles = append(p.Niveles, caso.Nivel(normalizaNivel(n)))
	}
	if len(p.Niveles) == 0 {
		p.Niveles = caso.Niveles
	}
	p.Casos = lista(crudo["cases"])
	delete(crudo, "name")
	delete(crudo, "levels")
	delete(crudo, "cases")
	plana := map[string]string{}
	aplana("", crudo, plana)
	// Primero las claves que ya estan en ingles: si el plan trae las dos, ganan.
	for k, v := range plana {
		if Normaliza(k) == k {
			p.Config[k] = v
		}
	}
	for k, v := range plana {
		if n := Normaliza(k); n != k {
			if _, ya := p.Config[n]; !ya {
				p.Config[n] = v
			}
		}
	}
	// Una URL que no se puede ni leer es un plan mal escrito, no un conector que
	// falla: se rechaza aqui, antes de ejecutar nada, diciendo cual es.
	for _, k := range p.Claves() {
		v := p.Config[k]
		if strings.Contains(v, "://") {
			if _, err := url.Parse(strings.ReplaceAll(v, "{tp}", "x")); err != nil || !strings.HasPrefix(v, "http") {
				return nil, fmt.Errorf("`%s` is not a valid URL: %q", k, v)
			}
		}
	}
	// Valores que tambien cambiaron de idioma.
	for _, k := range []string{"push.destination", "push.path"} {
		switch p.Config[k] {
		case "conector":
			p.Config[k] = "connector"
		case "propio":
			p.Config[k] = "own"
		}
	}
	for k, v := range p.Config {
		if EsSecreta(k) {
			p.Secretos = append(p.Secretos, v)
		}
	}
	return p, nil
}

// EsSecreta: cabeceras de autenticacion, tokens, claves. Su valor no aparece en
// la evidencia ni en el plan que devuelve el servidor.
func EsSecreta(clave string) bool {
	k := strings.ToLower(clave)
	// push.url: una URL prefirmada (S3, SAS de Azure) lleva la credencial en la query.
	for _, s := range []string{"headers.", "cabeceras.", "token", "secret", "password", "clave", "apikey", "api-key", "push.url"} {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

// Redactado devuelve la configuracion con los secretos tapados, para mostrarla.
func (p *Plan) Redactado() map[string]string {
	out := make(map[string]string, len(p.Config))
	// Valores que tambien cambiaron de idioma.
	for _, k := range []string{"push.destination", "push.path"} {
		switch p.Config[k] {
		case "conector":
			p.Config[k] = "connector"
		case "propio":
			p.Config[k] = "own"
		}
	}
	for k, v := range p.Config {
		if EsSecreta(k) {
			v = "«redacted»"
		}
		out[k] = v
	}
	return out
}

// Claves en orden, para listados estables.
func (p *Plan) Claves() []string {
	ks := make([]string, 0, len(p.Config))
	for k := range p.Config {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Selecciona los casos del registro que entran en este plan.
func (p *Plan) Selecciona(todos []caso.Caso) []caso.Caso {
	var out []caso.Caso
	for _, c := range todos {
		if !contiene(p.Niveles, c.Nivel) {
			continue
		}
		if len(p.Casos) > 0 && !algunoCasa(p.Casos, c.ID) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func aplana(prefijo string, v any, out map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, sub := range x {
			clave := k
			if prefijo != "" {
				clave = prefijo + "." + k
			}
			aplana(clave, sub, out)
		}
	case []any:
		partes := make([]string, 0, len(x))
		for _, e := range x {
			partes = append(partes, strings.TrimSpace(fmt.Sprint(e)))
		}
		out[prefijo] = strings.Join(partes, ",")
	case nil:
	default:
		// Sin espacios alrededor: un valor copiado de una tabla o un chat los
		// trae, y una URL con un espacio delante ya no es una URL.
		out[prefijo] = strings.TrimSpace(fmt.Sprint(x))
	}
}

func lista(v any) []string {
	xs, _ := v.([]any)
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		if s, ok := x.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func contiene(ns []caso.Nivel, n caso.Nivel) bool {
	for _, x := range ns {
		if x == n {
			return true
		}
	}
	return false
}

func algunoCasa(patrones []string, id string) bool {
	for _, p := range patrones {
		if ok, _ := path.Match(p, id); ok || p == id {
			return true
		}
	}
	return false
}
