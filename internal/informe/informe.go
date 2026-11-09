// SPDX-License-Identifier: Apache-2.0

// Package informe da forma al resultado: JSON para maquinas y agentes,
// Markdown para personas y JUnit para un CI.
package informe

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/motor"
)

func JSON(w io.Writer, i *motor.Informe) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(i)
}

var icono = map[caso.Estado]string{caso.Pasa: "✅", caso.Falla: "❌", caso.Omitido: "⏭️", caso.ErrorTCK: "⚠️"}

func Markdown(w io.Writer, i *motor.Informe) {
	veredicto := "PASSED for what was run"
	if !i.Superado() {
		veredicto = "NOT PASSED"
	}
	fmt.Fprintf(w, "# dataspace-tck — %s\n\n", nombre(i))
	fmt.Fprintf(w, "**%s** · %d passed · %d failed · %d skipped · %d TCK errors · %s · TCK %s\n\n",
		veredicto, i.Resumen[caso.Pasa], i.Resumen[caso.Falla], i.Resumen[caso.Omitido], i.Resumen[caso.ErrorTCK],
		i.Duracion.Round(1e6), i.Version)
	fmt.Fprintln(w, "| Case | Level | Result | Title | Detail |\n|---|---|---|---|---|")
	for _, r := range i.Resultados {
		fmt.Fprintf(w, "| `%s` | %s | %s %s | %s | %s |\n", r.ID, r.Nivel, icono[r.Estado], r.Estado,
			r.Titulo, celda(r.Mensaje))
	}
	fmt.Fprint(w, "\n## Evidence\n\n")
	for _, r := range i.Resultados {
		if len(r.Evidencia) == 0 {
			continue
		}
		fmt.Fprintf(w, "<details><summary><code>%s</code> %s</summary>\n\n", r.ID, r.Titulo)
		fmt.Fprintf(w, "Reference: %s\n\n", r.Referencia)
		for _, e := range r.Evidencia {
			fmt.Fprintf(w, "- `%s` %s\n", e.Paso, celda(e.Detalle))
		}
		fmt.Fprint(w, "\n</details>\n\n")
	}
	fmt.Fprintln(w, "## Configuration (redacted)\n\n```")
	ks := make([]string, 0, len(i.Config))
	for k := range i.Config {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		fmt.Fprintf(w, "%s = %s\n", k, i.Config[k])
	}
	fmt.Fprintln(w, "```")
}

type junitSuites struct {
	XMLName xml.Name     `xml:"testsuites"`
	Suites  []junitSuite `xml:"testsuite"`
}
type junitSuite struct {
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Errors   int         `xml:"errors,attr"`
	Skipped  int         `xml:"skipped,attr"`
	Cases    []junitCase `xml:"testcase"`
}
type junitCase struct {
	Name      string    `xml:"name,attr"`
	Classname string    `xml:"classname,attr"`
	Time      float64   `xml:"time,attr"`
	Failure   *junitMsg `xml:"failure,omitempty"`
	Error     *junitMsg `xml:"error,omitempty"`
	Skipped   *junitMsg `xml:"skipped,omitempty"`
}
type junitMsg struct {
	Message string `xml:"message,attr"`
}

// JUnit: una suite por nivel, para que un CI los cuente por separado.
func JUnit(w io.Writer, i *motor.Informe) error {
	por := map[caso.Nivel]*junitSuite{}
	var orden []caso.Nivel
	for _, r := range i.Resultados {
		s, ok := por[r.Nivel]
		if !ok {
			s = &junitSuite{Name: "dataspace-tck." + string(r.Nivel)}
			por[r.Nivel] = s
			orden = append(orden, r.Nivel)
		}
		c := junitCase{Name: r.ID + " " + r.Titulo, Classname: s.Name, Time: r.Duracion.Seconds()}
		switch r.Estado {
		case caso.Falla:
			c.Failure, s.Failures = &junitMsg{r.Mensaje}, s.Failures+1
		case caso.ErrorTCK:
			c.Error, s.Errors = &junitMsg{r.Mensaje}, s.Errors+1
		case caso.Omitido:
			c.Skipped, s.Skipped = &junitMsg{r.Mensaje}, s.Skipped+1
		}
		s.Tests++
		s.Cases = append(s.Cases, c)
	}
	out := junitSuites{}
	for _, n := range orden {
		out.Suites = append(out.Suites, *por[n])
	}
	io.WriteString(w, xml.Header)
	e := xml.NewEncoder(w)
	e.Indent("", "  ")
	return e.Encode(out)
}

func nombre(i *motor.Informe) string {
	if i.Nombre != "" {
		return i.Nombre
	}
	return i.Inicio.Format("2006-01-02 15:04 UTC")
}

func celda(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ").Replace(s)
}
