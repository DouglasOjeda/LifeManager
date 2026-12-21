package overview

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

type handlers struct {
	svc *Service
}

func (h handlers) month(w http.ResponseWriter, r *http.Request) error {
	first, err := ParseMonth(chi.URLParam(r, "month"))
	if err != nil {
		return err
	}
	m, err := h.svc.Month(r.Context(), auth.MustPrincipal(r.Context()).HouseholdID, first)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, m)
	return nil
}

func (h handlers) year(w http.ResponseWriter, r *http.Request) error {
	year, err := ParseYear(chi.URLParam(r, "year"))
	if err != nil {
		return err
	}
	y, err := h.svc.Year(r.Context(), auth.MustPrincipal(r.Context()).HouseholdID, year)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, y)
	return nil
}
