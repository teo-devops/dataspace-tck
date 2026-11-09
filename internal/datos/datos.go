// SPDX-License-Identifier: Apache-2.0

// Package datos genera y verifica el dato de prueba SIN guardarlo.
//
// Es la pieza que permite probar transferencias reales cumpliendo el principio
// de no retener datos (docs/principios.md):
//
//   - Sintetico produce un flujo determinista a partir de una semilla. El TCK
//     puede servirlo como origen de un asset y saber de antemano su SHA-256,
//     sin haberlo escrito nunca en disco.
//   - Verifica consume un flujo calculando tamaño y SHA-256 al vuelo, y lo tira.
//     Del dato solo queda su huella.
package datos

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"
)

// Maximo que el TCK acepta generar o verificar en una sola prueba.
const Maximo = int64(1 << 30)

// Sintetico es un io.Reader de n bytes derivados de la semilla: lineas JSON
// (NDJSON), una por registro, sacadas de SHA-256(semilla || i). Legible para
// quien lo reciba, determinista, sin estado mas alla del contador y barato de
// recalcular en cualquier lado: por eso el TCK puede regenerar lo que entrego
// en vez de guardarlo. La ultima linea se corta si n no cae en un final.
type Sintetico struct {
	semilla []byte
	quedan  int64
	bloque  uint64
	buf     []byte
}

// TipoSintetico es el Content-Type del flujo sintetico.
const TipoSintetico = "application/x-ndjson"

func NuevoSintetico(semilla string, n int64) (*Sintetico, error) {
	if n < 0 || n > Maximo {
		return nil, errors.New("size out of range (0..1 GiB)")
	}
	return &Sintetico{semilla: []byte(semilla), quedan: n}, nil
}

// registro i del flujo: un sensor, una medida y la huella que lo ata a la semilla.
func (s *Sintetico) registro() []byte {
	var ctr [8]byte
	binary.BigEndian.PutUint64(ctr[:], s.bloque)
	h := sha256.Sum256(append(append([]byte{}, s.semilla...), ctr[:]...))
	medida := float64(binary.BigEndian.Uint16(h[1:3])) / 100
	return fmt.Appendf(nil, `{"record":%d,"source":"dataspace-tck","sensor":"sensor-%02d","value":%.2f,"hash":"%x"}`+"\n",
		s.bloque+1, h[0]%16, medida, h[3:11])
}

func (s *Sintetico) Read(p []byte) (int, error) {
	if s.quedan == 0 {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && s.quedan > 0 {
		if len(s.buf) == 0 {
			s.buf = s.registro()
			s.bloque++
		}
		k := copy(p[n:], s.buf)
		if int64(k) > s.quedan {
			k = int(s.quedan)
		}
		s.buf = s.buf[k:]
		s.quedan -= int64(k)
		n += k
	}
	return n, nil
}

// Huella de un flujo sintetico, sin materializarlo.
func HuellaSintetico(semilla string, n int64) (string, error) {
	s, err := NuevoSintetico(semilla, n)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(h, s); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Resultado de verificar un flujo: lo unico que sobrevive del dato.
type Resultado struct {
	Bytes    int64  `json:"bytes"`
	SHA256   string `json:"sha256"`
	Contiene bool   `json:"contiene,omitempty"` // si se pidio buscar un texto en el inicio
}

// Verifica lee r hasta el final (o hasta Maximo), calcula la huella y busca
// `contiene` en los primeros 64 KiB. Nada se conserva salvo el Resultado.
func Verifica(r io.Reader, contiene string) (Resultado, error) {
	var h hash.Hash = sha256.New()
	var inicio strings.Builder
	w := io.MultiWriter(h, &primeros{b: &inicio, quedan: 64 << 10})
	n, err := io.Copy(w, io.LimitReader(r, Maximo+1))
	if err != nil {
		return Resultado{}, err
	}
	if n > Maximo {
		return Resultado{}, errors.New("the stream exceeds 1 GiB: the TCK verifies no further")
	}
	res := Resultado{Bytes: n, SHA256: hex.EncodeToString(h.Sum(nil))}
	if contiene != "" {
		res.Contiene = strings.Contains(inicio.String(), contiene)
	}
	return res, nil
}

type primeros struct {
	b      *strings.Builder
	quedan int
}

func (p *primeros) Write(x []byte) (int, error) {
	if p.quedan > 0 {
		k := len(x)
		if k > p.quedan {
			k = p.quedan
		}
		p.b.Write(x[:k])
		p.quedan -= k
	}
	return len(x), nil
}
