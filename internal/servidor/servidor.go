// SPDX-License-Identifier: Apache-2.0

// Package servidor expone el TCK como servicio: una pagina web, una API JSON
// (la misma que usaria un agente) y un origen de datos sintetico.
//
// Lo que se guarda, y cuanto: una ejecucion vive en memoria hasta que quien la
// lanzo la borra o pasan `Retencion` minutos, lo que llegue antes. No hay
// disco, ni base de datos, ni registro de planes: el log solo cuenta
// ejecuciones, nunca su contenido. Reiniciar el proceso lo olvida todo.
package servidor

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/conductor"
	"github.com/teo-devops/dataspace-tck/internal/control"
	"github.com/teo-devops/dataspace-tck/internal/datos"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/informe"
	"github.com/teo-devops/dataspace-tck/internal/motor"
	"github.com/teo-devops/dataspace-tck/internal/plan"
	"github.com/teo-devops/dataspace-tck/internal/red"
	"github.com/teo-devops/dataspace-tck/internal/sandbox"
)

//go:embed web
var web embed.FS

type Opciones struct {
	Retencion   time.Duration // cuanto vive un informe en memoria
	Concurrente int           // ejecuciones a la vez
	Duracion    time.Duration // tope de una ejecucion
	Publica     string        // URL publica del servicio: la que lleva el did:web del TCK
	Sandbox     bool          // servir el emisor del dataspace de pruebas
	SinControl  bool          // no exigir prueba de control del DID (solo despliegues propios)
	DIDHTTP     bool          // did:web sobre http (laboratorio)
	Busqueda    string        // dominio de busqueda para nombres cortos (laboratorio)
	Apoyo       string        // URL https para apoyar el proyecto; vacia, la web no muestra el enlace
}

// ValidaApoyo acepta solo una URL https absoluta, sin credenciales: la web la
// pone tal cual en un enlace, y un esquema como javascript: o http: no debe
// llegar nunca a la pagina.
func ValidaApoyo(u string) error {
	if u == "" {
		return nil
	}
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || p.Host == "" || p.User != nil {
		return fmt.Errorf("-support-url must be an absolute https:// URL without credentials, got %q", u)
	}
	return nil
}

type ejecucion struct {
	mu      sync.Mutex
	vistos  []caso.Resultado
	aviso   *caso.Aviso // lo que pasa ahora: el caso en curso, o que espera a la persona
	informe *motor.Informe
	fin     chan struct{}
	cancela context.CancelFunc
	caduca  time.Time
	oyentes []chan evento
}

// evento es un mensaje SSE: «caso» lleva un caso.Resultado, «aviso» un caso.Aviso.
type evento struct {
	tipo string
	dato any
}

type Servidor struct {
	op     Opciones
	emisor *sandbox.Emisor
	ctrl   *control.Registro
	res    *identidad.Resolutor
	mu     sync.Mutex
	ejec   map[string]*ejecucion
	cupo   chan struct{}
}

func Nuevo(op Opciones) *Servidor {
	s := &Servidor{op: op, ejec: map[string]*ejecucion{}, cupo: make(chan struct{}, op.Concurrente)}
	s.res = identidad.NuevoResolutor(op.DIDHTTP, nil, red.Cliente())
	s.res.Busqueda = op.Busqueda
	s.ctrl = control.NuevoRegistro(op.Publica)
	if op.Sandbox && op.Publica != "" {
		e, err := sandbox.Nuevo(op.Publica, s.res)
		if err != nil {
			panic(err)
		}
		e.Busqueda = op.Busqueda
		s.emisor = e
		sandbox.Activo = e
		slog.Info("sandbox issuer", "did", e.DID)
	}
	go s.barre()
	return s
}

