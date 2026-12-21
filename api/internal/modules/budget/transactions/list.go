package transactions

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const (
	// DefaultLimit and MaxLimit bound a list page.
	DefaultLimit = 50
	MaxLimit     = 200
)

// Cursor is the position after the last row of a page: that row's sort
// values. Clients see it only as an opaque string.
type Cursor struct {
	OccurredOn string    `json:"occurred_on"`
	CreatedAt  time.Time `json:"created_at"`
	ID         uuid.UUID `json:"id"`
}

// Encode returns the cursor as base64url JSON.
func (c Cursor) Encode() string {
	b, err := json.Marshal(c)
	if err != nil {
		// Cannot happen: every field marshals.
		panic(fmt.Sprintf("encoding cursor: %v", err))
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeCursor parses a cursor made by Encode.
func DecodeCursor(s string) (Cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, fmt.Errorf("decoding cursor: %w", err)
	}
	var c Cursor
	if err := json.Unmarshal(b, &c); err != nil {
		return Cursor{}, fmt.Errorf("decoding cursor: %w", err)
	}
	if _, err := time.Parse(time.DateOnly, c.OccurredOn); err != nil || c.CreatedAt.IsZero() || c.ID == uuid.Nil {
		return Cursor{}, fmt.Errorf("decoding cursor: missing or bad fields")
	}
	return c, nil
}

// ListParams filters and pages the list. Zero values skip a filter. From
// and To are inclusive dates (midnight UTC).
type ListParams struct {
	From       *time.Time
	To         *time.Time
	CategoryID uuid.NullUUID
	ParentID   uuid.NullUUID
	AccountID  uuid.NullUUID
	Kind       store.NullCategoryKind
	// PlanPeriod keeps only entries whose subcategory is planned that way.
	// The parent screen's "All" list asks for monthly, since yearly items
	// are not part of the parent's total.
	PlanPeriod store.NullPlanPeriod
	Discounted bool
	Limit      int
	Cursor     *Cursor
}

// ListResult is one page with the totals of the whole filter.
type ListResult struct {
	Items      []Transaction `json:"items"`
	NextCursor *string       `json:"next_cursor"`
	// TotalDisplayCents is spending net of refunds, or income, over every
	// page. It only means something for one kind at a time.
	TotalDisplayCents  int64 `json:"total_display_cents"`
	TotalDiscountCents int64 `json:"total_discount_cents"`
}

func date(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

// List returns one page of the household's entries, newest first, and the
// totals of everything that matches the filter.
func (s *Service) List(ctx context.Context, householdID uuid.UUID, p ListParams) (ListResult, error) {
	limit := p.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit < 1 || limit > MaxLimit {
		return ListResult{}, httpx.ValidationError{
			Message: fmt.Sprintf("limit must be between 1 and %d", MaxLimit),
			Fields:  map[string]string{"limit": fmt.Sprintf("must be between 1 and %d", MaxLimit)},
		}
	}
	if p.From != nil && p.To != nil && p.From.After(*p.To) {
		return ListResult{}, httpx.ValidationError{
			Message: "from must not be after to",
			Fields:  map[string]string{"from": "must not be after to"},
		}
	}

	arg := store.ListTransactionsParams{
		HouseholdID:    householdID,
		FromDate:       date(p.From),
		ToDate:         date(p.To),
		CategoryID:     p.CategoryID,
		ParentID:       p.ParentID,
		AccountID:      p.AccountID,
		Kind:           p.Kind,
		PlanPeriod:     p.PlanPeriod,
		DiscountedOnly: p.Discounted,
		RowLimit:       int32(limit + 1), //nolint:gosec // G115: limit is at most MaxLimit
	}
	if c := p.Cursor; c != nil {
		on, err := time.Parse(time.DateOnly, c.OccurredOn)
		if err != nil {
			// DecodeCursor already checked it.
			return ListResult{}, fmt.Errorf("parsing cursor date: %w", err)
		}
		arg.CursorOccurredOn = pgtype.Date{Time: on, Valid: true}
		arg.CursorCreatedAt = &c.CreatedAt
		arg.CursorID = uuid.NullUUID{UUID: c.ID, Valid: true}
	}
	rows, err := s.q.ListTransactions(ctx, arg)
	if err != nil {
		return ListResult{}, fmt.Errorf("listing transactions: %w", err)
	}

	out := ListResult{Items: make([]Transaction, 0, min(len(rows), limit))}
	for i, r := range rows {
		if i == limit {
			last := rows[limit-1]
			next := Cursor{
				OccurredOn: last.OccurredOn.Time.Format(time.DateOnly),
				CreatedAt:  last.CreatedAt,
				ID:         last.ID,
			}.Encode()
			out.NextCursor = &next
			break
		}
		out.Items = append(out.Items, fromRow(store.GetTransactionRow(r)))
	}

	totals, err := s.q.SumTransactions(ctx, store.SumTransactionsParams{
		HouseholdID:    householdID,
		FromDate:       arg.FromDate,
		ToDate:         arg.ToDate,
		CategoryID:     arg.CategoryID,
		ParentID:       arg.ParentID,
		AccountID:      arg.AccountID,
		Kind:           arg.Kind,
		PlanPeriod:     arg.PlanPeriod,
		DiscountedOnly: arg.DiscountedOnly,
	})
	if err != nil {
		return ListResult{}, fmt.Errorf("summing transactions: %w", err)
	}
	out.TotalDisplayCents = totals.TotalDisplayCents
	out.TotalDiscountCents = totals.TotalDiscountCents
	return out, nil
}

const (
	// hintCategories is how many chips quick add shows.
	hintCategories = 6
	// hintDays is how far back "most used" looks, today included.
	hintDays = 60
)

// fallbackParents are the parents whose first subcategory fills the chips
// when there is not enough history, by slug since parents can be renamed.
var fallbackParents = map[store.CategoryKind][]string{
	store.CategoryKindExpense: {"food", "transportation", "personal"},
	store.CategoryKindIncome:  {"income"},
}

// Hints is what quick add needs to preselect things.
type Hints struct {
	// TopCategories are up to six active subcategories, most used first.
	TopCategories []uuid.UUID `json:"top_categories"`
	// LastAccountByCategory maps a subcategory to the account of its latest
	// entry.
	LastAccountByCategory map[uuid.UUID]uuid.UUID `json:"last_account_by_category"`
	// LastAccountID is the account of the latest entry of the kind.
	LastAccountID *uuid.UUID `json:"last_account_id"`
}

// EntryHints returns quick add's chips and default accounts for one kind.
// Only active subcategories and accounts are suggested, since archived ones
// cannot be picked.
func (s *Service) EntryHints(ctx context.Context, householdID uuid.UUID, kind store.CategoryKind) (Hints, error) {
	today := clock.Today(s.clock)
	top, err := s.q.TopCategories(ctx, store.TopCategoriesParams{
		HouseholdID: householdID,
		Kind:        kind,
		Since:       pgtype.Date{Time: today.AddDate(0, 0, -(hintDays - 1)), Valid: true},
		Today:       pgtype.Date{Time: today, Valid: true},
		RowLimit:    hintCategories,
	})
	if err != nil {
		return Hints{}, fmt.Errorf("loading top categories: %w", err)
	}

	if len(top) < hintCategories {
		slugs := fallbackParents[kind]
		rows, err := s.q.FirstSubcategoryByParentSlug(ctx, store.FirstSubcategoryByParentSlugParams{
			HouseholdID: householdID,
			Slugs:       slugs,
		})
		if err != nil {
			return Hints{}, fmt.Errorf("loading fallback categories: %w", err)
		}
		first := make(map[string]uuid.UUID, len(rows))
		for _, r := range rows {
			first[r.ParentSlug] = r.ID
		}
		for _, slug := range slugs {
			id, ok := first[slug]
			if ok && len(top) < hintCategories && !slices.Contains(top, id) {
				top = append(top, id)
			}
		}
	}

	byCat, err := s.q.LastAccountByCategory(ctx, store.LastAccountByCategoryParams{HouseholdID: householdID, Kind: kind})
	if err != nil {
		return Hints{}, fmt.Errorf("loading last account by category: %w", err)
	}
	h := Hints{
		TopCategories:         top,
		LastAccountByCategory: make(map[uuid.UUID]uuid.UUID, len(byCat)),
	}
	for _, r := range byCat {
		h.LastAccountByCategory[r.CategoryID] = r.AccountID
	}

	last, err := s.q.LastAccount(ctx, store.LastAccountParams{HouseholdID: householdID, Kind: kind})
	if err != nil {
		return Hints{}, fmt.Errorf("loading last account: %w", err)
	}
	if len(last) > 0 {
		h.LastAccountID = &last[0]
	}
	return h, nil
}
