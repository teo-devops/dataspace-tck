// SPDX-License-Identifier: Apache-2.0

// dstck — dataspace-tck.
//
//	dstck run -plan plan.json [-format md|json|junit] [-output file]
//	dstck serve [-addr :8080] [-public URL] [-sandbox] [-private-network]
//	dstck cases
//	dstck version
//
// Los flags y subcomandos de v0.3 (-formato, -salida, -dir, -publica,
// -red-privada, -sin-control, -dominio-busqueda, -retencion, -concurrente,
// casos) se siguen aceptando como alias.
//
// `run` sale con 0 si se supera todo lo ejecutado, 1 si algo falla y 2 si
// el propio TCK no pudo arrancar.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/conductor"
	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/informe"
	"github.com/teo-devops/dataspace-tck/internal/motor"
	"github.com/teo-devops/dataspace-tck/internal/plan"
	"github.com/teo-devops/dataspace-tck/internal/red"
	"github.com/teo-devops/dataspace-tck/internal/sandbox"
	"github.com/teo-devops/dataspace-tck/internal/servidor"

	// Cada familia de casos y de conductores se da de alta al importarse.
	_ "github.com/teo-devops/dataspace-tck/internal/conductor/edc"
	_ "github.com/teo-devops/dataspace-tck/internal/dsp"
	_ "github.com/teo-devops/dataspace-tck/internal/interop"
)

func main() {
	if len(os.Args) < 2 {
		uso()
	}
	switch os.Args[1] {
	case "run":
		os.Exit(run(os.Args[2:]))
	case "serve":
		os.Exit(serve(os.Args[2:]))
	case "cases", "casos":
		for _, c := range caso.Todos() {
			ob := " "
			if c.Obligatorio {
				ob = "*"
			}
			fmt.Printf("%s %-10s %-11s %s\n", ob, c.ID, c.Nivel, c.Titulo)
		}
		fmt.Printf("\ndrivers: %s\n", strings.Join(conductor.Familias(), ", "))
	case "version":
		fmt.Println(motor.Version)
	default:
		uso()
	}
}

func uso() {
	fmt.Fprintln(os.Stderr, "usage: dstck run -plan plan.json | serve | cases | version")
	os.Exit(2)
}

func run(args []string) int {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	ruta := fs.String("plan", "", "JSON plan (- for stdin)")
	formato := texto(fs, "format", "formato", "md", "md | json | junit")
	salida := texto(fs, "output", "salida", "", "output file (default stdout)")
	fs.Parse(args)
	if *ruta == "" {
		fmt.Fprintln(os.Stderr, "missing -plan")
		return 2
	}
	var r io.Reader = os.Stdin
	if *ruta != "-" {
		f, err := os.Open(*ruta)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		defer f.Close()
		r = f
	}
	crudo, err := io.ReadAll(r)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	crudo, err = plan.Expande(crudo)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	p, err := plan.Lee(bytes.NewReader(crudo))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	red.Configura(true) // en local se prueba contra KinD y localhost
	ctx, para := signal.NotifyContext(context.Background(), os.Interrupt)
	defer para()

	// Con identidad propia, los conectores tienen que llegar al TCK: resolver su
	// DID, pedirle la presentacion y devolverle los mensajes DSP. Solo mientras
	// dura la ejecucion, y solo en la direccion que diga el plan.
	if dir := p.Config["tck.listen"]; dir != "" {
		mux := http.NewServeMux()
		mux.Handle("/tck/", identidad.Rutas())
		if p.Config["sandbox.enabled"] == "true" {
			res := identidad.NuevoResolutor(p.Config["identity.did_http"] == "true", nil, red.Cliente())
			res.Busqueda = p.Config["network.search_domain"]
			e, err := sandbox.Nuevo(p.Config["tck.public"], res)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
			e.Busqueda = res.Busqueda
			e.Sustituye(p.Config)
			sandbox.Activo = e
			mux.Handle("/sandbox/", e)
			fmt.Fprintf(os.Stderr, "sandbox issuer: %s\n", e.DID)
		}
		srv := &http.Server{Addr: dir, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		go func() {
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				fmt.Fprintf(os.Stderr, "could not listen on %s: %v\n", dir, err)
			}
		}()
		defer srv.Close()
		fmt.Fprintf(os.Stderr, "TCK identity served on %s (public: %s)\n", dir, p.Config["tck.public"])
	}

	ev := make(chan caso.Resultado)
	av := make(chan caso.Aviso)
	impreso := make(chan struct{})
	go func() {
		defer close(impreso)
		in := ev // copia local: el bucle la anula al cerrarse, sin tocar la de fuera
		for in != nil {
			select {
			case res, ok := <-in:
				if !ok {
					in = nil
					continue
				}
				fmt.Fprintf(os.Stderr, "%-8s %-10s %s\n", res.Estado, res.ID, res.Titulo)
				if res.Mensaje != "" {
					fmt.Fprintf(os.Stderr, "         %s\n", res.Mensaje)
				}
			case a := <-av:
				// En modo guiado es la unica forma de saber que hay que hacer.
				if a.Tipo == caso.Guiado {
					fmt.Fprintf(os.Stderr, ">> %-10s %s\n", a.Caso, a.Detalle)
				}
			}
		}
	}()
	inf := motor.EjecutaConAvisos(ctx, p, ev, av)
	close(ev)
	<-impreso

	var w io.Writer = os.Stdout
	if *salida != "" {
		f, err := os.Create(*salida)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		defer f.Close()
		w = f
	}
	switch *formato {
	case "json":
		informe.JSON(w, inf)
	case "junit":
		informe.JUnit(w, inf)
	default:
		informe.Markdown(w, inf)
	}
	if !inf.Superado() {
		return 1
	}
	return 0
}

