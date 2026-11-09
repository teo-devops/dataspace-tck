// SPDX-License-Identifier: Apache-2.0

// Package motor ejecuta un plan: recorre los casos en orden, respeta sus
// dependencias, emite un evento por caso y devuelve el informe.
//
// No escribe nada en disco ni guarda estado entre ejecuciones. Lo que un caso
// deja a los siguientes vive en un caso.Contexto que se descarta al terminar.
package motor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/plan"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

// Version del TCK. La pone el build (-ldflags) desde el tag.
var Version = "dev"

// Informe es todo lo que queda de una ejecucion.
type Informe struct {
	Nombre     string              `json:"name"`
	Version    string              `json:"tck_version"`
	Inicio     time.Time           `json:"started"`
	Duracion   time.Duration       `json:"duration_ns"`
	Config     map[string]string   `json:"config"` // redactada
	Resultados []caso.Resultado    `json:"results"`
	Resumen    map[caso.Estado]int `json:"summary"`
}

// Superado: algo se comprobo y nada fallo. Un omitido no es un aprobado, pero
// tampoco un fallo: el informe dice cuales faltan. Sin ningun caso que pase no
// hay nada que afirmar.
func (i *Informe) Superado() bool {
	return i.Resumen[caso.Pasa] > 0 && i.Resumen[caso.Falla] == 0 && i.Resumen[caso.ErrorTCK] == 0
}

// Ejecuta el plan. Cada resultado se manda tambien por eventos, si no es nil,
// para que el servidor lo retransmita en vivo.
func Ejecuta(ctx context.Context, p *plan.Plan, eventos chan<- caso.Resultado) *Informe {
	return EjecutaConAvisos(ctx, p, eventos, nil)
}

// EjecutaConAvisos es Ejecuta con un segundo canal para lo que pasa dentro de
// un caso: cuando empieza y, en modo guiado, que tiene que hacer la persona.
func EjecutaConAvisos(ctx context.Context, p *plan.Plan, eventos chan<- caso.Resultado, avisos chan<- caso.Aviso) *Informe {
	inf := &Informe{Nombre: p.Nombre, Version: Version, Inicio: time.Now().UTC(),
		Config: p.Redactado(), Resumen: map[caso.Estado]int{}}
	cx := caso.NuevoContexto(p.Config, p.Secretos)
	actual := ""
	if avisos != nil {
		cx.Avisa = func(e caso.Evidencia) { avisos <- caso.Aviso{Caso: actual, Tipo: e.Paso, Detalle: e.Detalle} }
	}
	defer cx.Cierra()
	ctx = red.ConBusqueda(ctx, p.Config["network.search_domain"])
	estados := map[string]caso.Estado{}

	for _, c := range p.Selecciona(caso.Todos()) {
		r := caso.Resultado{ID: c.ID, Nivel: c.Nivel, Titulo: c.Titulo, Referencia: c.Referencia}
		if bloqueo := dependencias(c, estados); bloqueo != "" {
			r.Estado, r.Mensaje = caso.Omitido, bloqueo
		} else if ctx.Err() != nil {
			r.Estado, r.Mensaje = caso.Omitido, "run cancelled"
		} else {
			actual = c.ID
			if avisos != nil {
				avisos <- caso.Aviso{Caso: c.ID, Tipo: caso.Empieza, Titulo: c.Titulo}
			}
			t0 := time.Now()
			err := protegido(ctx, c, cx)
			r.Duracion = time.Since(t0)
			r.Evidencia = cx.TomaEvidencia()
			r.Recibido, cx.Recibido = cx.Recibido, nil
			var om caso.Omitir
			switch {
			case err == nil:
				r.Estado = caso.Pasa
			case errors.As(err, &om):
				r.Estado, r.Mensaje = caso.Omitido, om.Motivo
			case errors.Is(err, ErrTCK), errors.Is(err, caso.ErrSinRespuesta):
				r.Estado, r.Mensaje = caso.ErrorTCK, err.Error()
			default:
				r.Estado, r.Mensaje = caso.Falla, err.Error()
			}
		}
		estados[c.ID] = r.Estado
		inf.Resumen[r.Estado]++
		inf.Resultados = append(inf.Resultados, r)
		if eventos != nil {
			eventos <- r
		}
	}
	inf.Duracion = time.Since(inf.Inicio)
	return inf
}

// ErrTCK marca un fallo del propio TCK (no del conector bajo prueba).
var ErrTCK = errors.New("TCK error")

func dependencias(c caso.Caso, estados map[string]caso.Estado) string {
	for _, d := range c.Depende {
		e, ok := estados[d]
		if !ok {
			return fmt.Sprintf("depends on %s, which is not in this plan", d)
		}
		if e != caso.Pasa {
			return fmt.Sprintf("depends on %s, which did not pass (%s)", d, e)
		}
	}
	return ""
}

// protegido: un panic en un caso es un error del TCK, no tumba la ejecucion.
func protegido(ctx context.Context, c caso.Caso, cx *caso.Contexto) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w: panic in %s: %v", ErrTCK, c.ID, p)
		}
	}()
	return c.Ejecutar(ctx, cx)
}
