// SPDX-License-Identifier: Apache-2.0

// Package sumidero es el destino de un PUSH servido por el TCK: el TCK como
// consumidor recibe ahi el dato del proveedor bajo prueba, y el TCK como
// proveedor puede emular ahi el sumidero del consumidor.
package sumidero

import (
	"bytes"
	"crypto/subtle"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/datos"
)

// Sumidero es el destino de un PUSH: la direccion a la que el plano de datos
// del proveedor envia el dato. Uno por transferencia, servido bajo la identidad
// efimera del TCK.
//
// No guarda el dato: lo verifica mientras pasa (bytes, SHA-256, el texto
// esperado) y solo se queda con eso, igual que la descarga de un PULL.
// Solo acepta a quien trae su token, y nada despues de cerrarse.
type Sumidero struct {
	ID       string
	token    string
	contiene string
	muestra  int // bytes del principio que se conservan; 0 = ninguno

	mu       sync.Mutex
	llegadas []Llegada
	cerrado  bool
}

// Llegada es lo que queda de un envio al sumidero.
type Llegada struct {
	Hora      time.Time
	Metodo    string
	Cabeceras []string // solo los nombres: lo que el proveedor mando, sin valores
	Resultado datos.Resultado
	Error     string
	Muestra   []byte // el principio del cuerpo, solo si el sumidero se creo con muestra
}

// Nuevo crea un sumidero que solo acepta `Authorization: Bearer <token>`.
func Nuevo(id, token, contiene string) *Sumidero {
	return &Sumidero{ID: id, token: token, contiene: contiene}
}

// ConMuestra conserva los primeros n bytes de cada llegada, para enseñarlos.
// Solo para dato que el propio TCK genero (el sintetico): el dato de un
// tercero no se retiene, ni un trozo.
func (s *Sumidero) ConMuestra(n int) *Sumidero {
	s.muestra = n
	return s
}

// Llegadas devuelve lo recibido hasta ahora.
func (s *Sumidero) Llegadas() []Llegada {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Llegada(nil), s.llegadas...)
}

// Cierra el sumidero: lo que llegue despues se rechaza con 410 y se anota,
// porque un proveedor que sigue enviando tras terminar es un hallazgo.
func (s *Sumidero) Cierra() {
	s.mu.Lock()
	s.cerrado = true
	s.mu.Unlock()
}

func (s *Sumidero) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		http.Error(w, "POST or PUT only", http.StatusMethodNotAllowed)
		return
	}
	l := Llegada{Hora: time.Now(), Metodo: r.Method}
	for k := range r.Header {
		l.Cabeceras = append(l.Cabeceras, k)
	}
	sort.Strings(l.Cabeceras)
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) != 1 {
		l.Error = "without the destination token"
		s.anota(l)
		http.Error(w, "token", http.StatusUnauthorized)
		return
	}
	s.mu.Lock()
	cerrado := s.cerrado
	s.mu.Unlock()
	if cerrado {
		l.Error = "arrived after the transfer was terminated"
		s.anota(l)
		http.Error(w, "transfer terminated", http.StatusGone)
		return
	}
	var cuerpo io.Reader = r.Body
	var m bytes.Buffer
	if s.muestra > 0 {
		cuerpo = io.TeeReader(r.Body, &tope{&m, s.muestra})
	}
	res, err := datos.Verifica(cuerpo, s.contiene)
	l.Resultado = res
	if m.Len() > 0 {
		l.Muestra = m.Bytes()
	}
	if err != nil {
		l.Error = err.Error()
		s.anota(l)
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	s.anota(l)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Sumidero) anota(l Llegada) {
	s.mu.Lock()
	s.llegadas = append(s.llegadas, l)
	s.mu.Unlock()
}

// tope escribe en b hasta n bytes y descarta el resto sin fallar.
type tope struct {
	b *bytes.Buffer
	n int
}

func (t *tope) Write(p []byte) (int, error) {
	if q := t.n - t.b.Len(); q > 0 {
		if len(p) < q {
			q = len(p)
		}
		t.b.Write(p[:q])
	}
	return len(p), nil
}
