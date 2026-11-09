// SPDX-License-Identifier: Apache-2.0

// Package caso define que es un caso de prueba y que deja al ejecutarse.
//
// Un caso se identifica como en los TCK de eclipse-dataspacetck —GRUPO:NN-NN—
// para que un informe se pueda leer junto a uno de upstream. Los grupos son
// propios (PRO, INT, DAT…) y no reutilizan los de upstream (MET, CAT, CN, TP):
// un mismo identificador no puede significar dos pruebas distintas.
package caso

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Nivel es el escalon del TCK al que pertenece un caso.
type Nivel string

const (
	Protocolo   Nivel = "protocol"  // el conector habla DSP como dice la especificacion
	Identidad   Nivel = "identity"  // el TCK obtiene identidad en el dataspace (DCP)
	Contraparte Nivel = "consumer"  // el TCK, con esa identidad, es el consumidor del proveedor
	Proveedor   Nivel = "provider"  // el TCK, con esa identidad, es el proveedor del consumidor
	Interop     Nivel = "interop"   // dos conectores completan catalogo, negociacion y transferencia
	Integridad  Nivel = "integrity" // el dato llega entero, y solo a quien debe
)

// Estado del resultado de un caso.
type Estado string

const (
	Pasa     Estado = "pass"
	Falla    Estado = "fail"
	Omitido  Estado = "skipped" // falta configuracion o depende de un caso que fallo
	ErrorTCK Estado = "error"   // el TCK no pudo ejecutar la prueba: no dice nada del conector
)

// Caso es una prueba. Ejecutar no debe guardar nada fuera de Contexto: el TCK
// no persiste datos de quien lo usa (docs/principios.md).
type Caso struct {
	ID          string // GRUPO:NN-NN
	Nivel       Nivel
	Titulo      string
	Referencia  string   // seccion de la especificacion o comportamiento que comprueba
	Obligatorio bool     // obligatorio para superar su nivel
	Depende     []string // IDs que tienen que pasar antes; si no, se omite
	Ejecutar    func(ctx context.Context, c *Contexto) error
}

// ErrSinRespuesta: no se llego al conector (conexion rechazada, DNS, timeout).
// No dice nada de si cumple, asi que el resultado es «error», no «falla».
var ErrSinRespuesta = errors.New("no response from target")

// Omitir es el error con el que un caso dice que no aplica.
type Omitir struct{ Motivo string }

func (o Omitir) Error() string { return o.Motivo }

// Contexto lleva lo que un caso necesita y lo que deja para los siguientes.
// Vive lo que dura una ejecucion y luego se descarta entero.
type Contexto struct {
	Config     map[string]string // del plan, ya validado
	Compartido map[string]string // lo que un caso deja a otro (ids de negociacion, acuerdo…)
	Objetos    map[string]any    // lo que no es texto: la identidad del TCK, su cliente DSP
	evidencia  []Evidencia
	secretos   []string
	cierres    []func()
	// Avisa, si no es nil, recibe en el momento las anotaciones «guiado»: son
	// instrucciones para la persona, y llegan tarde si esperan al resultado.
	Avisa func(Evidencia)
	// Recibido, si un caso lo pone, viaja en su resultado: lo que llego a un
	// destino PUSH, para que la web lo enseñe.
	Recibido *Recibido
}

// Recibido describe el dato de una transferencia PUSH en su destino.
type Recibido struct {
	Destino   string   `json:"destination"`        // sin query: la de una URL prefirmada es la credencial
	Modo      string   `json:"mode"`               // tck | conector | propio
	Metodo    string   `json:"method"`             // POST o PUT
	Estado    int      `json:"status,omitempty"`   // HTTP con el que respondio el destino
	Bytes     int64    `json:"bytes"`              // llegados (tck) o aceptados (los demas)
	Esperados int64    `json:"expected"`           // los que el TCK envio
	SHA256    string   `json:"sha256"`             // la del dato del TCK
	Llegado   string   `json:"arrived,omitempty"`  // sha256 de lo que llego, si el TCK lo ve (tck)
	Cabeceras []string `json:"headers,omitempty"`  // nombres, sin valores
	Muestra   string   `json:"sample,omitempty"`   // el principio de lo que llego (tck)
	Descarga  string   `json:"download,omitempty"` // ruta que regenera el dato entero
	Nota      string   `json:"note,omitempty"`
}

// AlCerrar registra algo que deshacer al terminar la ejecucion (dar de baja la
// identidad del TCK). Se ejecuta en orden inverso.
func (c *Contexto) AlCerrar(f func()) { c.cierres = append(c.cierres, f) }

