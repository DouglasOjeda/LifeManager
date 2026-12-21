package recurring

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

type handlers struct {
	svc *Service
}

// createRequest is a POST body. Ids are read as strings so a malformed
// UUID is a 400 that names the field.
type createRequest struct {
	Name        string  `json:"name"`
	AmountCents int64   `json:"amount_cents"`
	CategoryID  string  `json:"category_id"`
	AccountID   string  `json:"account_id"`
	Cadence     string  `json:"cadence"`
	DayOfMonth  int     `json:"day_of_month"`
	MonthOfYear *int    `json:"month_of_year"`
	Mode        string  `json:"mode"`
	StartsOn    string  `json:"starts_on"`
	EndsOn      *string `json:"ends_on"`
}

// updateRequest is a PATCH body: a missing field is kept. Only
// month_of_year and ends_on can be null, which clears them.
type updateRequest struct {
	Name        httpx.Optional[string] `json:"name"`
	AmountCents httpx.Optional[int64]  `json:"amount_cents"`
	CategoryID  httpx.Optional[string] `json:"category_id"`
	AccountID   httpx.Optional[string] `json:"account_id"`
	Cadence     httpx.Optional[string] `json:"cadence"`
	DayOfMonth  httpx.Optional[int]    `json:"day_of_month"`
	MonthOfYear httpx.Optional[int]    `json:"month_of_year"`
	Mode        httpx.Optional[string] `json:"mode"`
	StartsOn    httpx.Optional[string] `json:"starts_on"`
	EndsOn      httpx.Optional[string] `json:"ends_on"`
}

// confirmRequest is the optional confirm body. A missing or null field
// keeps the rule's value.
type confirmRequest struct {
	AmountCents *int64  `json:"amount_cents"`
	OccurredOn  *string `json:"occurred_on"`
	AccountID   *string `json:"account_id"`
}

type listResponse[T any] struct {
	Items []T `json:"items"`
}

func principal(r *http.Request) auth.Principal {
	return auth.MustPrincipal(r.Context())
}

// pathID reads {id} from the path. A malformed id is notFound, the same as
// an id that is not in the household.
func pathID(r *http.Request, notFound error) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, notFound
	}
	return id, nil
}

// parseID parses a UUID from the body. "" is uuid.Nil (missing); anything
// else that is not a UUID is recorded in fields under name.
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
	rules, err := h.svc.List(r.Context(), principal(r).HouseholdID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, listResponse[Rule]{Items: rules})
	return nil
}

func (h handlers) create(w http.ResponseWriter, r *http.Request) error {
	var req createRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	fields := map[string]string{}
	p := RuleParams{
		Name:        req.Name,
		AmountCents: req.AmountCents,
		CategoryID:  parseID(req.CategoryID, "category_id", fields),
		AccountID:   parseID(req.AccountID, "account_id", fields),
		Cadence:     store.RecurringCadence(req.Cadence),
		DayOfMonth:  req.DayOfMonth,
		MonthOfYear: req.MonthOfYear,
		Mode:        store.RecurringMode(req.Mode),
		StartsOn:    req.StartsOn,
		EndsOn:      req.EndsOn,
	}
	if len(fields) > 0 {
		return validationError(fields)
	}
	rule, err := h.svc.Create(r.Context(), principal(r).HouseholdID, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, rule)
	return nil
}

func (h handlers) update(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, errRuleNotFound)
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
	if notNull("name", req.Name.Set, req.Name.Null) {
		p.Name = &req.Name.Value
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
	if notNull("cadence", req.Cadence.Set, req.Cadence.Null) {
		c := store.RecurringCadence(req.Cadence.Value)
		p.Cadence = &c
	}
	if notNull("day_of_month", req.DayOfMonth.Set, req.DayOfMonth.Null) {
		p.DayOfMonth = &req.DayOfMonth.Value
	}
	if req.MonthOfYear.Set {
		if req.MonthOfYear.Null {
			p.ClearMonth = true
		} else {
			p.MonthOfYear = &req.MonthOfYear.Value
		}
	}
	if notNull("mode", req.Mode.Set, req.Mode.Null) {
		m := store.RecurringMode(req.Mode.Value)
		p.Mode = &m
	}
	if notNull("starts_on", req.StartsOn.Set, req.StartsOn.Null) {
		p.StartsOn = &req.StartsOn.Value
	}
	if req.EndsOn.Set {
		if req.EndsOn.Null {
			p.ClearEndsOn = true
		} else {
			p.EndsOn = &req.EndsOn.Value
		}
	}
	if len(fields) > 0 {
		return validationError(fields)
	}

	rule, err := h.svc.Update(r.Context(), principal(r).HouseholdID, id, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, rule)
	return nil
}

func (h handlers) pause(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, errRuleNotFound)
	if err != nil {
		return err
	}
	rule, err := h.svc.Pause(r.Context(), principal(r).HouseholdID, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, rule)
	return nil
}

func (h handlers) resume(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, errRuleNotFound)
	if err != nil {
		return err
	}
	rule, err := h.svc.Resume(r.Context(), principal(r).HouseholdID, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, rule)
	return nil
}

func (h handlers) delete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, errRuleNotFound)
	if err != nil {
		return err
	}
	if err := h.svc.Delete(r.Context(), principal(r).HouseholdID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h handlers) pending(w http.ResponseWriter, r *http.Request) error {
	items, err := h.svc.Pending(r.Context(), principal(r).HouseholdID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, listResponse[Pending]{Items: items})
	return nil
}

// confirm answers with the entry it added.
func (h handlers) confirm(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, errOccurrenceNotFound)
	if err != nil {
		return err
	}
	var req confirmRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		return err
	}
	fields := map[string]string{}
	p := ConfirmParams{AmountCents: req.AmountCents, OccurredOn: req.OccurredOn}
	if req.AccountID != nil {
		a := parseID(*req.AccountID, "account_id", fields)
		if a == uuid.Nil && fields["account_id"] == "" {
			fields["account_id"] = "must be a UUID"
		}
		p.AccountID = &a
	}
	if len(fields) > 0 {
		return validationError(fields)
	}
	pr := principal(r)
	t, err := h.svc.Confirm(r.Context(), pr.HouseholdID, pr.UserID, id, p)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, t)
	return nil
}

func (h handlers) skip(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, errOccurrenceNotFound)
	if err != nil {
		return err
	}
	if err := h.svc.Skip(r.Context(), principal(r).HouseholdID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// decodeOptionalJSON is httpx.DecodeJSON for a body that may be left out:
// an empty (or all whitespace) body leaves dst as it is.
func decodeOptionalJSON(r *http.Request, dst any) error {
	b, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, httpx.MaxBodyBytes))
	if err != nil {
		return httpx.ValidationError{Message: "request body is too large"}
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	return httpx.DecodeJSON(r, dst)
}

// GenerateDueFirst is middleware that adds the household's due occurrences
// before the request runs, so the month screen is right even when the
// hourly job has not run yet. A failure is logged and the request goes on:
// the screen still works, and the job tries again.
func (s *Service) GenerateDueFirst(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if pr, ok := auth.PrincipalFrom(r.Context()); ok {
			if _, err := s.GenerateDue(r.Context(), pr.HouseholdID, clock.Today(s.clock)); err != nil {
				slog.ErrorContext(r.Context(), "recurring generation before request failed",
					"household_id", pr.HouseholdID, "err", err)
			}
		}
		next.ServeHTTP(w, r)
	})
}
