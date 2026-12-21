package recurring

import (
	"github.com/go-chi/chi/v5"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

// Routes returns the /api/v1/budget/recurring routes. The budget module
// already requires a session; writes also need owner or editor.
func Routes(svc *Service) chi.Router {
	h := handlers{svc: svc}
	r := chi.NewRouter()
	r.Get("/", httpx.H(h.list))
	r.Get("/pending", httpx.H(h.pending))
	r.With(auth.CanWrite).Post("/", httpx.H(h.create))
	r.With(auth.CanWrite).Patch("/{id}", httpx.H(h.update))
	r.With(auth.CanWrite).Delete("/{id}", httpx.H(h.delete))
	r.With(auth.CanWrite).Post("/{id}/pause", httpx.H(h.pause))
	r.With(auth.CanWrite).Post("/{id}/resume", httpx.H(h.resume))
	r.With(auth.CanWrite).Post("/occurrences/{id}/confirm", httpx.H(h.confirm))
	r.With(auth.CanWrite).Post("/occurrences/{id}/skip", httpx.H(h.skip))
	return r
}
