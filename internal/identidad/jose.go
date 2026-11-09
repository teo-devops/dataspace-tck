// SPDX-License-Identifier: Apache-2.0

// Package identidad: el TCK como participante de un espacio de datos con DCP.
//
// Tiene un did:web propio, una clave efimera por ejecucion, un servicio de
// credenciales (Credential Service) con su cartera, y sabe pedir credenciales a
// un emisor por el Credential Issuance Protocol. Nada de esto sobrevive a la
// ejecucion: la clave, el DID y las credenciales mueren con ella.
//
// Solo biblioteca estandar: JOSE lo justo para ES256 (lo que firma el TCK) y
// ES256/EdDSA (lo que verifica de otros).
package identidad

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

var b64 = base64.RawURLEncoding

// Clave de firma del TCK: P-256, ES256.
type Clave struct {
	priv *ecdsa.PrivateKey
}

func NuevaClave() (*Clave, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Clave{priv: k}, nil
}

// JWK publica, para el documento DID.
func (c *Clave) JWK() map[string]string {
	b, _ := c.priv.PublicKey.ECDH()
	raw := b.Bytes() // 0x04 || X || Y
	return map[string]string{
		"kty": "EC", "crv": "P-256",
		"x": b64.EncodeToString(raw[1:33]), "y": b64.EncodeToString(raw[33:65]),
	}
}

// Firma un JWT ES256 con la cabecera y los claims dados.
func (c *Clave) Firma(kid string, claims map[string]any) (string, error) {
	cab, _ := json.Marshal(map[string]string{"alg": "ES256", "typ": "JWT", "kid": kid})
	cue, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	entrada := b64.EncodeToString(cab) + "." + b64.EncodeToString(cue)
	h := sha256.Sum256([]byte(entrada))
	r, s, err := ecdsa.Sign(rand.Reader, c.priv, h[:])
	if err != nil {
		return "", err
	}
	firma := make([]byte, 64)
	r.FillBytes(firma[:32])
	s.FillBytes(firma[32:])
	return entrada + "." + b64.EncodeToString(firma), nil
}

// JWT decodificado. Decodificar no es verificar: Verifica lo hace.
type JWT struct {
	Cabecera map[string]any
	Claims   map[string]any
	entrada  string
	firma    []byte
}

func (j *JWT) Kid() string { s, _ := j.Cabecera["kid"].(string); return s }
func (j *JWT) Alg() string { s, _ := j.Cabecera["alg"].(string); return s }
func (j *JWT) Cadena(k string) string {
	s, _ := j.Claims[k].(string)
	return s
}

// Audiencia: `aud` puede ser una cadena o una lista.
func (j *JWT) Audiencia() []string {
	switch v := j.Claims["aud"].(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func Decodifica(token string) (*JWT, error) {
	partes := strings.Split(strings.TrimSpace(token), ".")
	if len(partes) != 3 {
		return nil, errors.New("not a compact JWS (three parts)")
	}
	j := &JWT{entrada: partes[0] + "." + partes[1]}
	for i, dst := range []*map[string]any{&j.Cabecera, &j.Claims} {
		b, err := b64.DecodeString(partes[i])
		if err != nil {
			return nil, fmt.Errorf("part %d is not base64url: %w", i, err)
		}
		if err := json.Unmarshal(b, dst); err != nil {
			return nil, fmt.Errorf("part %d is not JSON: %w", i, err)
		}
	}
	f, err := b64.DecodeString(partes[2])
	if err != nil {
		return nil, fmt.Errorf("signature is not base64url: %w", err)
	}
	j.firma = f
	return j, nil
}

// Verifica la firma con una clave publica (ECDSA P-256 o Ed25519).
func (j *JWT) Verifica(pub crypto.PublicKey) error {
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if j.Alg() != "ES256" || len(j.firma) != 64 {
			return fmt.Errorf("alg %s with an EC P-256 key", j.Alg())
		}
		h := sha256.Sum256([]byte(j.entrada))
		r, s := new(big.Int).SetBytes(j.firma[:32]), new(big.Int).SetBytes(j.firma[32:])
		if !ecdsa.Verify(k, h[:], r, s) {
			return errors.New("invalid ES256 signature")
		}
		return nil
	case ed25519.PublicKey:
		if j.Alg() != "EdDSA" && j.Alg() != "Ed25519" {
			return fmt.Errorf("alg %s with an Ed25519 key", j.Alg())
		}
		if !ed25519.Verify(k, []byte(j.entrada), j.firma) {
			return errors.New("invalid EdDSA signature")
		}
		return nil
	}
	return fmt.Errorf("unsupported key type: %T", pub)
}

// ClaveDeJWK interpreta una JWK publica EC P-256 u OKP Ed25519.
func ClaveDeJWK(jwk map[string]any) (crypto.PublicKey, error) {
	s := func(k string) []byte {
		v, _ := jwk[k].(string)
		b, _ := b64.DecodeString(v)
		return b
	}
	switch jwk["kty"] {
	case "EC":
		if jwk["crv"] != "P-256" {
			return nil, fmt.Errorf("unsupported curve %v", jwk["crv"])
		}
		x, y := s("x"), s("y")
		if len(x) != 32 || len(y) != 32 {
			return nil, errors.New("EC JWK with wrong-size x/y")
		}
		pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
		if !pub.Curve.IsOnCurve(pub.X, pub.Y) {
			return nil, errors.New("the JWK point is not on the curve")
		}
		return pub, nil
	case "OKP":
		if jwk["crv"] != "Ed25519" {
			return nil, fmt.Errorf("unsupported curve %v", jwk["crv"])
		}
		x := s("x")
		if len(x) != ed25519.PublicKeySize {
			return nil, errors.New("Ed25519 JWK of wrong size")
		}
		return ed25519.PublicKey(x), nil
	}
	return nil, fmt.Errorf("unsupported kty %v", jwk["kty"])
}

func Aleatorio(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b64.EncodeToString(b)
}
