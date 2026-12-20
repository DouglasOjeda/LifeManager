package plan

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
)

type handlers struct {
	svc *Service
}

// setRequest is a PUT body: exactly one field must be sent. A field sent
// as null counts as not sent.
type setRequest struct {
	EveryMonth *int64  `json:"every_month"`
	Months     []int64 `json:"months"`
	Yearly     *int64  `json:"yearly"`
}

type copyResponse struct {
	Copied int64 `json:"copied"`
}

type yearsResponse struct {
	Items []int16 `json:"items"`
}

func householdID(r *http.Request) uuid.UUID {
	return auth.MustPrincipal(r.Context()).HouseholdID
}

// pathYear reads a year from the path. Anything that is not a year from
// MinYear to MaxYear is a 400 naming the parameter.
func pathYear(r *http.Request, name string) (int16, error) {
	n, err := strconv.Atoi(chi.URLParam(r, name))
	if err != nil {
		n = 0
	}
	if err := CheckYear(name, n); err != nil {
		return 0, err
	}
	return int16(n), nil //nolint:gosec // G115: CheckYear bounds n to 2000..2100
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) error {
	year, err := pathYear(r, "year")
	if err != nil {
		return err
	}
	p, err := h.svc.Get(r.Context(), householdID(r), year)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (h handlers) set(w http.ResponseWriter, r *http.Request) error {
	year, err := pathYear(r, "year")
	if err != nil {
		return err
	}
	// A malformed id is a 404, the same as an id not in the household.
	categoryID, err := uuid.Parse(chi.URLParam(r, "category_id"))
	if err != nil {
		return errCategoryNotFound
	}
	var req setRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	c, err := h.svc.Set(r.Context(), householdID(r), year, categoryID, SetParams(req))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}

func (h handlers) copy(w http.ResponseWriter, r *http.Request) error {
	year, err := pathYear(r, "year")
	if err != nil {
		return err
	}
	fromYear, err := pathYear(r, "from_year")
	if err != nil {
		return err
	}
	overwrite := false
	if v := r.URL.Query().Get("overwrite"); v != "" {
		if overwrite, err = strconv.ParseBool(v); err != nil {
			return httpx.ValidationError{
				Message: "overwrite must be true or false",
				Fields:  map[string]string{"overwrite": "must be true or false"},
			}
		}
	}
	n, err := h.svc.Copy(r.Context(), householdID(r), year, fromYear, overwrite)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, copyResponse{Copied: n})
	return nil
}

func (h handlers) years(w http.ResponseWriter, r *http.Request) error {
	years, err := h.svc.Years(r.Context(), householdID(r))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, yearsResponse{Items: years})
	return nil
}
