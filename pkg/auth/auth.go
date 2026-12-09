// Package auth checks the JWTs issued by the Account service (sections 4 and 7
// of the board).
//
// Account signs the token with RS256 and publishes the public keys on its
// internal port: JWKS_URL = http://account:8081/.well-known/jwks.json. Catalog,
// Order and Payment load the keys, cache them and check the signature
// themselves, on every request, with no call to Account. If Account is down,
// tokens that were already issued keep working: the keys stay in the cache.
// Nginx does not check tokens (it cannot without Plus).
//
// Token claims: sub is the user id, role is one of buyer, florist, admin, iss
// must equal JWT_ISSUER, exp is one hour after issue. There is no refresh token
// and no revocation: a token lives until it expires.
//
// Roles are checked per route, the owner of an object (user_id from the token)
// is checked by the handler: see Identity.UserID. Someone else's order is 404.
//
// The token is read only from the Authorization header, also for the SSE
// stream: the site uses fetch there (see package sse).
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"

	"bloomy.local/pkg/httpx"
)

// Identity is who makes the request.
type Identity struct {
	UserID string // sub claim; owner of orders
	Role   string // buyer, florist or admin
}

// HasRole reports whether the user has one of the roles.
func (i Identity) HasRole(roles ...string) bool {
	return slices.Contains(roles, i.Role)
}

type ctxKey struct{}

// FromContext returns the identity put there by Verifier.Authenticate.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)
	return id, ok
}

// WithIdentity is for tests and background jobs that act on behalf of a user.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

type claims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

// Verifier validates tokens.
type Verifier struct {
	keys   jwt.Keyfunc
	parser *jwt.Parser
}

// NewVerifier loads the signing keys from Account. Account may start later than
// the other services, so a failed load is retried until it works, up to timeout
// (or until ctx ends).
func NewVerifier(ctx context.Context, issuer, jwksURL string, timeout time.Duration) (*Verifier, error) {
	deadline := time.Now().Add(timeout)
	var (
		keys keyfunc.Keyfunc
		err  error
	)
	for {
		keys, err = keyfunc.NewDefaultCtx(ctx, []string{jwksURL})
		if err == nil {
			break
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil, fmt.Errorf("load keys from %s: %w", jwksURL, err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return NewVerifierFromKeyfunc(issuer, keys.Keyfunc), nil
}

// NewVerifierFromKeyfunc is for Account itself, which knows its own key and must
// not call its own JWKS endpoint, and for tests.
func NewVerifierFromKeyfunc(issuer string, keys jwt.Keyfunc) *Verifier {
	return &Verifier{
		keys: keys,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"RS256"}),
			jwt.WithIssuer(issuer),
			jwt.WithExpirationRequired(),
			jwt.WithLeeway(5*time.Second),
		),
	}
}

// Verify checks a raw token and returns who it belongs to.
func (v *Verifier) Verify(raw string) (Identity, error) {
	var c claims
	tok, err := v.parser.ParseWithClaims(raw, &c, v.keys)
	if err != nil {
		return Identity{}, err
	}
	if !tok.Valid || c.Subject == "" || c.Role == "" {
		return Identity{}, errors.New("invalid token")
	}
	return Identity{UserID: c.Subject, Role: c.Role}, nil
}

// Authenticate answers 401 without a valid Bearer token and otherwise puts the
// Identity into the request context.
func (v *Verifier) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		raw, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || raw == "" {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "token is missing or expired")
			return
		}
		id, err := v.Verify(raw)
		if err != nil {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "token is missing or expired")
			return
		}
		next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), id)))
	})
}

// RequireRole answers 403 unless the user has one of the roles. Use it after
// Authenticate, or call Verifier.Require.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := FromContext(r.Context())
			if !ok {
				httpx.Error(w, http.StatusUnauthorized, "unauthorized", "token is missing or expired")
				return
			}
			if !id.HasRole(roles...) {
				httpx.Error(w, http.StatusForbidden, "forbidden", "not enough rights")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Require is Authenticate plus RequireRole: mux.Handle("GET /items", v.Require(domain.RoleAdmin)(h)).
// Without roles any signed-in user passes.
func (v *Verifier) Require(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if len(roles) > 0 {
			next = RequireRole(roles...)(next)
		}
		return v.Authenticate(next)
	}
}
