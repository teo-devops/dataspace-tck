// SPDX-License-Identifier: Apache-2.0

package proveedor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/datos"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

func TestDestinoPush(t *testing.T) {
	pv := &Proveedor{PermiteDestino: func(h string) bool { return h == "sink.empresa.example" }}
	prop := func(n, v string) map[string]any { return map[string]any{"name": n, "value": v} }

	d, origen, auth, motivo := pv.destinoDe(map[string]any{"endpoint": "https://sink.empresa.example/in",
		"endpointProperties": []any{prop("access_token", "t0k")}}, true)
	if motivo != "" || d != "https://sink.empresa.example/in" || !strings.Contains(origen, "DSP") || auth.Get("Authorization") != "Bearer t0k" {
		t.Fatalf("endpoint DSP: %q %q %v %q", d, origen, auth, motivo)
	}
	d, origen, _, motivo = pv.destinoDe(map[string]any{"endpointProperties": []any{prop(EDCEndpoint, "http://sink.empresa.example/x")}}, true)
	if motivo != "" || d != "http://sink.empresa.example/x" || !strings.Contains(origen, "EDC") {
		t.Fatalf("solo la propiedad de EDC: %q %q %q", d, origen, motivo)
	}
	for nombre, da := range map[string]any{
		"sin dataAddress": nil,
		"sin endpoint":    map[string]any{},
		"no http":         map[string]any{"endpoint": "file:///etc/passwd"},
		"host ajeno":      map[string]any{"endpoint": "http://victima.example/"},
	} {
		if _, _, _, m := pv.destinoDe(da, true); m == "" {
			t.Errorf("%s: aceptado", nombre)
		}
	}
}

// El ciclo PUSH contra un consumidor de mentira: start sin dataAddress, el
// dato entero en el destino con su cabecera, y completion al final.
func TestPushDeExtremoAExtremo(t *testing.T) {
	red.Configura(true)
	defer red.Configura(false)
	var mu sync.Mutex
	var mensajes []string
	var recibido []byte
	var cabecera string
	consumidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/sink" {
			recibido, cabecera = b, r.Header.Get("Authorization")
		} else {
			mensajes = append(mensajes, r.URL.Path)
			if strings.HasSuffix(r.URL.Path, "/start") && strings.Contains(string(b), "dataAddress") {
				t.Errorf("el start de un PUSH no lleva dataAddress: %s", b)
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer consumidor.Close()

	p, err := identidad.Nuevo("http://tck.example")
	if err != nil {
		t.Fatal(err)
	}
	pv := Nuevo(p, identidad.Exigencias{}, []string{"HttpData-PUSH"}, 70_000, "")
	tp := &transferencia{ppid: PrefijoPid + "x", cpid: "c1", consumidor: "did:web:consumidor", callback: consumidor.URL,
		formato: "HttpData-PUSH", estado: "REQUESTED", destino: consumidor.URL + "/sink", metodo: http.MethodPost, modo: PushConector,
		auth: http.Header{"Authorization": {"Bearer secreto"}}}
	pv.tps[tp.ppid] = tp
	go pv.arrancaPush(tp)

	e, ok := pv.EsperaEstado(context.Background(), "did:web:consumidor", 10*time.Second, func(e Estado) bool {
		return len(e.Transferencias) == 1 && e.Transferencias[0].Estado == "COMPLETED"
	})
	if !ok {
		t.Fatalf("no llego a COMPLETED: %+v %v", e.Transferencias, pv.Eventos())
	}
	huella, _ := datos.HuellaSintetico(tp.ppid, 70_000)
	s := sha256.Sum256(recibido)
	mu.Lock()
	defer mu.Unlock()
	if len(recibido) != 70_000 || hex.EncodeToString(s[:]) != huella || cabecera != "Bearer secreto" {
		t.Fatalf("destino: %d bytes, huella ok=%v, cabecera %q", len(recibido), hex.EncodeToString(s[:]) == huella, cabecera)
	}
	if strings.Join(mensajes, " ") != "/transfers/c1/start /transfers/c1/completion" {
		t.Fatalf("mensajes DSP: %v", mensajes)
	}
	if !e.Transferencias[0].Completo || e.Transferencias[0].Servidos != 70_000 {
		t.Fatalf("estado: %+v", e.Transferencias[0])
	}
}

// Modo tck: el TCK emula el sumidero del consumidor, el dato llega por HTTP a
// su propio sumidero y se ve lo que llego, con su muestra.
func TestPushAlSumideroDelTCK(t *testing.T) {
	red.Configura(true)
	defer red.Configura(false)
	var pv *Proveedor
	var p *identidad.Participante
	tck := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base, _ := url.Parse(p.Base) // como el servidor: /tck/<id>/<resto> va al participante
		p.Sirve(w, r, strings.TrimPrefix(r.URL.Path, base.Path+"/"))
	}))
	defer tck.Close()
	consumidor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer consumidor.Close()
	var err error
	if p, err = identidad.Nuevo(tck.URL); err != nil {
		t.Fatal(err)
	}
	pv = Nuevo(p, identidad.Exigencias{}, []string{"HttpData-PUSH"}, 5_000, "")
	pv.Push = DestinoPush{Modo: PushTCK}
	tp := &transferencia{ppid: PrefijoPid + "s", cpid: "c2", consumidor: "did:web:c", callback: consumidor.URL,
		formato: "HttpData-PUSH", estado: "REQUESTED", declarado: "http://consumer-sink:8080/sink"}
	pv.eligeDestino(tp, nil)
	pv.tps[tp.ppid] = tp
	if !strings.HasPrefix(tp.destino, p.Base+"/sink/") || tp.auth.Get("Authorization") == "" {
		t.Fatalf("destino %q auth %v", tp.destino, tp.auth)
	}
	go pv.arrancaPush(tp)
	if _, ok := pv.EsperaEstado(context.Background(), "did:web:c", 10*time.Second, func(e Estado) bool {
		return len(e.Transferencias) == 1 && e.Transferencias[0].Estado == "COMPLETED"
	}); !ok {
		t.Fatalf("no llego a COMPLETED: %v", pv.Eventos())
	}
	ls := tp.sumidero.Llegadas()
	huella, _ := datos.HuellaSintetico(tp.ppid, 5_000)
	if len(ls) != 1 || ls[0].Resultado.Bytes != 5_000 || ls[0].Resultado.SHA256 != huella {
		t.Fatalf("llegadas: %+v", ls)
	}
	if m := string(ls[0].Muestra); len(m) != MuestraSumidero || !strings.HasPrefix(m, `{"record":1,"source":"dataspace-tck"`) {
		t.Fatalf("muestra (%d): %.80q", len(m), m)
	}
}

