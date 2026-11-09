// SPDX-License-Identifier: Apache-2.0

package sumidero

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSumidero(t *testing.T) {
	s := Nuevo("s1", "tok", "provider-backend")
	srv := httptest.NewServer(s)
	defer srv.Close()
	envia := func(token, cuerpo string) int {
		req, _ := http.NewRequest(http.MethodPost, srv.URL, strings.NewReader(cuerpo))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if st := envia("", "x"); st != http.StatusUnauthorized {
		t.Fatalf("sin token: %d", st)
	}
	if st := envia("otro", "x"); st != http.StatusUnauthorized {
		t.Fatalf("token ajeno: %d", st)
	}
	if st := envia("tok", "hola desde provider-backend"); st != http.StatusNoContent {
		t.Fatalf("con token: %d", st)
	}
	s.Cierra()
	if st := envia("tok", "tarde"); st != http.StatusGone {
		t.Fatalf("tras cerrar: %d", st)
	}
	ls := s.Llegadas()
	if len(ls) != 4 {
		t.Fatalf("llegadas: %d", len(ls))
	}
	if ok := ls[2]; ok.Error != "" || ok.Resultado.Bytes != 27 || !ok.Resultado.Contiene || ok.Resultado.SHA256 == "" {
		t.Fatalf("envio valido mal verificado: %+v", ok)
	}
	if ls[3].Error == "" {
		t.Fatal("el envio tras cerrar no quedo anotado como error")
	}
}
