package keys

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
)

func TestGenerateAndJWKS(t *testing.T) {
	k, err := Load("")
	if err != nil || !k.Generated || len(k.ID) != 16 {
		t.Fatalf("Load: %v %+v", err, k)
	}
	var set struct {
		Keys []map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(k.JWKS(), &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("jwks: %v %s", err, k.JWKS())
	}
	got := set.Keys[0]
	if got["kty"] != "RSA" || got["alg"] != "RS256" || got["kid"] != k.ID || got["e"] != "AQAB" || got["n"] == "" {
		t.Fatalf("jwk: %v", got)
	}
}

func TestLoadPEM(t *testing.T) {
	pk, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(pk)
	text := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	for name, in := range map[string]string{
		"pkcs8":       text,
		"escaped \\n": strings.ReplaceAll(text, "\n", `\n`),
		"pkcs1":       string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(pk)})),
	} {
		k, err := Load(in)
		if err != nil || k.Generated || k.Private.N.Cmp(pk.N) != 0 {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := Load("not a key"); err == nil {
		t.Fatal("garbage must fail")
	}
}
