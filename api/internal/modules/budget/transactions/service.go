// Package transactions stores expenses and income. Amounts are signed in
// the database (negative is money out) but the API hides that: clients send
// and read a positive amount, and the sign comes from the subcategory's
// kind. A refund is an expense entry stored positive, which takes away from
// that subcategory's spending.
package transactions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const (
	// MaxAmountCents is the sanity bound on one entry: $1M.
	MaxAmountCents = 100_000_000
	// MaxDescriptionLen and MaxNotesLen are in characters.
	MaxDescriptionLen = 120
	MaxNotesLen       = 1000
	// MaxFutureYears and MaxPastYears bound occurred_on around today.
	MaxFutureYears = 1
	MaxPastYears   = 10
)

var errNotFound = httpx.WithMessage(httpx.ErrNotFound, "transaction not found")

// CategoryRef is the subcategory of an entry with its parent's name.
type CategoryRef struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	ParentID   uuid.UUID `json:"parent_id"`
	ParentName string    `json:"parent_name"`
}

// AccountRef is the account of an entry.
type AccountRef struct {
	ID   uuid.UUID                  `json:"id"`
	Name string                     `json:"name"`
	Type store.FinancialAccountType `json:"type"`
}

// RecurringRef is the recurring rule an entry came from. It is nil for
// entries added by hand, and once the rule is deleted.
type RecurringRef struct {
	RuleID uuid.UUID `json:"rule_id"`
	Name   string    `json:"name"`
}

// Transaction is one expense or income entry, as list and detail return it.
type Transaction struct {
	ID         uuid.UUID `json:"id"`
	OccurredOn string    `json:"occurred_on"`
	// AmountCents is signed, as stored. DisplayCents is always positive.
	AmountCents  int64              `json:"amount_cents"`
	DisplayCents int64              `json:"display_cents"`
	IsRefund     bool               `json:"is_refund"`
	Kind         store.CategoryKind `json:"kind"`
	Description  string             `json:"description"`
	Notes        string             `json:"notes"`
	// OriginalCents is the price before a discount; DiscountCents is
	// original minus paid. Both are null when no original price was given.
	OriginalCents *int64        `json:"original_cents"`
	DiscountCents *int64        `json:"discount_cents"`
	Category      CategoryRef   `json:"category"`
	Account       AccountRef    `json:"account"`
	Recurring     *RecurringRef `json:"recurring"`
	CreatedAt     time.Time     `json:"created_at"`
}