func (s *Servidor) Rutas() http.Handler {
	m := http.NewServeMux()
	estaticos, _ := fs.Sub(web, "web")
	m.Handle("GET /", http.FileServerFS(estaticos))
	// Con metodo: un patron sin metodo choca con "GET /" en el ServeMux.
	m.Handle("GET /tck/", identidad.Rutas())
	m.Handle("POST /tck/", identidad.Rutas())
	if s.emisor != nil {
		m.Handle("GET /sandbox/", s.emisor)
		m.Handle("POST /sandbox/", s.emisor)
	}
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	// Cada ruta con su nombre en ingles y el de v0.3 como alias.
	for _, r := range []struct {
		patron, alias string
		h             http.HandlerFunc
	}{
		{"POST /api/v1/challenges", "POST /api/v1/retos", s.reta},
		{"POST /api/v1/challenges/{id}/verify", "POST /api/v1/retos/{id}/comprueba", s.comprueba},
		{"GET /api/v1/service", "GET /api/v1/servicio", s.servicio},
		{"GET /api/v1/cases", "GET /api/v1/casos", s.casos},
		{"POST /api/v1/runs", "POST /api/v1/ejecuciones", s.lanza},
		{"POST /api/v1/transfer-types", "POST /api/v1/vias", s.vias},
		{"GET /api/v1/runs/{id}", "GET /api/v1/ejecuciones/{id}", s.resultado},
		{"GET /api/v1/runs/{id}/events", "GET /api/v1/ejecuciones/{id}/eventos", s.eventos},
		{"DELETE /api/v1/runs/{id}", "DELETE /api/v1/ejecuciones/{id}", s.borra},
		{"GET /api/v1/source", "GET /api/v1/fuente", s.fuente},
		{"HEAD /api/v1/source", "HEAD /api/v1/fuente", s.fuente},
	} {
		m.HandleFunc(r.patron, r.h)
		m.HandleFunc(r.alias, r.h)
	}
	return cabecerasSeguras(m)
}

func cabecerasSeguras(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		h.ServeHTTP(w, r)
	})
}

func (s *Servidor) casos(w http.ResponseWriter, _ *http.Request) {
	type fila struct {
		ID          string     `json:"id"`
		Titulo      string     `json:"title"`
		Referencia  string     `json:"reference"`
		Nivel       caso.Nivel `json:"level"`
		Obligatorio bool       `json:"required"`
		Depende     []string   `json:"depends_on"`
	}
	var out []fila
	for _, c := range caso.Todos() {
		out = append(out, fila{c.ID, c.Titulo, c.Referencia, c.Nivel, c.Obligatorio, c.Depende})
	}
	jsonA(w, http.StatusOK, out)
}

