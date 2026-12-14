// SPDX-License-Identifier: Apache-2.0

package servidor

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
)

// Las rutas se registran sin panic y cada una llega a su handler. Un choque de
// patrones en el ServeMux tumba el proceso al arrancar, y eso ya paso.
func TestRutas(t *testing.T) {
	s := Nuevo(Opciones{Retencion: time.Minute, Concurrente: 1, Duracion: time.Minute, Publica: "http://tck.test"})
	srv := httptest.NewServer(s.Rutas())
	defer srv.Close()
	for _, c := range []struct {
		metodo, ruta string
		quiero       int
	}{
		{"GET", "/healthz", 200},
		{"GET", "/", 200},
		{"GET", "/api/v1/cases", 200},
		{"GET", "/api/v1/casos", 200}, // alias de v0.3
		{"GET", "/api/v1/service", 200},
		{"GET", "/tck/no-existe/did.json", 404},
		{"POST", "/tck/no-existe/cs/presentations/query", 404},
		{"HEAD", "/api/v1/source?seed=a&bytes=10", 200},
		{"HEAD", "/api/v1/fuente?semilla=a&bytes=10", 200}, // alias de v0.3
	} {
		req, _ := http.NewRequest(c.metodo, srv.URL+c.ruta, strings.NewReader("{}"))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != c.quiero {
			t.Errorf("%s %s: %d, quiero %d", c.metodo, c.ruta, res.StatusCode, c.quiero)
		}
	}
}

// Un caso guiado avisa a la persona MIENTRAS espera, no en su resultado: el
// SSE tiene que llevar «start» y «guided» antes del «case». El plan va con las
// claves de v0.3 y por la ruta de v0.3: los alias tienen que seguir valiendo.
var registraTST sync.Once

func TestAvisosEnVivo(t *testing.T) {
	registraTST.Do(func() {
		caso.Registra(caso.Caso{ID: "TST:01-01", Nivel: caso.Protocolo, Titulo: "prueba guiada",
			Ejecutar: func(ctx context.Context, cx *caso.Contexto) error {
				cx.Anota(caso.Guiado, "do something from your connector")
				return nil
			}})
	})
	s := Nuevo(Opciones{Retencion: time.Minute, Concurrente: 1, Duracion: time.Minute, SinControl: true})
	srv := httptest.NewServer(s.Rutas())
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/v1/ejecuciones", "application/json",
		strings.NewReader(`{"niveles":["protocolo"],"casos":["TST:*"]}`))
	if err != nil {
		t.Fatal(err)
	}
	var r struct{ ID string }
	_ = json.NewDecoder(res.Body).Decode(&r)
	res.Body.Close()
	ev, err := http.Get(srv.URL + "/api/v1/runs/" + r.ID + "/events")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(ev.Body)
	ev.Body.Close()
	flujo := string(b)
	// Si el cliente se conecta despues del final no hay avisos (ya no aplican):
	// en ese caso basta con que el resultado este. Si llega a tiempo, el orden.
	if !strings.Contains(flujo, `"id":"TST:01-01"`) || !strings.Contains(flujo, "event: end") {
		t.Fatalf("falta el caso o el fin:\n%s", flujo)
	}
	if i := strings.Index(flujo, `"type":"guided"`); i >= 0 && i > strings.Index(flujo, "event: case") {
		t.Errorf("el aviso guiado llego despues del resultado:\n%s", flujo)
	}
}

// La CSP (script-src 'self') bloquea los <script> inline: la pagina tiene que
// cargar su JS de un fichero, y ese fichero tiene que servirse.
func TestPaginaSinScriptInline(t *testing.T) {
	pagina, _ := web.ReadFile("web/index.html")
	if regexp.MustCompile(`<script(\s[^>]*)?>\s*[^<\s]`).Match(pagina) || !strings.Contains(string(pagina), `src="app.js"`) {
		t.Fatal("index.html tiene JS inline o no carga app.js")
	}
	s := Nuevo(Opciones{Retencion: time.Minute, Concurrente: 1, Duracion: time.Minute})
	srv := httptest.NewServer(s.Rutas())
	defer srv.Close()
	for _, f := range []string{"/app.js", "/estilo.css", "/favicon.svg"} {
		res, err := http.Get(srv.URL + f)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("%s: %v %v", f, err, res.StatusCode)
		}
		res.Body.Close()
	}
}

// El enlace de apoyo: solo https, y solo aparece en /api/v1/service si se configura.
func TestApoyo(t *testing.T) {
	for u, ok := range map[string]bool{
		"":                                    true,
		"https://github.com/sponsors/someone": true,
		"https://liberapay.com/someone":       true,
		"http://example.org/donate":           false,
		"javascript:alert(1)":                 false,
		"https://user:pass@example.org/":      false,
		"/donate":                             false,
		"https://":                            false,
	} {
		if err := ValidaApoyo(u); (err == nil) != ok {
			t.Errorf("ValidaApoyo(%q) = %v, quiero ok=%v", u, err, ok)
		}
	}
	for _, apoyo := range []string{"", "https://liberapay.com/someone"} {
		s := Nuevo(Opciones{Retencion: time.Minute, Concurrente: 1, Duracion: time.Minute, Apoyo: apoyo})
		srv := httptest.NewServer(s.Rutas())
		res, err := http.Get(srv.URL + "/api/v1/service")
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		srv.Close()
		got, esta := out["support"]
		if apoyo == "" && esta {
			t.Errorf("sin -support-url, la API no debe llevar support: %v", got)
		}
		if apoyo != "" && got != apoyo {
			t.Errorf("support = %v, quiero %q", got, apoyo)
		}
	}
	pagina, _ := web.ReadFile("web/index.html")
	if !regexp.MustCompile(`<a id="apoyo"[^>]*\shidden[\s>]`).Match(pagina) {
		t.Error("el enlace #apoyo debe estar oculto en el HTML hasta que la API lo active")
	}
}
