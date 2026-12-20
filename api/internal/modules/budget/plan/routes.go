package plan

import (
	"github.com/go-chi/chi/v5"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

// Routes returns the /api/v1/budget/plans routes. The budget module
// already requires a session; writes also need owner or editor.
func Routes(svc *Service) chi.Router {
	h := handlers{svc: svc}
	r := chi.NewRouter()
	// chi matches the fixed /years before the /{year} pattern.
	r.Get("/years", httpx.H(h.years))
	r.Get("/{year}", httpx.H(h.get))
	r.With(auth.CanWrite).Put("/{year}/categories/{category_id}", httpx.H(h.set))
	r.With(auth.CanWrite).Post("/{year}/copy-from/{from_year}", httpx.H(h.copy))
	return r
}
