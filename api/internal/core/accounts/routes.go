package accounts

import (
	"github.com/go-chi/chi/v5"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

// Routes returns the /api/v1/accounts routes. auth.LoadSession must already
// run on the parent router. Reads need a session; writes need owner or
// editor.
func Routes(svc *Service) chi.Router {
	h := handlers{svc: svc}
	r := chi.NewRouter()
	r.With(auth.RequireAuth).Get("/", httpx.H(h.list))
	r.With(auth.CanWrite).Post("/", httpx.H(h.create))
	r.With(auth.RequireAuth).Get("/{id}", httpx.H(h.get))
	r.With(auth.CanWrite).Patch("/{id}", httpx.H(h.update))
	r.With(auth.CanWrite).Post("/{id}/archive", httpx.H(h.archive))
	r.With(auth.CanWrite).Post("/{id}/unarchive", httpx.H(h.unarchive))
	return r
}
