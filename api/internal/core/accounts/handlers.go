package accounts

import (
	"context"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

type handlers struct {
	svc *Service
}

type listResponse struct {
	Items []Account `json:"items"`
}

type createRequest struct {
	Name  string                     `json:"name"`
	Type  store.FinancialAccountType `json:"type"`
	Last4 *string                    `json:"last4"`
}

// updateRequest is a PATCH body: a missing field is kept. last4 null clears
// it; the other fields cannot be null.
type updateRequest struct {
	Name      httpx.Optional[string]                     `json:"name"`
	Type      httpx.Optional[store.FinancialAccountType] `json:"type"`
	Last4     httpx.Optional[string]                     `json:"last4"`
	SortOrder httpx.Optional[int32]                      `json:"sort_order"`
}

func householdID(r *http.Request) uuid.UUID {
	return auth.MustPrincipal(r.Context()).HouseholdID
}

// accountID reads {id} from the path. A malformed id is a 404, the same as
// an id that is not in the household.
func accountID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, errNotFound
	}
	return id, nil
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) error {
	include := false
	if v := r.URL.Query().Get("include_archived"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return httpx.ValidationError{
				Message: "include_archived must be true or false",
				Fields:  map[string]string{"include_archived": "must be true or false"},
			}
		}
		include = b
	}
	items, err := h.svc.List(r.Context(), householdID(r), include)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, listResponse{Items: items})
	return nil
}

func (h handlers) create(w http.ResponseWriter, r *http.Request) error {
	var req createRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	a, err := h.svc.Create(r.Context(), householdID(r), CreateParams(req))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, a)
	return nil
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) error {
	return h.byID(w, r, h.svc.Get)
}

func (h handlers) update(w http.ResponseWriter, r *http.Request) error {
	id, err := accountID(r)
	if err != nil {
		return err
	}
	var req updateRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}

	var p UpdateParams
	fields := map[string]string{}
	if req.Name.Set {
		if req.Name.Null {
			fields["name"] = "required"
		}
		p.Name = &req.Name.Value
	}
	if req.Type.Set {
		if req.Type.Null {
			fields["type"] = "required"
		}
		p.Type = &req.Type.Value
	}
	if req.Last4.Set {
		// null and "" both clear it.
		p.Last4 = &req.Last4.Value
	}
	if req.SortOrder.Set {
		if req.SortOrder.Null {
			fields["sort_order"] = "cannot be null"
		}
		p.SortOrder = &req.SortOrder.Value
	}
	if len(fields) > 0 {
		return validationError(fields)
	}

	a, err := h.svc.Update(r.Context(), householdID(r), id, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, a)
	return nil
}

func (h handlers) archive(w http.ResponseWriter, r *http.Request) error {
	return h.byID(w, r, h.svc.Archive)
}

func (h handlers) unarchive(w http.ResponseWriter, r *http.Request) error {
	return h.byID(w, r, h.svc.Unarchive)
}

// byID runs a service call that takes only the household and the {id} from
// the path, and writes the account it returns.
func (h handlers) byID(w http.ResponseWriter, r *http.Request, call func(context.Context, uuid.UUID, uuid.UUID) (Account, error)) error {
	id, err := accountID(r)
	if err != nil {
		return err
	}
	a, err := call(r.Context(), householdID(r), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, a)
	return nil
}
