// SPDX-License-Identifier: Apache-2.0

package datos

import (
	"bytes"
	"io"
	"testing"
)

func TestSinteticoEsDeterministaYDelTamanoPedido(t *testing.T) {
	for _, n := range []int64{0, 1, 31, 32, 33, 1000, 1 << 20} {
		a, _ := NuevoSintetico("semilla", n)
		b, _ := NuevoSintetico("semilla", n)
		ba, _ := io.ReadAll(a)
		bb, _ := io.ReadAll(b)
		if int64(len(ba)) != n {
			t.Fatalf("n=%d: genero %d bytes", n, len(ba))
		}
		if !bytes.Equal(ba, bb) {
			t.Fatalf("n=%d: dos generaciones con la misma semilla difieren", n)
		}
	}
}

func TestOtraSemillaOtroDato(t *testing.T) {
	a, _ := HuellaSintetico("a", 4096)
	b, _ := HuellaSintetico("b", 4096)
	if a == b {
		t.Fatal("semillas distintas dan la misma huella")
	}
}

func TestVerificaCasaConLaHuella(t *testing.T) {
	s, _ := NuevoSintetico("x", 100_000)
	r, err := Verifica(s, "")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := HuellaSintetico("x", 100_000)
	if r.Bytes != 100_000 || r.SHA256 != h {
		t.Fatalf("verificado %d bytes %s; esperado 100000 %s", r.Bytes, r.SHA256, h)
	}
}

func TestVerificaBuscaSoloAlPrincipio(t *testing.T) {
	r, _ := Verifica(bytes.NewBufferString(`{"source":"provider-backend"}`), "provider-backend")
	if !r.Contiene {
		t.Fatal("no encontro el texto")
	}
	lejos := append(bytes.Repeat([]byte{'.'}, 70<<10), []byte("aguja")...)
	r, _ = Verifica(bytes.NewReader(lejos), "aguja")
	if r.Contiene {
		t.Fatal("busco mas alla de los primeros 64 KiB")
	}
}

func TestTamanoFueraDeRango(t *testing.T) {
	if _, err := NuevoSintetico("x", Maximo+1); err == nil {
		t.Fatal("acepto mas de 1 GiB")
	}
}
