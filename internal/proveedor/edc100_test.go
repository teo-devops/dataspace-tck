// SPDX-License-Identifier: Apache-2.0

package proveedor

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

// EDC 1.0.0 contesta 503 a un mensaje que llega antes que el acuse del
// anterior (#6248): el TCK reintenta, con un token nuevo cada vez.
func TestEnviaReintentaUn503ConTokenNuevo(t *testing.T) {
	red.Configura(true)
	defer red.Configura(false)
	defer func(n int, d time.Duration) { reintentos503, espera503 = n, d }(reintentos503, espera503)
	espera503 = time.Millisecond

	var mu sync.Mutex
	var tokens []string
	consumidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		tokens = append(tokens, r.Header.Get("Authorization"))
		if len(tokens) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer consumidor.Close()

	p, err := identidad.Nuevo("http://tck.example")
	if err != nil {
		t.Fatal(err)
	}
	pv := Nuevo(p, identidad.Exigencias{}, []string{"HttpData-PULL"}, 1, "")
	if err := pv.envia("did:web:consumidor", consumidor.URL+"/negotiations/c1/agreement", "ContractAgreementMessage", map[string]any{}); err != nil {
		t.Fatalf("tras dos 503 y un 200: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(tokens) != 3 || tokens[0] == tokens[1] || tokens[1] == tokens[2] {
		t.Fatalf("esperaba 3 intentos con tokens distintos, vi %d", len(tokens))
	}
	ev := pv.Eventos()
	if ultimo := ev[len(ev)-1]; ultimo.Error != "" || !strings.HasSuffix(ultimo.Detalle, "-> 503 -> 503 -> 200") {
		t.Fatalf("evento: %+v", ultimo)
	}
}

// Un 503 que no se acaba es un fallo, con su numero de intentos acotado.
func TestEnviaNoReintentaSinFin(t *testing.T) {
	red.Configura(true)
	defer red.Configura(false)
	defer func(n int, d time.Duration) { reintentos503, espera503 = n, d }(reintentos503, espera503)
	reintentos503, espera503 = 2, time.Millisecond

	var n int
	var mu sync.Mutex
	consumidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer consumidor.Close()

	p, _ := identidad.Nuevo("http://tck.example")
	pv := Nuevo(p, identidad.Exigencias{}, nil, 1, "")
	err := pv.envia("did:web:consumidor", consumidor.URL+"/x", "X", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "answered 503") {
		t.Fatalf("error: %v", err)
	}
	if n != 3 {
		t.Fatalf("intentos: %d, esperaba 3", n)
	}
}

// Un completion prematuro: 409 hasta RC9, 400 o 503 en 1.0.0.
func TestPrematuro(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("the consumer answered 409: x"), true},
		{errors.New("the consumer answered 400: x"), true},
		{errors.New("the consumer answered 503: x"), true},
		{errors.New("the consumer answered 401: x"), false},
		{errors.New("dial tcp: refused"), false},
	} {
		if got := prematuro(c.err); got != c.want {
			t.Errorf("%v: %v", c.err, got)
		}
	}
}
