package transactions

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

type handlers struct {
	svc *Service
}

// createRequest is a POST body. amount_cents is positive; the server sets
// the sign. category_id and account_id are read as strings and parsed by
// parseID, so a malformed UUID is a 400 that names the field.
type createRequest struct {
	OccurredOn    string `json:"occurred_on"`
	AmountCents   int64  `json:"amount_cents"`
	CategoryID    string `json:"category_id"`
	AccountID     string `json:"account_id"`
	Description   string `json:"description"`
	Notes         string `json:"notes"`
	IsRefund      bool   `json:"is_refund"`
	OriginalCents *int64 `json:"original_cents"`
}

// updateRequest is a PATCH body: a missing field is kept. Only
// original_cents can be null, which clears it.
type updateRequest struct {
	OccurredOn    httpx.Optional[string] `json:"occurred_on"`
	AmountCents   httpx.Optional[int64]  `json:"amount_cents"`
	CategoryID    httpx.Optional[string] `json:"category_id"`
	AccountID     httpx.Optional[string] `json:"account_id"`
	Description   httpx.Optional[string] `json:"description"`
	Notes         httpx.Optional[string] `json:"notes"`
	IsRefund      httpx.Optional[bool]   `json:"is_refund"`
	OriginalCents httpx.Optional[int64]  `json:"original_cents"`
}

func principal(r *http.Request) auth.Principal {
	return auth.MustPrincipal(r.Context())
}

// transactionID reads {id} from the path. A malformed id is a 404, the
// same as an id that is not in the household.
func transactionID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, errNotFound
	}
	return id, nil
}

// parseID parses a UUID from the body or query. "" is uuid.Nil (missing);
// anything else that is not a UUID is recorded in fields under name.
func parseID(s, name string, fields map[string]string) uuid.UUID {
	if s == "" {
		return uuid.Nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		fields[name] = "must be a UUID"
	}
	return id
}

func validationError(fields map[string]string) error {
	return httpx.ValidationError{Message: "some fields are not valid", Fields: fields}
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) error {
	p, err := parseListQuery(r.URL.Query())
	if err != nil {
		return err
	}
	res, err := h.svc.List(r.Context(), principal(r).HouseholdID, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

// parseListQuery reads the list filters from the query string. month
// (2026-12) and from/to (2026-12-01) are the two ways to pick dates; they
// cannot be mixed.
func parseListQuery(q url.Values) (ListParams, error) {
	var p ListParams
	fields := map[string]string{}

	parseDate := func(name, layout, hint string) *time.Time {
		v := q.Get(name)
		if v == "" {
			return nil
		}
		t, err := time.Parse(layout, v)
		if err != nil {
			fields[name] = "must look like " + hint
			return nil
		}
		return &t
	}
	nullID := func(name string) uuid.NullUUID {
		id := parseID(q.Get(name), name, fields)
		return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil}
	}

	if q.Get("month") != "" {
		if q.Get("from") != "" || q.Get("to") != "" {
			fields["month"] = "use month or from/to, not both"
		} else if m := parseDate("month", "2006-01", "2026-12"); m != nil {
			last := m.AddDate(0, 1, -1)
			p.From, p.To = m, &last
		}
	} else {
		p.From = parseDate("from", time.DateOnly, "2026-12-01")
		p.To = parseDate("to", time.DateOnly, "2026-12-31")
	}

	p.CategoryID = nullID("category_id")
	p.ParentID = nullID("parent_id")
	p.AccountID = nullID("account_id")

	switch k := store.CategoryKind(q.Get("kind")); k {
	case "":
	case store.CategoryKindExpense, store.CategoryKindIncome:
		p.Kind = store.NullCategoryKind{CategoryKind: k, Valid: true}
	default:
		fields["kind"] = "must be expense or income"
	}

	switch pp := store.PlanPeriod(q.Get("plan_period")); pp {
	case "":
	case store.PlanPeriodMonthly, store.PlanPeriodYearly:
		p.PlanPeriod = store.NullPlanPeriod{PlanPeriod: pp, Valid: true}
	default:
		fields["plan_period"] = "must be monthly or yearly"
	}

	if v := q.Get("discounted"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			fields["discounted"] = "must be true or false"
		}
		p.Discounted = b
	}

	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxLimit {
			fields["limit"] = "must be a number from 1 to " + strconv.Itoa(MaxLimit)
		}
		p.Limit = n
	}

	if v := q.Get("cursor"); v != "" {
		c, err := DecodeCursor(v)
		if err != nil {
			fields["cursor"] = "not a valid cursor"
		} else {
			p.Cursor = &c
		}
	}

	if len(fields) > 0 {
		return ListParams{}, validationError(fields)
	}
	return p, nil
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) error {
	id, err := transactionID(r)
	if err != nil {
		return err
	}
	t, err := h.svc.Get(r.Context(), principal(r).HouseholdID, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, t)
	return nil
}