func TestSinQueryTapaLaFirma(t *testing.T) {
	if g := SinQuery("https://b.s3.amazonaws.com/k?X-Amz-Signature=abc"); g != "https://b.s3.amazonaws.com/k?…" {
		t.Fatal(g)
	}
}

// consumidorDePrueba cuenta lo que le llega al sumidero y los mensajes DSP.
type consumidorDePrueba struct {
	mu       sync.Mutex
	bytes    int
	mensajes []string
	alStart  func()
	alDato   func()
}

func (c *consumidorDePrueba) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/sink" {
		if c.alDato != nil {
			c.alDato()
		}
		n, _ := io.Copy(io.Discard, r.Body)
		c.mu.Lock()
		c.bytes += int(n)
		c.mu.Unlock()
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = io.Copy(io.Discard, r.Body)
	c.mu.Lock()
	c.mensajes = append(c.mensajes, r.URL.Path)
	c.mu.Unlock()
	w.WriteHeader(http.StatusOK)
	if strings.HasSuffix(r.URL.Path, "/start") && c.alStart != nil {
		go c.alStart()
	}
}

func proveedorDePrueba(t *testing.T, c *consumidorDePrueba, bytes int64) (*Proveedor, *transferencia) {
	t.Helper()
	red.Configura(true)
	t.Cleanup(func() { red.Configura(false) })
	srv := httptest.NewServer(c)
	t.Cleanup(srv.Close)
	p, err := identidad.Nuevo("http://tck.example")
	if err != nil {
		t.Fatal(err)
	}
	pv := Nuevo(p, identidad.Exigencias{}, []string{"HttpData-PUSH"}, bytes, "")
	tp := &transferencia{ppid: PrefijoPid + "x", cpid: "c1", consumidor: "did:web:consumidor", callback: srv.URL,
		formato: "HttpData-PUSH", estado: "REQUESTED", destino: srv.URL + "/sink", metodo: http.MethodPost, modo: PushConector}
	pv.tps[tp.ppid] = tp
	return pv, tp
}

func terminaComoConsumidor(pv *Proveedor, tp *transferencia) int {
	w := httptest.NewRecorder()
	pv.cambiaTransferencia(w, &identidad.Verificacion{DID: tp.consumidor}, tp.ppid, "termination")
	return w.Code
}

