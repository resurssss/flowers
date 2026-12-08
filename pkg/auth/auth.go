// Package auth checks Keycloak JWTs on the public port (sections 4.2 and 4.11
// of the board).
//
// The token signature is verified with the keys from KEYCLOAK_JWKS_URL (the
// internal address, keycloak:8080), the issuer must equal KEYCLOAK_ISSUER (the
// external address, so iss is the same for every client). The aud claim is not
// checked: by default Keycloak sets it to "account". Roles come from
// realm_access.roles.
//
// Roles are checked per route, the owner of an object (user_id from the token)
// is checked by the handler: see Identity.UserID.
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

	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/httpx"
)

// Identity is who makes the request.
type Identity struct {
	UserID   string // sub claim; owner of orders
	Username string // preferred_username
	Roles    []string
}

// HasRole reports whether the user has at least one of the roles.
func (i Identity) HasRole(roles ...string) bool {
	for _, r := range roles {
		if slices.Contains(i.Roles, r) {
			return true
		}
	}
	return false
}

// Highest returns the most senior role: admin, florist, courier, buyer.
// Staff also have buyer (it is a default role), so the SPA opens the section of
// the highest one (section 4.8).
func (i Identity) Highest() string {
	for _, r := range []string{domain.RoleAdmin, domain.RoleFlorist, domain.RoleCourier, domain.RoleBuyer} {
		if slices.Contains(i.Roles, r) {
			return r
		}
	}
	return ""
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
	PreferredUsername string `json:"preferred_username"`
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
}

// Verifier validates tokens.
type Verifier struct {
	issuer string
	keys   keyfunc.Keyfunc
	parser *jwt.Parser
}

// NewVerifier loads the signing keys. Keycloak needs 30-60 s to start, so a
// failed load is retried until it works, up to timeout (or until ctx ends).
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
	return &Verifier{
		issuer: issuer,
		keys:   keys,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{"RS256"}),
			jwt.WithIssuer(issuer),
			jwt.WithExpirationRequired(),
			jwt.WithLeeway(5*time.Second),
		),
	}, nil
}

// Verify checks a raw token and returns who it belongs to.
func (v *Verifier) Verify(raw string) (Identity, error) {
	var c claims
	tok, err := v.parser.ParseWithClaims(raw, &c, v.keys.Keyfunc)
	if err != nil {
		return Identity{}, err
	}
	if !tok.Valid || c.Subject == "" {
		return Identity{}, errors.New("invalid token")
	}
	return Identity{UserID: c.Subject, Username: c.PreferredUsername, Roles: c.RealmAccess.Roles}, nil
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