func (h handlers) create(w http.ResponseWriter, r *http.Request) error {
	var req createRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	fields := map[string]string{}
	p := CreateParams{
		OccurredOn:    req.OccurredOn,
		AmountCents:   req.AmountCents,
		CategoryID:    parseID(req.CategoryID, "category_id", fields),
		AccountID:     parseID(req.AccountID, "account_id", fields),
		Description:   req.Description,
		Notes:         req.Notes,
		IsRefund:      req.IsRefund,
		OriginalCents: req.OriginalCents,
	}
	if len(fields) > 0 {
		return validationError(fields)
	}
	pr := principal(r)
	t, err := h.svc.Create(r.Context(), pr.HouseholdID, pr.UserID, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, t)
	return nil
}

func (h handlers) update(w http.ResponseWriter, r *http.Request) error {
	id, err := transactionID(r)
	if err != nil {
		return err
	}
	var req updateRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}

	var p UpdateParams
	fields := map[string]string{}
	notNull := func(name string, set, null bool) bool {
		if set && null {
			fields[name] = "cannot be null"
		}
		return set && !null
	}
	if notNull("occurred_on", req.OccurredOn.Set, req.OccurredOn.Null) {
		p.OccurredOn = &req.OccurredOn.Value
	}
	if notNull("amount_cents", req.AmountCents.Set, req.AmountCents.Null) {
		p.AmountCents = &req.AmountCents.Value
	}
	if notNull("category_id", req.CategoryID.Set, req.CategoryID.Null) {
		c := parseID(req.CategoryID.Value, "category_id", fields)
		p.CategoryID = &c
	}
	if notNull("account_id", req.AccountID.Set, req.AccountID.Null) {
		a := parseID(req.AccountID.Value, "account_id", fields)
		p.AccountID = &a
	}
	if notNull("description", req.Description.Set, req.Description.Null) {
		p.Description = &req.Description.Value
	}
	if notNull("notes", req.Notes.Set, req.Notes.Null) {
		p.Notes = &req.Notes.Value
	}
	if notNull("is_refund", req.IsRefund.Set, req.IsRefund.Null) {
		p.IsRefund = &req.IsRefund.Value
	}
	if req.OriginalCents.Set {
		if req.OriginalCents.Null {
			p.ClearOriginal = true
		} else {
			p.OriginalCents = &req.OriginalCents.Value
		}
	}
	if len(fields) > 0 {
		return validationError(fields)
	}

	t, err := h.svc.Update(r.Context(), principal(r).HouseholdID, id, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, t)
	return nil
}

func (h handlers) delete(w http.ResponseWriter, r *http.Request) error {
	id, err := transactionID(r)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(r.Context(), principal(r).HouseholdID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h handlers) entryHints(w http.ResponseWriter, r *http.Request) error {
	kind := store.CategoryKindExpense
	switch k := store.CategoryKind(r.URL.Query().Get("kind")); k {
	case "":
	case store.CategoryKindExpense, store.CategoryKindIncome:
		kind = k
	default:
		return validationError(map[string]string{"kind": "must be expense or income"})
	}
	hints, err := h.svc.EntryHints(r.Context(), principal(r).HouseholdID, kind)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, hints)
	return nil
}
