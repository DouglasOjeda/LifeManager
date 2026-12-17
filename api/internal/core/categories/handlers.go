package categories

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
	Items []Parent `json:"items"`
}

// createRequest has no kind on purpose: a subcategory takes its parent's.
// A body with "kind" is rejected as an unknown field.
type createRequest struct {
	Name       string           `json:"name"`
	ParentID   uuid.UUID        `json:"parent_id"`
	PlanPeriod store.PlanPeriod `json:"plan_period"`
}

// updateRequest is a PATCH body: a missing field is kept. No field can be
// null.
type updateRequest struct {
	Name       httpx.Optional[string]           `json:"name"`
	ParentID   httpx.Optional[uuid.UUID]        `json:"parent_id"`
	PlanPeriod httpx.Optional[store.PlanPeriod] `json:"plan_period"`
	SortOrder  httpx.Optional[int32]            `json:"sort_order"`
}

func householdID(r *http.Request) uuid.UUID {
	return auth.MustPrincipal(r.Context()).HouseholdID
}

// categoryID reads {id} from the path. A malformed id is a 404, the same as
// an id that is not in the household.
func categoryID(r *http.Request) (uuid.UUID, error) {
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
	c, err := h.svc.Create(r.Context(), householdID(r), CreateParams(req))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
	return nil
}

func (h handlers) update(w http.ResponseWriter, r *http.Request) error {
	id, err := categoryID(r)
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
	if req.ParentID.Set {
		if req.ParentID.Null {
			fields["parent_id"] = "cannot be null"
		}
		p.ParentID = &req.ParentID.Value
	}
	if req.PlanPeriod.Set {
		if req.PlanPeriod.Null {
			fields["plan_period"] = "cannot be null"
		}
		p.PlanPeriod = &req.PlanPeriod.Value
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

	c, err := h.svc.Update(r.Context(), householdID(r), id, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}

func (h handlers) archive(w http.ResponseWriter, r *http.Request) error {
	return h.byID(w, r, h.svc.Archive)
}

func (h handlers) unarchive(w http.ResponseWriter, r *http.Request) error {
	return h.byID(w, r, h.svc.Unarchive)
}

// byID runs a service call that takes only the household and the {id} from
// the path, and writes the category it returns.
func (h handlers) byID(w http.ResponseWriter, r *http.Request, call func(context.Context, uuid.UUID, uuid.UUID) (Category, error)) error {
	id, err := categoryID(r)
	if err != nil {
		return err
	}
	c, err := call(r.Context(), householdID(r), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}