func serve(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	dir := texto(fs, "addr", "dir", ":8080", "listen address")
	privada := booleano(fs, "private-network", "red-privada", "allow testing connectors on private addresses (only in your own deployments)")
	retencion := fs.Duration("retention", 15*time.Minute, "how long a report lives in memory")
	fs.DurationVar(retencion, "retencion", 15*time.Minute, "alias of -retention")
	concurrente := fs.Int("concurrency", 4, "simultaneous runs")
	fs.IntVar(concurrente, "concurrente", 4, "alias of -concurrency")
	publica := texto(fs, "public", "publica", "", "public URL of this service; with it the TCK has an identity (did:web) and can act as counterpart")
	sbx := fs.Bool("sandbox", false, "serve the test data space issuer (needs -public)")
	sinControl := booleano(fs, "no-control", "sin-control", "do not require proof of DID control (only in your own deployments)")
	didHTTP := fs.Bool("did-http", false, "resolve did:web over http (lab)")
	busqueda := texto(fs, "search-domain", "dominio-busqueda", "", "search domain for short host names (lab, e.g. a namespace)")
	apoyo := fs.String("support-url", "", "https URL of a donation or sponsorship page; the web shows a «Support the project» link only when set")
	fs.Parse(args)
	if err := servidor.ValidaApoyo(*apoyo); err != nil {
		slog.Error("flags", "error", err)
		return 2
	}
	red.Configura(*privada)
	s := servidor.Nuevo(servidor.Opciones{Retencion: *retencion, Concurrente: *concurrente, Duracion: 10 * time.Minute,
		Publica: *publica, Sandbox: *sbx, SinControl: *sinControl, DIDHTTP: *didHTTP, Busqueda: *busqueda, Apoyo: *apoyo})
	srv := &http.Server{Addr: *dir, Handler: s.Rutas(), ReadHeaderTimeout: 10 * time.Second}
	slog.Info("dataspace-tck listening", "addr", *dir, "version", motor.Version, "private_network", *privada)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server", "error", err)
		return 1
	}
	return 0
}

// texto y booleano dan de alta un flag con su nombre en ingles y el de v0.3
// como alias sobre la misma variable.
func texto(fs *flag.FlagSet, nombre, alias, def, uso string) *string {
	v := fs.String(nombre, def, uso)
	fs.StringVar(v, alias, def, "alias of -"+nombre)
	return v
}

func booleano(fs *flag.FlagSet, nombre, alias, uso string) *bool {
	v := fs.Bool(nombre, false, uso)
	fs.BoolVar(v, alias, false, "alias of -"+nombre)
	return v
}
