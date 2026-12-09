package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const issuer = "bloomy-account"

func setup(t *testing.T) (*Verifier, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(jwks.Close)
	v, err := NewVerifier(context.Background(), issuer, jwks.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return v, key
}

func token(t *testing.T, key *rsa.PrivateKey, iss string, exp time.Duration, role string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": iss, "sub": "user-1", "role": role,
		"exp": time.Now().Add(exp).Unix(),
	})
	tok.Header["kid"] = "k1"
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func call(v *Verifier, bearer string, roles ...string) int {
	h := v.Require(roles...)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := FromContext(r.Context())
		if id.UserID != "user-1" {
			w.WriteHeader(500)
		}
	}))
	req := httptest.NewRequest("GET", "/", nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestStatusCodes(t *testing.T) {
	v, key := setup(t)
	cases := []struct {
		name   string
		bearer string
		roles  []string
		want   int
	}{
		{"no token", "", nil, 401},
		{"garbage", "abc.def.ghi", nil, 401},
		{"expired", token(t, key, issuer, -time.Minute, "buyer"), nil, 401},
		{"wrong issuer", token(t, key, "evil", time.Minute, "buyer"), nil, 401},
		{"valid, no role required", token(t, key, issuer, time.Minute, "admin"), nil, 200},
		{"valid buyer", token(t, key, issuer, time.Minute, "buyer"), []string{"buyer"}, 200},
		{"florist on buyer route", token(t, key, issuer, time.Minute, "florist"), []string{"buyer"}, 403},
		{"one of several roles", token(t, key, issuer, time.Minute, "admin"), []string{"florist", "admin"}, 200},
		{"no role claim", token(t, key, issuer, time.Minute, ""), nil, 401},
	}
	for _, c := range cases {
		if got := call(v, c.bearer, c.roles...); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestTokenSignedWithAnotherKeyIsRejected(t *testing.T) {
	v, _ := setup(t)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	if got := call(v, token(t, other, issuer, time.Minute, "buyer")); got != 401 {
		t.Fatalf("got %d", got)
	}
}

func TestHasRole(t *testing.T) {
	id := Identity{UserID: "u", Role: "florist"}
	if !id.HasRole("admin", "florist") || id.HasRole("buyer") {
		t.Fatal("HasRole is wrong")
	}
}
