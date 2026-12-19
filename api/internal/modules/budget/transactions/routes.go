package transactions

import (
	"github.com/go-chi/chi/v5"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

// Routes returns the /api/v1/budget/transactions routes. The budget module
// already requires a session; writes also need owner or editor.
func Routes(svc *Service) chi.Router {
	h := handlers{svc: svc}
	r := chi.NewRouter()
	r.Get("/", httpx.H(h.list))
	r.Get("/entry-hints", httpx.H(h.entryHints))
	r.Get("/{id}", httpx.H(h.get))
	r.With(auth.CanWrite).Post("/", httpx.H(h.create))
	r.With(auth.CanWrite).Patch("/{id}", httpx.H(h.update))
	r.With(auth.CanWrite).Delete("/{id}", httpx.H(h.delete))
	return r
}