func fromRow(r store.GetTransactionRow) Transaction {
	t := Transaction{
		ID:           r.ID,
		OccurredOn:   r.OccurredOn.Time.Format(time.DateOnly),
		AmountCents:  r.AmountCents,
		DisplayCents: abs(r.AmountCents),
		IsRefund:     isRefund(r.CategoryKind, r.AmountCents),
		Kind:         r.CategoryKind,
		Description:  r.Description,
		Notes:        r.Notes,
		Category: CategoryRef{
			ID:         r.CategoryID,
			Name:       r.CategoryName,
			ParentID:   r.ParentID,
			ParentName: r.ParentName,
		},
		Account: AccountRef{
			ID:   r.AccountID,
			Name: r.AccountName,
			Type: r.AccountType,
		},
		CreatedAt: r.CreatedAt,
	}
	if r.RecurringRuleID.Valid {
		t.Recurring = &RecurringRef{RuleID: r.RecurringRuleID.UUID, Name: r.RecurringRuleName.String}
	}
	if r.OriginalCents.Valid {
		original := r.OriginalCents.Int64
		discount := original - t.DisplayCents
		t.OriginalCents = &original
		t.DiscountCents = &discount
	}
	return t
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// isRefund reports whether a stored entry is a refund: an expense entry
// with money coming in. It is not stored, because the sign already says it.
func isRefund(kind store.CategoryKind, amountCents int64) bool {
	return kind == store.CategoryKindExpense && amountCents > 0
}

// Signed returns the amount to store: expenses are negative, income and
// refunds positive.
func Signed(kind store.CategoryKind, refund bool, displayCents int64) int64 {
	if kind == store.CategoryKindExpense && !refund {
		return -displayCents
	}
	return displayCents
}

// Service runs transaction actions. Every method takes the household id
// from the session and only ever touches that household's rows.
type Service struct {
	q     *store.Queries
	clock clock.Clock
}

// NewService returns a Service backed by q. clk says what "today" is.
func NewService(q *store.Queries, clk clock.Clock) *Service {
	return &Service{q: q, clock: clk}
}

// Get returns one entry, or not found when it is not in the household.
func (s *Service) Get(ctx context.Context, householdID, id uuid.UUID) (Transaction, error) {
	r, err := s.q.GetTransaction(ctx, store.GetTransactionParams{ID: id, HouseholdID: householdID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Transaction{}, errNotFound
	case err != nil:
		return Transaction{}, fmt.Errorf("loading transaction: %w", err)
	}
	return fromRow(r), nil
}

// CreateParams is a new entry. AmountCents is positive; the sign comes from
// the category's kind and IsRefund. OccurredOn is YYYY-MM-DD.
type CreateParams struct {
	OccurredOn    string
	AmountCents   int64
	CategoryID    uuid.UUID
	AccountID     uuid.UUID
	Description   string
	Notes         string
	IsRefund      bool
	OriginalCents *int64
}

// Create adds an entry to the household. createdBy is the user adding it.
func (s *Service) Create(ctx context.Context, householdID, createdBy uuid.UUID, p CreateParams) (Transaction, error) {
	e := entry{
		occurredOn:    p.OccurredOn,
		amountCents:   p.AmountCents,
		categoryID:    p.CategoryID,
		accountID:     p.AccountID,
		description:   p.Description,
		notes:         p.Notes,
		isRefund:      p.IsRefund,
		originalCents: p.OriginalCents,
	}
	ok, err := s.check(ctx, householdID, &e, nil)
	if err != nil {
		return Transaction{}, err
	}

	id, err := s.q.CreateTransaction(ctx, store.CreateTransactionParams{
		HouseholdID:   householdID,
		OccurredOn:    ok.occurredOn,
		AmountCents:   ok.amountCents,
		CategoryID:    e.categoryID,
		AccountID:     e.accountID,
		Description:   e.description,
		Notes:         e.notes,
		OriginalCents: ok.originalCents,
		CreatedBy:     uuid.NullUUID{UUID: createdBy, Valid: true},
	})
	if err != nil {
		return Transaction{}, fmt.Errorf("creating transaction: %w", err)
	}
	return s.Get(ctx, householdID, id)
}

// UpdateParams changes some fields of an entry. A nil field is kept.
// ClearOriginal removes the original price (OriginalCents is then
// ignored).
type UpdateParams struct {
	OccurredOn    *string
	AmountCents   *int64
	CategoryID    *uuid.UUID
	AccountID     *uuid.UUID
	Description   *string
	Notes         *string
	IsRefund      *bool
	OriginalCents *int64
	ClearOriginal bool
}

// Update changes the given fields of an entry in the household. The result
// is checked as a whole, so moving an expense to an income category
// re-signs it, and fails while it is still a refund or has an original
// price.
func (s *Service) Update(ctx context.Context, householdID, id uuid.UUID, p UpdateParams) (Transaction, error) {
	cur, err := s.q.GetTransaction(ctx, store.GetTransactionParams{ID: id, HouseholdID: householdID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Transaction{}, errNotFound
	case err != nil:
		return Transaction{}, fmt.Errorf("loading transaction: %w", err)
	}

	e := entry{
		occurredOn:  cur.OccurredOn.Time.Format(time.DateOnly),
		amountCents: abs(cur.AmountCents),
		categoryID:  cur.CategoryID,
		accountID:   cur.AccountID,
		description: cur.Description,
		notes:       cur.Notes,
		isRefund:    isRefund(cur.CategoryKind, cur.AmountCents),
	}
	if cur.OriginalCents.Valid {
		e.originalCents = &cur.OriginalCents.Int64
	}
	if p.OccurredOn != nil {
		e.occurredOn = *p.OccurredOn
		e.dateSent = true
	}
	if p.AmountCents != nil {
		e.amountCents = *p.AmountCents
	}
	if p.CategoryID != nil {
		e.categoryID = *p.CategoryID
	}
	if p.AccountID != nil {
		e.accountID = *p.AccountID
	}
	if p.Description != nil {
		e.description = *p.Description
	}
	if p.Notes != nil {
		e.notes = *p.Notes
	}
	if p.IsRefund != nil {
		e.isRefund = *p.IsRefund
	}
	switch {
	case p.ClearOriginal:
		e.originalCents = nil
	case p.OriginalCents != nil:
		e.originalCents = p.OriginalCents
	}

	ok, err := s.check(ctx, householdID, &e, &cur)
	if err != nil {
		return Transaction{}, err
	}

	n, err := s.q.UpdateTransaction(ctx, store.UpdateTransactionParams{
		ID:            id,
		HouseholdID:   householdID,
		OccurredOn:    ok.occurredOn,
		AmountCents:   ok.amountCents,
		CategoryID:    e.categoryID,
		AccountID:     e.accountID,
		Description:   e.description,
		Notes:         e.notes,
		OriginalCents: ok.originalCents,
	})
	switch {
	case err != nil:
		return Transaction{}, fmt.Errorf("updating transaction: %w", err)
	case n == 0:
		// Deleted between the read and the write.
		return Transaction{}, errNotFound
	}
	return s.Get(ctx, householdID, id)
}

// Delete removes an entry for good. Entries are hard deleted.
func (s *Service) Delete(ctx context.Context, householdID, id uuid.UUID) error {
	n, err := s.q.DeleteTransaction(ctx, store.DeleteTransactionParams{ID: id, HouseholdID: householdID})
	switch {
	case err != nil:
		return fmt.Errorf("deleting transaction: %w", err)
	case n == 0:
		return errNotFound
	}
	return nil
}

// entry is the full state of an entry being created or edited, before it
// is checked. amountCents is the positive amount the client sees.
type entry struct {
	occurredOn    string
	dateSent      bool // an update changed the date; create always checks it
	amountCents   int64
	categoryID    uuid.UUID
	accountID     uuid.UUID
	description   string
	notes         string
	isRefund      bool
	originalCents *int64
}

// checked is what check works out for the database: the date, the signed
// amount and the original price.
type checked struct {
	occurredOn    pgtype.Date
	amountCents   int64
	originalCents pgtype.Int8
}

// check validates e and trims its text fields in place. cur is the stored
// row for an update and nil for a create. The date range, the category and
// the account are checked on create and when an update changes them, so an
// old entry whose subcategory or account was archived later can still be
// edited. Problems come back as one validation error naming every field.
func (s *Service) check(ctx context.Context, householdID uuid.UUID, e *entry, cur *store.GetTransactionRow) (checked, error) {
	var out checked
	fields := map[string]string{}

	date, ok := CheckDate("occurred_on", e.occurredOn, clock.Today(s.clock), cur == nil || e.dateSent, fields)
	if ok {
		out.occurredOn = pgtype.Date{Time: date, Valid: true}
	}
	CheckAmount("amount_cents", e.amountCents, fields)
	e.description = CheckText("description", e.description, MaxDescriptionLen, fields)
	e.notes = CheckText("notes", e.notes, MaxNotesLen, fields)

	// kind stays "" when the category is not valid, which skips the checks
	// below that depend on it.
	var kind store.CategoryKind
	if cur != nil && e.categoryID == cur.CategoryID {
		kind = cur.CategoryKind
	} else {
		k, err := CheckCategory(ctx, s.q, householdID, e.categoryID, fields)
		if err != nil {
			return checked{}, err
		}
		kind = k
	}
	if cur == nil || e.accountID != cur.AccountID {
		if err := CheckAccount(ctx, s.q, householdID, e.accountID, fields); err != nil {
			return checked{}, err
		}
	}

	if e.isRefund && kind == store.CategoryKindIncome {
		fields["is_refund"] = "only expenses can be refunds"
	}
	if e.originalCents != nil {
		o := *e.originalCents
		switch {
		case kind == store.CategoryKindIncome:
			fields["original_cents"] = "only expenses can have an original price"
		case e.isRefund:
			fields["original_cents"] = "a refund cannot have an original price"
		case !CheckAmount("original_cents", o, fields) && fields["amount_cents"] == "" && o <= e.amountCents:
			fields["original_cents"] = "must be greater than the amount paid"
		}
		out.originalCents = pgtype.Int8{Int64: o, Valid: true}
	}

	if len(fields) > 0 {
		return checked{}, httpx.ValidationError{Message: "some fields are not valid", Fields: fields}
	}
	out.amountCents = Signed(kind, e.isRefund, e.amountCents)
	return out, nil
}

// CheckDate parses v as YYYY-MM-DD, recording problems in fields under
// name. With inRange it also checks the date is at most MaxFutureYears
// ahead of today and MaxPastYears behind it. The recurring package checks
// its dates with it too.
func CheckDate(name, v string, today time.Time, inRange bool, fields map[string]string) (time.Time, bool) {
	if v == "" {
		fields[name] = "required"
		return time.Time{}, false
	}
	d, err := time.Parse(time.DateOnly, v)
	if err != nil {
		fields[name] = "must be a date like 2026-12-03"
		return time.Time{}, false
	}
	if inRange {
		switch {
		case d.After(today.AddDate(MaxFutureYears, 0, 0)):
			fields[name] = fmt.Sprintf("must be at most %d year in the future", MaxFutureYears)
		case d.Before(today.AddDate(-MaxPastYears, 0, 0)):
			fields[name] = fmt.Sprintf("must be at most %d years in the past", MaxPastYears)
		}
	}
	return d, true
}

// CheckAmount records a problem with a positive cents field and reports
// whether there was one.
func CheckAmount(name string, cents int64, fields map[string]string) bool {
	switch {
	case cents <= 0:
		fields[name] = "must be a positive number of cents"
	case cents > MaxAmountCents:
		fields[name] = fmt.Sprintf("must be at most %d cents", MaxAmountCents)
	default:
		return false
	}
	return true
}

// CheckText trims v and records a problem when it is longer than maxLen
// characters.
func CheckText(name, v string, maxLen int, fields map[string]string) string {
	v = strings.TrimSpace(v)
	if utf8.RuneCountInString(v) > maxLen {
		fields[name] = fmt.Sprintf("must be at most %d characters", maxLen)
	}
	return v
}

// CheckCategory loads the subcategory an entry (or a recurring rule) should
// use and returns its kind. A missing row (another household's id), a
// parent or an archived subcategory is recorded in fields: a 400, never a
// 404, since the id came from the body. Only database failures are
// returned as errors.
func CheckCategory(ctx context.Context, q *store.Queries, householdID, id uuid.UUID, fields map[string]string) (store.CategoryKind, error) {
	if id == uuid.Nil {
		fields["category_id"] = "required"
		return "", nil
	}
	c, err := q.GetCategory(ctx, store.GetCategoryParams{ID: id, HouseholdID: householdID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		fields["category_id"] = "no such category"
	case err != nil:
		return "", fmt.Errorf("loading category: %w", err)
	case !c.ParentID.Valid:
		fields["category_id"] = "must be a subcategory, not a parent category"
	case c.ArchivedAt != nil:
		fields["category_id"] = "this subcategory is archived"
	default:
		return c.Kind, nil
	}
	return "", nil
}

// CheckAccount is CheckCategory for the account.
func CheckAccount(ctx context.Context, q *store.Queries, householdID, id uuid.UUID, fields map[string]string) error {
	if id == uuid.Nil {
		fields["account_id"] = "required"
		return nil
	}
	a, err := q.GetFinancialAccount(ctx, store.GetFinancialAccountParams{ID: id, HouseholdID: householdID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		fields["account_id"] = "no such account"
	case err != nil:
		return fmt.Errorf("loading account: %w", err)
	case a.ArchivedAt != nil:
		fields["account_id"] = "this account is archived"
	}
	return nil
}
