// SPDX-License-Identifier: Apache-2.0

package sandbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/teo-devops/dataspace-tck/internal/identidad"
	"github.com/teo-devops/dataspace-tck/internal/red"
)

// Un participante pide credenciales al emisor del sandbox por el Credential
// Issuance Protocol (HTTP de verdad), y otro participante, haciendo de
// proveedor, las verifica como lo haria un conector que confia en el sandbox.
func TestSandboxEmiteYOtroVerifica(t *testing.T) {
	red.Configura(true) // el emisor y los participantes viven en loopback
	defer red.Configura(false)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	res := identidad.NuevoResolutor(true, nil, srv.Client())
	e, err := Nuevo(srv.URL, res)
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/sandbox/", e)
	mux.Handle("/tck/", identidad.Rutas())

	empresa, _ := identidad.Nuevo(srv.URL)
	identidad.Alta(empresa, res)
	defer identidad.Baja(empresa)
	verificador, _ := identidad.Nuevo(srv.URL)
	identidad.Alta(verificador, res)
	defer identidad.Baja(verificador)

	ctx, fin := context.WithTimeout(context.Background(), 10*time.Second)
	defer fin()
	if _, err := empresa.PideCredenciales(ctx, res, e.DID, []string{"no-existe"}, srv.Client()); err == nil ||
		!strings.Contains(err.Error(), "unknown definition") {
		t.Fatalf("una definicion desconocida tiene que rechazarse: %v", err)
	}
	ent, err := empresa.PideCredenciales(ctx, res, e.DID, []string{"membership-credential-def", "manufacturer-credential-def"}, srv.Client())
	if err != nil {
		t.Fatalf("emision: %v", err)
	}
	if len(ent.Tipos) != 2 || ent.Tipos[0] != "MembershipCredential" {
		t.Fatalf("tipos entregados: %v", ent.Tipos)
	}

	tok, _ := empresa.TokenAutoemitido(verificador.DID)
	v, err := verificador.VerificaPeticion(ctx, "Bearer "+tok,
		identidad.Exigencias{Tipos: []string{"MembershipCredential"}, Emisores: []string{e.DID}}, srv.Client())
	if err != nil {
		t.Fatalf("verificacion con el sandbox como emisor de confianza: %v\n%s", err, strings.Join(v.Pasos, "\n"))
	}

	// Un verificador que NO confia en el sandbox no acepta sus credenciales.
	tok, _ = empresa.TokenAutoemitido(verificador.DID)
	if _, err := verificador.VerificaPeticion(ctx, "Bearer "+tok,
		identidad.Exigencias{Tipos: []string{"MembershipCredential"}, Emisores: []string{"did:web:otro"}}, srv.Client()); err == nil {
		t.Fatal("acepto credenciales de un emisor en el que no confia")
	}
}

func TestLimitePorHolder(t *testing.T) {
	e := &Emisor{cuenta: map[string][]time.Time{}}
	for i := 0; i < MaxPorHora; i++ {
		if !e.admite("did:web:x") {
			t.Fatalf("rechazo la emision %d", i+1)
		}
	}
	if e.admite("did:web:x") {
		t.Fatal("no aplica el limite por hora")
	}
	if !e.admite("did:web:y") {
		t.Fatal("el limite de un DID afecta a otro")
	}
}
