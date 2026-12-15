package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

// CookieName is the session cookie.
const CookieName = "lm_session"

type principalKey struct{}

// LoadSession reads the session cookie and, when it is valid, puts the
// Principal in the request context. A missing or invalid cookie is not an
// error here: the request goes on without a principal, and RequireAuth
// decides. A database failure is a 500, so an outage does not look like a
// logout.
func LoadSession(svc *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(CookieName)
			if err != nil || c.Value == "" {
				next.ServeHTTP(w, r)
				return
			}
			p, err := svc.Authenticate(r.Context(), c.Value)
			switch {
			case errors.Is(err, ErrInvalidSession):
				next.ServeHTTP(w, r)
			case err != nil:
				httpx.WriteError(w, r, err)
			default:
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
			}
		})
	}
}

// RequireAuth answers 401 unless LoadSession found a valid session.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := PrincipalFrom(r.Context()); !ok {
			httpx.WriteError(w, r, httpx.ErrUnauthenticated)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole answers 403 unless the principal has one of roles, and 401
// when there is no principal at all. The role was read from
// household_members on this request, so a role change applies at once.
func RequireRole(roles ...Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				httpx.WriteError(w, r, httpx.ErrUnauthenticated)
				return
			}
			if !slices.Contains(roles, p.Role) {
				httpx.WriteError(w, r, httpx.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CanWrite lets owners and editors through. Every write endpoint uses it.
var CanWrite = RequireRole(Owner, Editor)

// PrincipalFrom returns the logged in user, if any.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// MustPrincipal returns the logged in user and panics if there is none.
// Use it only behind RequireAuth or RequireRole.
func MustPrincipal(ctx context.Context) Principal {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		panic("auth.MustPrincipal: no principal in context (route is missing RequireAuth)")
	}
	return p
}
