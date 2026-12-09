// Package keys holds the RSA key Account signs JWTs with (RS256) and publishes
// the public part as JWKS, so Catalog, Order and Payment can check tokens
// themselves (pkg/auth).
//
// The key comes from JWT_PRIVATE_KEY (PEM, PKCS#8 or PKCS#1; "\n" may be written
// as the two characters \ and n in .env). Without it a key is generated at start:
// fine for development, but tokens stop working after a restart of Account.
package keys

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Key is the signing key and its id (the "kid" header of every token).
type Key struct {
	Private   *rsa.PrivateKey
	ID        string
	Generated bool // true when no key was configured and a temporary one was made
}

// Load parses a PEM private key, or generates a 2048-bit key when pemText is empty.
func Load(pemText string) (*Key, error) {
	if strings.TrimSpace(pemText) == "" {
		pk, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, fmt.Errorf("generate key: %w", err)
		}
		return newKey(pk, true), nil
	}
	block, _ := pem.Decode([]byte(strings.ReplaceAll(pemText, `\n`, "\n")))
	if block == nil {
		return nil, errors.New("JWT_PRIVATE_KEY is not a PEM block")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		pk, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("JWT_PRIVATE_KEY must be an RSA key")
		}
		return newKey(pk, false), nil
	}
	pk, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse JWT_PRIVATE_KEY: %w", err)
	}
	return newKey(pk, false), nil
}

func newKey(pk *rsa.PrivateKey, generated bool) *Key {
	sum := sha256.Sum256(pk.N.Bytes())
	return &Key{Private: pk, ID: hex.EncodeToString(sum[:8]), Generated: generated}
}

type jwk struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// JWKS is the JSON served on GET /.well-known/jwks.json (internal port 8081).
func (k *Key) JWKS() []byte {
	b64 := base64.RawURLEncoding.EncodeToString
	body, _ := json.Marshal(map[string][]jwk{"keys": {{
		Kty: "RSA", Use: "sig", Alg: "RS256", Kid: k.ID,
		N: b64(k.Private.N.Bytes()),
		E: b64(big.NewInt(int64(k.Private.E)).Bytes()),
	}}})
	return body
}
