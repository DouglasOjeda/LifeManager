package overview

import (
	"github.com/go-chi/chi/v5"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

// Routes returns the /api/v1/budget/months routes. The budget module
// already requires a session; every role can read.
func Routes(svc *Service) chi.Router {
	h := handlers{svc: svc}
	r := chi.NewRouter()
	r.Get("/{month}", httpx.H(h.month))
	return r
}

// YearRoutes returns the /api/v1/budget/years routes (the year view). Like
// Routes, every role can read.
func YearRoutes(svc *Service) chi.Router {
	h := handlers{svc: svc}
	r := chi.NewRouter()
	r.Get("/{year}", httpx.H(h.year))
	return r
}
