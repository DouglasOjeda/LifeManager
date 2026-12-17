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
}

// NewRouter returns the app's HTTP handler.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		// Client IP from the TCP peer only, read with middleware.GetClientIP.
		// chi's RealIP trusts any X-Forwarded-For a client sends, so it is
		// spoofable. Once prod is CloudFront -> Caddy -> Go (ticket 016),
		// switch to ClientIPFromHeader / ClientIPFromXFFTrustedProxies with
		// the header that setup really sets, before ticket 007's per IP
		// login rate limit relies on it.
		middleware.ClientIPFromRemoteAddr,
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
		// prefix:
		//   r.Mount("/budget", budget.Routes(deps))
	})
	return r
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