func esperaEnvio(t *testing.T, pv *Proveedor) Estado {
	t.Helper()
	e, ok := pv.EsperaEstado(context.Background(), "did:web:consumidor", 15*time.Second, func(e Estado) bool {
		return len(e.Transferencias) == 1 && e.Transferencias[0].Enviado
	})
	if !ok {
		t.Fatalf("el envio no termino: %+v %v", e.Transferencias, pv.Eventos())
	}
	return e
}

// El consumidor termina tras el start, como hace EDC cuando su plano de datos lo
// rechaza: el dato no sale, y no se le contesta con otro cierre.
func TestPushNoSaleSiElConsumidorTerminaTrasElStart(t *testing.T) {
	c := &consumidorDePrueba{}
	pv, tp := proveedorDePrueba(t, c, 70_000)
	c.alStart = func() {
		time.Sleep(100 * time.Millisecond)
		terminaComoConsumidor(pv, tp)
	}
	go pv.arrancaPush(tp)

	e := esperaEnvio(t, pv)
	time.Sleep(200 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bytes != 0 {
		t.Fatalf("salieron %d bytes hacia un consumidor que ya habia terminado", c.bytes)
	}
	if strings.Join(c.mensajes, " ") != "/transfers/c1/start" {
		t.Fatalf("mensajes DSP: %v", c.mensajes)
	}
	if e.Transferencias[0].Completo || e.Transferencias[0].Estado != "TERMINATED" {
		t.Fatalf("estado: %+v", e.Transferencias[0])
	}
}

// Si la termination llega con el envio en marcha, se corta en vez de seguir
// empujando hasta el final.
func TestPushSeCortaSiElConsumidorTerminaDuranteElEnvio(t *testing.T) {
	const total = 1 << 30
	var una sync.Once
	c := &consumidorDePrueba{}
	pv, tp := proveedorDePrueba(t, c, total)
	pv.GraciaPush = 0
	c.alDato = func() { una.Do(func() { go terminaComoConsumidor(pv, tp) }) }
	go pv.arrancaPush(tp)

	e := esperaEnvio(t, pv)
	tr := e.Transferencias[0]
	if tr.Servidos >= total || tr.Completo || tr.Estado != "TERMINATED" {
		t.Fatalf("no se corto: %+v", tr)
	}
	time.Sleep(200 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	if strings.Join(c.mensajes, " ") != "/transfers/c1/start" {
		t.Fatalf("mensajes DSP: %v", c.mensajes)
	}
}

// Sin termination, la gracia solo retrasa: el dato sale entero y se completa.
func TestLaGraciaNoFrenaUnPushNormal(t *testing.T) {
	c := &consumidorDePrueba{}
	pv, tp := proveedorDePrueba(t, c, 70_000)
	pv.GraciaPush = 50 * time.Millisecond
	go pv.arrancaPush(tp)

	e, ok := pv.EsperaEstado(context.Background(), "did:web:consumidor", 10*time.Second, func(e Estado) bool {
		return len(e.Transferencias) == 1 && e.Transferencias[0].Estado == "COMPLETED"
	})
	if !ok {
		t.Fatalf("no llego a COMPLETED: %+v", e.Transferencias)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bytes != 70_000 {
		t.Fatalf("llegaron %d bytes", c.bytes)
	}
}

func TestCabeceraDelDestinoSegunComoLaAnuncie(t *testing.T) {
	p, err := identidad.Nuevo("http://tck.example")
	if err != nil {
		t.Fatal(err)
	}
	pv := Nuevo(p, identidad.Exigencias{}, []string{"HttpData-PUSH"}, 1, "")
	prop := func(n, v string) any { return map[string]any{"name": n, "value": v} }
	casos := []struct {
		nombre string
		props  []any
		quiere string
	}{
		{"EDC", []any{prop("access_token", "t")}, "Bearer t"},
		{"Data Plane Signaling", []any{prop("authorization", "t"), prop("authType", "bearer")}, "Bearer t"},
		{"esquema ya incluido", []any{prop("authorization", "Bearer t"), prop("authType", "bearer")}, "Bearer t"},
		{"sin authType, tal cual", []any{prop("authorization", "Basic x")}, "Basic x"},
	}
	for _, c := range casos {
		da := map[string]any{"endpoint": "http://destino/sink", "endpointProperties": c.props}
		_, _, auth, motivo := pv.destinoDe(da, false)
		if motivo != "" || auth.Get("Authorization") != c.quiere {
			t.Errorf("%s: %q (%s)", c.nombre, auth.Get("Authorization"), motivo)
		}
	}
}
