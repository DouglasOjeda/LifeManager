// Package server builds the HTTP router: platform middleware, the /api/v1
// tree and the routes every module mounts into.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/accounts"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// healthTimeout bounds the health check's DB ping so a hung database
// answers 503 quickly instead of hanging the check.
const healthTimeout = 2 * time.Second

// Deps is everything handlers need. Later tickets add services here.
type Deps struct {
	Pool       *pgxpool.Pool
	Queries    *store.Queries
	Config     config.Config
	Logger     *slog.Logger
	Auth       *auth.Service
	Accounts   *accounts.Service
	Categories *categories.Service
	// Clock says what "today" is, in APP_TIMEZONE.
	Clock clock.Clock
}

// NewRouter returns the app's HTTP handler.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		clientIP(d.Config.IsProd()),
		httpx.RequestLogger(d.Logger),
		httpx.Recoverer(d.Logger),
	)
	r.NotFound(notFound)
	r.MethodNotAllowed(methodNotAllowed)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(
			httpx.NoStore,
			httpx.OriginVerify(d.Config.OriginVerifySecret),
			httpx.OriginCheck(d.Config.AppOrigin),
			auth.LoadSession(d.Auth),
		)
		r.NotFound(notFound)
		r.MethodNotAllowed(methodNotAllowed)

		r.Get("/health", health(d.Queries))

		r.Mount("/auth", auth.Routes(d.Auth, strings.HasPrefix(d.Config.AppOrigin, "https://")))
		r.Mount("/accounts", accounts.Routes(d.Accounts))
		r.Mount("/categories", categories.Routes(d.Categories))

		// Other core routes mount here too. Modules mount under their own
		// prefix.
		r.Mount("/budget", budget.Routes(budget.Deps{Pool: d.Pool, Queries: d.Queries, Clock: d.Clock}))
	})
	return r
}

// prodProxyHops is the number of proxies in front of the server in prod:
// CloudFront, then Caddy.
const prodProxyHops = 2

// clientIP returns the middleware that works out the client IP, read later
// with middleware.GetClientIP (the login rate limiter keys on it).
//
// Locally nothing sits in front of the server, so it is the TCP peer.
//
// In prod a request goes viewer -> CloudFront -> Caddy -> Go, and
// X-Forwarded-For grows by one entry per hop:
//
//   - CloudFront appends the viewer's IP to whatever the viewer sent.
//   - Caddy trusts that header (trusted_proxies in the Caddyfile) and
//     appends its own peer, the CloudFront edge.
//
// So Go sees "<anything the viewer made up>, <viewer>, <edge>" and the
// client is the second entry from the right. Entries further left come from
// the viewer and are ignored, so they cannot spoof it. A request with fewer
// entries (the deploy health check talks to the container directly) gets no
// client IP rather than a wrong one.
//
// Requests that skip CloudFront and hit Caddy directly could fake this, but
// OriginVerify rejects every /api request without CloudFront's secret
// header before any handler reads the IP. Never use chi's RealIP: it trusts
// the leftmost value, which the client controls.
func clientIP(prod bool) func(http.Handler) http.Handler {
	if prod {
		return middleware.ClientIPFromXFFTrustedProxies(prodProxyHops)
	}
	return middleware.ClientIPFromRemoteAddr
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, httpx.ErrNotFound)
}

func methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, httpx.ErrMethodNotAllowed)
}

// health answers {"status":"ok"} when the database responds, and 503
// {"status":"db_unavailable"} when it does not.
func health(q *store.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		if _, err := q.Ping(ctx); err != nil {
			slog.WarnContext(r.Context(), "health check: database unavailable",
				"err", err, "request_id", middleware.GetReqID(r.Context()))
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db_unavailable"})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}