func (s *Servidor) lanza(w http.ResponseWriter, r *http.Request) {
	p, err := plan.Lee(r.Body)
	if err != nil {
		jsonA(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !s.op.SinControl {
		if err := s.ctrl.Autoriza(p, permiso(r)); err != nil {
			jsonA(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
	}
	if s.emisor != nil {
		s.emisor.Sustituye(p.Config)
	}
	s.laboratorio(p)
	// Donde vive el DID del TCK lo decide quien despliega el servicio, no el
	// plan: un plan ajeno no puede hacer que el TCK se anuncie en otra URL.
	delete(p.Config, "tck.listen")
	if s.op.Publica != "" {
		p.Config["tck.public"] = s.op.Publica
	} else {
		delete(p.Config, "tck.public")
	}
	select {
	case s.cupo <- struct{}{}:
	default:
		jsonA(w, http.StatusTooManyRequests, map[string]string{"error": "the TCK is busy; try again in a minute"})
		return
	}
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b) // no adivinable: es la unica llave del informe
	ctx, cancela := context.WithTimeout(context.Background(), s.op.Duracion)
	e := &ejecucion{fin: make(chan struct{}), cancela: cancela, caduca: time.Now().Add(s.op.Retencion)}
	s.mu.Lock()
	s.ejec[id] = e
	s.mu.Unlock()
	slog.Info("run started", "cases", len(p.Selecciona(caso.Todos())))

	go func() {
		defer func() { <-s.cupo; cancela() }()
		ev := make(chan caso.Resultado)
		av := make(chan caso.Aviso)
		reenviado := make(chan struct{})
		go func() {
			defer close(reenviado)
			in := ev // copia local: el bucle la anula al cerrarse, sin tocar la de fuera
			for in != nil {
				var m evento
				select {
				case res, ok := <-in:
					if !ok {
						in = nil
						continue
					}
					m = evento{"case", res}
					e.mu.Lock()
					e.vistos = append(e.vistos, res)
					if e.aviso != nil && e.aviso.Caso == res.ID {
						e.aviso = nil
					}
				case a := <-av:
					m = evento{"notice", a}
					e.mu.Lock()
					e.aviso = &a
				}
				for _, o := range e.oyentes {
					select {
					case o <- m:
					default:
					}
				}
				e.mu.Unlock()
			}
		}()
		inf := motor.EjecutaConAvisos(ctx, p, ev, av)
		close(ev)
		// Sin esperar al reenviador, el ultimo caso podia llegar despues de
		// cerrar los oyentes y perderse en el streaming.
		<-reenviado
		e.mu.Lock()
		e.informe = inf
		for _, o := range e.oyentes {
			close(o)
		}
		e.oyentes = nil
		e.mu.Unlock()
		close(e.fin)
		slog.Info("run finished", "passed", inf.Resumen[caso.Pasa], "failed", inf.Resumen[caso.Falla])
	}()
	jsonA(w, http.StatusAccepted, map[string]any{"id": id, "expires": e.caduca})
}

// servicio: lo que una empresa necesita saber antes de empezar.
func (s *Servidor) servicio(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"public": s.op.Publica, "proof_of_control": !s.op.SinControl, "version": motor.Version}
	if s.op.Apoyo != "" {
		out["support"] = s.op.Apoyo
	}
	// Lo que un plan de este despliegue tiene que llevar para llegar a los
	// conectores: la UI lo anade sola en vez de pedirselo a la persona.
	if s.op.DIDHTTP || s.op.Busqueda != "" {
		out["lab"] = map[string]any{"did_http": s.op.DIDHTTP, "search_domain": s.op.Busqueda}
	}
	if s.emisor != nil {
		defs := map[string]string{}
		for id, d := range s.emisor.Definiciones {
			defs[id] = d.Tipo
		}
		out["sandbox"] = map[string]any{"issuer": s.emisor.DID, "definitions": defs, "format": sandbox.FormatoVC20,
			"validity": sandbox.Validez.String(),
			"warning":  "credentials valid for testing only: trust this issuer only in a test connector"}
	}
	jsonA(w, http.StatusOK, out)
}

func (s *Servidor) reta(w http.ResponseWriter, r *http.Request) {
	var b struct {
		DID string `json:"did"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&b)
	rt, err := s.ctrl.Reta(b.DID)
	if err != nil {
		jsonA(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	jsonA(w, http.StatusCreated, map[string]any{"challenge": rt, "methods": map[string]string{
		"signature": fmt.Sprintf("POST /api/v1/challenges/%s/verify {\"jwt\": ...}: a JWT signed by a key of %s, with iss=%s, nonce=%s, aud=%s",
			rt.ID, rt.DID, rt.DID, rt.Valor, s.op.Publica),
		"service": fmt.Sprintf("publish in the document of %s the service {\"type\":\"%s\",\"serviceEndpoint\":\"%s\"} and call POST /api/v1/challenges/%s/verify with no body",
			rt.DID, control.TipoServicio, rt.Valor, rt.ID),
	}})
}

func (s *Servidor) comprueba(w http.ResponseWriter, r *http.Request) {
	var b struct {
		JWT string `json:"jwt"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&b)
	p, err := s.ctrl.Comprueba(r.Context(), s.res, r.PathValue("id"), b.JWT)
	if err != nil {
		jsonA(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	jsonA(w, http.StatusOK, p)
}

func (s *Servidor) busca(id string) *ejecucion {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ejec[id]
}

func (s *Servidor) resultado(w http.ResponseWriter, r *http.Request) {
	e := s.busca(r.PathValue("id"))
	if e == nil {
		jsonA(w, http.StatusNotFound, map[string]string{"error": "does not exist or has already expired"})
		return
	}
	select {
	case <-e.fin:
	default:
		e.mu.Lock()
		parcial := append([]caso.Resultado(nil), e.vistos...)
		e.mu.Unlock()
		jsonA(w, http.StatusAccepted, map[string]any{"status": "running", "results": parcial})
		return
	}
	switch formatoPedido(r) {
	case "md":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		informe.Markdown(w, e.informe)
	case "junit":
		w.Header().Set("Content-Type", "application/xml")
		_ = informe.JUnit(w, e.informe)
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = informe.JSON(w, e.informe)
	}
}

// eventos: Server-Sent Events, un mensaje por caso y uno final.
func (s *Servidor) eventos(w http.ResponseWriter, r *http.Request) {
	e := s.busca(r.PathValue("id"))
	if e == nil {
		http.NotFound(w, r)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	manda := func(tipo string, v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", tipo, b)
		fl.Flush()
	}
	e.mu.Lock()
	previos := append([]caso.Resultado(nil), e.vistos...)
	aviso := e.aviso
	var oye chan evento
	if e.informe == nil {
		oye = make(chan evento, 64)
		e.oyentes = append(e.oyentes, oye)
	}
	inf := e.informe
	e.mu.Unlock()
	for _, res := range previos {
		manda("case", res)
	}
	// Quien se conecta a mitad (o recarga la pagina) ve que se esta esperando.
	if aviso != nil && oye != nil {
		manda("notice", aviso)
	}
	if oye != nil {
		for {
			select {
			case m, ok := <-oye:
				if !ok {
					<-e.fin
					inf = e.informe
					manda("end", map[string]any{"summary": inf.Resumen, "passed": inf.Superado()})
					return
				}
				manda(m.tipo, m.dato)
			case <-r.Context().Done():
				return
			}
		}
	}
	manda("end", map[string]any{"summary": inf.Resumen, "passed": inf.Superado()})
}

func (s *Servidor) borra(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	e := s.ejec[r.PathValue("id")]
	delete(s.ejec, r.PathValue("id"))
	s.mu.Unlock()
	if e != nil {
		e.cancela()
	}
	w.WriteHeader(http.StatusNoContent)
}

// fuente sirve el dato sintetico: un proveedor puede registrar un asset que
// apunte aqui y el TCK sabra su huella sin haberlo guardado nunca.
func (s *Servidor) fuente(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.ParseInt(r.URL.Query().Get("bytes"), 10, 64)
	semilla := r.URL.Query().Get("seed")
	if semilla == "" {
		semilla = r.URL.Query().Get("semilla")
	}
	src, err2 := datos.NuevoSintetico(semilla, n)
	if err != nil || err2 != nil || semilla == "" {
		http.Error(w, "usage: ?seed=<text>&bytes=<0..1073741824>", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", datos.TipoSintetico)
	w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, src)
}

// laboratorio: lo que el despliegue sabe de su red vale para todo plan que no
// diga otra cosa: un plan pegado a mano no tiene por que saberlo.
func (s *Servidor) laboratorio(p *plan.Plan) {
	if s.op.Busqueda != "" && p.Config["network.search_domain"] == "" {
		p.Config["network.search_domain"] = s.op.Busqueda
	}
	if s.op.DIDHTTP && p.Config["identity.did_http"] == "" {
		p.Config["identity.did_http"] = "true"
	}
}

// vias pregunta al conector, por su API de gestion, que vias de transferencia
// tiene (sus planos de datos registrados). Recibe el mismo plan que se va a
// ejecutar, y pasa la misma guarda: con prueba de control, la API de gestion
// tiene que estar en un host del DID.
func (s *Servidor) vias(w http.ResponseWriter, r *http.Request) {
	p, err := plan.Lee(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		jsonA(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !s.op.SinControl {
		if err := s.ctrl.Autoriza(p, permiso(r)); err != nil {
			jsonA(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
	}
	s.laboratorio(p)
	c, err := conductor.Para(p.Config, "consumer")
	if err != nil {
		jsonA(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, fin := context.WithTimeout(red.ConBusqueda(r.Context(), p.Config["network.search_domain"]), 20*time.Second)
	defer fin()
	vs, err := c.Vias(ctx, caso.NuevoContexto(p.Config, p.Secretos))
	if err != nil {
		jsonA(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	jsonA(w, http.StatusOK, map[string]any{"transfer_types": vs})
}

func (s *Servidor) barre() {
	for range time.Tick(time.Minute) {
		ahora := time.Now()
		s.mu.Lock()
		for id, e := range s.ejec {
			if ahora.After(e.caduca) {
				e.cancela()
				delete(s.ejec, id)
			}
		}
		s.mu.Unlock()
	}
}

func jsonA(w http.ResponseWriter, estado int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(estado)
	_ = json.NewEncoder(w).Encode(v)
}

// permiso: la cabecera con el permiso de prueba de control (X-TCK-Permit; la de
// v0.3, X-TCK-Permiso, sigue valiendo).
func permiso(r *http.Request) string {
	if p := r.Header.Get("X-TCK-Permit"); p != "" {
		return p
	}
	return r.Header.Get("X-TCK-Permiso")
}

// formatoPedido: ?format= (o ?formato=, el de v0.3).
func formatoPedido(r *http.Request) string {
	if f := r.URL.Query().Get("format"); f != "" {
		return f
	}
	return r.URL.Query().Get("formato")
}
