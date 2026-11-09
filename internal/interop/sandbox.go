// SPDX-License-Identifier: Apache-2.0

package interop

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/caso"
	"github.com/teo-devops/dataspace-tck/internal/sandbox"
)

// SBX: el participante bajo prueba entra en el dataspace de pruebas del TCK.
// Es la mitad holder del Credential Issuance Protocol, probada en SU
// IdentityHub: lo pide el, el sandbox se lo entrega en su Credential Service.
func init() {
	caso.Registra(caso.Caso{
		ID: "SBX:01-01", Nivel: caso.Identidad, Obligatorio: true,
		Titulo:     "The participant's IdentityHub gets its credentials from the sandbox issuer",
		Referencia: "DCP §Credential Issuance Protocol (holder): CredentialRequestMessage and CredentialMessage storage",
		Ejecutar:   sbxHolder,
	})
}

func sbxHolder(ctx context.Context, cx *caso.Contexto) error {
	e := sandbox.Activo
	if e == nil {
		return caso.Omitir{Motivo: "this TCK does not serve a sandbox (dstck serve -sandbox)"}
	}
	did := cx.Config["participant.did"]
	if did == "" {
		return caso.Omitir{Motivo: "missing `participant.did`: the DID whose IdentityHub requests the credentials"}
	}
	cx.Anota(caso.Guiado, "from the IdentityHub of %s, request from %s the credentials %s (format %s); the TCK waits %s",
		did, e.DID, strings.Join(e.IDs(), ", "), sandbox.FormatoVC20, esperaPersona(cx))
	fin := time.Now().Add(esperaPersona(cx))
	for time.Now().Before(fin) {
		for _, l := range e.Emitidos(did) {
			cx.Anota("sandbox", "%s", l)
			if strings.Contains(l, "delivery failed") {
				return fmt.Errorf("the sandbox issued, but the Credential Service of %s did not accept the delivery: %s", did, l)
			}
			if strings.Contains(l, "ISSUED") {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("%s did not request credentials from the sandbox within %s", did, esperaPersona(cx))
}

// esperaPersona: aqui quien actua es una persona desde su IdentityHub, no el
// TCK; se le da tiempo (`guided.wait_s`, 5 min por defecto).
func esperaPersona(cx *caso.Contexto) time.Duration {
	if s, err := strconv.Atoi(cx.Config["guided.wait_s"]); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 5 * time.Minute
}