// Cierra deshace todo lo registrado. Lo llama el motor, pase lo que pase.
func (c *Contexto) Cierra() {
	for i := len(c.cierres) - 1; i >= 0; i-- {
		c.cierres[i]()
	}
	c.cierres = nil
}

// Evidencia es lo que se observo: una peticion y su respuesta, ya redactadas.
type Evidencia struct {
	Paso    string `json:"step"`
	Detalle string `json:"detail"`
}

// NuevoContexto recibe tambien los valores secretos del plan (claves de API,
// tokens): no salen nunca en la evidencia, por mucho que un caso los imprima.
func NuevoContexto(config map[string]string, secretos []string) *Contexto {
	return &Contexto{Config: config, Compartido: map[string]string{}, Objetos: map[string]any{}, secretos: secretos}
}

// Secreto da de alta un valor que aparece durante la ejecucion (un token de
// acceso de un EDR) para que tampoco salga en la evidencia.
func (c *Contexto) Secreto(v string) {
	if len(v) >= 6 {
		c.secretos = append(c.secretos, v)
	}
}

// tapa quita de un texto los JWT y los secretos conocidos.
func (c *Contexto) tapa(d string) string {
	d = jwt.ReplaceAllString(d, "«jwt redacted»")
	for _, s := range c.secretos {
		if s != "" {
			d = strings.ReplaceAll(d, s, "«redacted»")
		}
	}
	return d
}

// Un JWT se tapa siempre, se haya dado de alta o no: la respuesta que trae un
// token (un EDR) se anota antes de que nadie sepa que lo trae.
// Sin exigir las tres partes: la evidencia se recorta antes de llegar aqui, y un
// token cortado sigue siendo un token.
var jwt = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{4,}(?:\.[A-Za-z0-9_-]*){0,2}`)

func (c *Contexto) Anota(paso, formato string, args ...any) {
	d := c.tapa(fmt.Sprintf(formato, args...))
	if len(d) > 2000 {
		d = d[:2000] + " …(truncated)"
	}
	c.evidencia = append(c.evidencia, Evidencia{Paso: paso, Detalle: d})
	if paso == Guiado && c.Avisa != nil {
		c.Avisa(Evidencia{Paso: paso, Detalle: d})
	}
}

// Aviso es lo que pasa durante un caso, antes de su resultado: que empieza, o
// que espera a que la persona haga algo desde su conector.
type Aviso struct {
	Caso    string `json:"case"`
	Tipo    string `json:"type"` // start | guided
	Titulo  string `json:"title,omitempty"`
	Detalle string `json:"detail,omitempty"`
}

// TomaEvidencia devuelve lo anotado y vacia el registro para el caso siguiente.
func (c *Contexto) TomaEvidencia() []Evidencia {
	e := c.evidencia
	c.evidencia = nil
	return e
}

// Resultado de ejecutar un caso.
type Resultado struct {
	ID         string        `json:"id"`
	Nivel      Nivel         `json:"level"`
	Titulo     string        `json:"title"`
	Referencia string        `json:"reference"`
	Estado     Estado        `json:"status"`
	Mensaje    string        `json:"message,omitempty"`
	Duracion   time.Duration `json:"duration_ns"`
	Evidencia  []Evidencia   `json:"evidence,omitempty"`
	Recibido   *Recibido     `json:"received,omitempty"`
}

var registro = map[string]Caso{}

// Registra da de alta un caso. Un ID repetido es un error de programacion.
func Registra(cs ...Caso) {
	for _, c := range cs {
		if _, ya := registro[c.ID]; ya {
			panic("duplicate case: " + c.ID)
		}
		registro[c.ID] = c
	}
}

// Guiado es el paso de una anotacion que es una instruccion para la persona:
// llega en el momento por Avisa. Empieza es el tipo de aviso al arrancar un caso.
const (
	Guiado  = "guided"
	Empieza = "start"
)

// Niveles en el orden en que se ejecutan: no tiene sentido mover datos con un
// conector que no habla el protocolo.
var Niveles = []Nivel{Protocolo, Identidad, Contraparte, Proveedor, Interop, Integridad}

func orden(n Nivel) int {
	for i, x := range Niveles {
		if x == n {
			return i
		}
	}
	return len(Niveles)
}

// Todos devuelve los casos en orden de ejecucion: por nivel, y dentro de el por ID.
func Todos() []Caso {
	out := make([]Caso, 0, len(registro))
	for _, c := range registro {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if orden(out[i].Nivel) != orden(out[j].Nivel) {
			return orden(out[i].Nivel) < orden(out[j].Nivel)
		}
		return out[i].ID < out[j].ID
	})
	return out
}
