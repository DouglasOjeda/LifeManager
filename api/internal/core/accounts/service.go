// Package accounts manages financial accounts (Chase Checking, Amex, Cash).
// In iteration 1 an account is only a label every expense points at: no
// balances. It lives in core because later modules will reuse accounts.
package accounts

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// MaxNameLen is the longest account name, in characters.
const MaxNameLen = 60

// pgUniqueViolation is the Postgres code for a unique index violation. The
// only unique index a write can break on financial_accounts is the active
// name per household (the (household_id, id) key for composite foreign keys
// cannot clash, since id is the primary key).
const pgUniqueViolation = "23505"

var last4Pattern = regexp.MustCompile(`^[0-9]{4}$`)

var (
	errNotFound  = httpx.WithMessage(httpx.ErrNotFound, "account not found")
	errNameTaken = httpx.WithMessage(httpx.ErrConflict, "an active account with this name already exists")
)

// Account is an account as the API returns it.
type Account struct {
	ID        uuid.UUID                  `json:"id"`
	Name      string                     `json:"name"`
	Type      store.FinancialAccountType `json:"type"`
	Last4     *string                    `json:"last4"`
	SortOrder int32                      `json:"sort_order"`
	Archived  bool                       `json:"archived"`
}

func fromRow(r store.FinancialAccount) Account {
	a := Account{
		ID:        r.ID,
		Name:      r.Name,
		Type:      r.Type,
		SortOrder: r.SortOrder,
		Archived:  r.ArchivedAt != nil,
	}
	if r.Last4.Valid {
		a.Last4 = &r.Last4.String
	}
	return a
}

// Service runs account actions. Every method takes the household id from
// the session and only ever touches that household's rows.
type Service struct {
	q *store.Queries
}

// NewService returns a Service backed by q.
func NewService(q *store.Queries) *Service {
	return &Service{q: q}
}

// List returns the household's accounts sorted by sort_order, then name.
// Archived accounts are left out unless includeArchived is true.
func (s *Service) List(ctx context.Context, householdID uuid.UUID, includeArchived bool) ([]Account, error) {
	rows, err := s.q.ListFinancialAccounts(ctx, store.ListFinancialAccountsParams{
		HouseholdID:     householdID,
		IncludeArchived: includeArchived,
	})
	if err != nil {
		return nil, fmt.Errorf("listing accounts: %w", err)
	}
	out := make([]Account, 0, len(rows))
	for _, r := range rows {
		out = append(out, fromRow(r))
	}
	return out, nil
}

// Get returns one account, or a not found error when it is not in the
// household.
func (s *Service) Get(ctx context.Context, householdID, id uuid.UUID) (Account, error) {
	r, err := s.q.GetFinancialAccount(ctx, store.GetFinancialAccountParams{ID: id, HouseholdID: householdID})
	return result(r, err, "loading account")
}

// CreateParams is a new account. Last4 is optional; nil or "" means none.
type CreateParams struct {
	Name  string
	Type  store.FinancialAccountType
	Last4 *string
}

// Create adds an account to the household.
func (s *Service) Create(ctx context.Context, householdID uuid.UUID, p CreateParams) (Account, error) {
	fields := map[string]string{}
	name := checkName(p.Name, fields)
	checkType(p.Type, fields)
	last4 := checkLast4(p.Last4, fields)
	if len(fields) > 0 {
		return Account{}, validationError(fields)
	}

	r, err := s.q.CreateFinancialAccount(ctx, store.CreateFinancialAccountParams{
		HouseholdID: householdID,
		Name:        name,
		Type:        p.Type,
		Last4:       last4,
	})
	return result(r, err, "creating account")
}

// UpdateParams changes some fields of an account. A field left as nil is
// kept. Last4 set to "" clears it.
type UpdateParams struct {
	Name      *string
	Type      *store.FinancialAccountType
	Last4     *string
	SortOrder *int32
}

// Update changes the given fields of an account in the household.
func (s *Service) Update(ctx context.Context, householdID, id uuid.UUID, p UpdateParams) (Account, error) {
	arg := store.UpdateFinancialAccountParams{ID: id, HouseholdID: householdID}
	fields := map[string]string{}
	if p.Name != nil {
		arg.Name = pgtype.Text{String: checkName(*p.Name, fields), Valid: true}
	}
	if p.Type != nil {
		checkType(*p.Type, fields)
		arg.Type = store.NullFinancialAccountType{FinancialAccountType: *p.Type, Valid: true}
	}
	if p.Last4 != nil {
		arg.Last4 = checkLast4(p.Last4, fields)
		arg.ClearLast4 = !arg.Last4.Valid
	}
	if p.SortOrder != nil {
		arg.SortOrder = pgtype.Int4{Int32: *p.SortOrder, Valid: true}
	}
	if len(fields) > 0 {
		return Account{}, validationError(fields)
	}

	r, err := s.q.UpdateFinancialAccount(ctx, arg)
	return result(r, err, "updating account")
}

// Archive hides an account from pickers and the default list. Expenses that
// point at it keep pointing at it. Archiving twice is fine.
func (s *Service) Archive(ctx context.Context, householdID, id uuid.UUID) (Account, error) {
	r, err := s.q.ArchiveFinancialAccount(ctx, store.ArchiveFinancialAccountParams{ID: id, HouseholdID: householdID})
	return result(r, err, "archiving account")
}

// Unarchive brings an account back. It is a conflict when another active
// account already has the same name.
func (s *Service) Unarchive(ctx context.Context, householdID, id uuid.UUID) (Account, error) {
	r, err := s.q.UnarchiveFinancialAccount(ctx, store.UnarchiveFinancialAccountParams{ID: id, HouseholdID: householdID})
	return result(r, err, "unarchiving account")
}

// SeedDefaults gives a new household its starting accounts (one "Cash"
// account), so quick add works on day one. It takes q rather than the
// Service so the caller can run it inside the transaction that creates the
// household.
func SeedDefaults(ctx context.Context, q *store.Queries, householdID uuid.UUID) error {
	if _, err := q.CreateFinancialAccount(ctx, store.CreateFinancialAccountParams{
		HouseholdID: householdID,
		Name:        "Cash",
		Type:        store.FinancialAccountTypeCash,
	}); err != nil {
		return fmt.Errorf("seeding Cash account: %w", err)
	}
	return nil
}

// result turns a query's row and error into the service's answer: no row is
// a not found, a duplicate active name is a conflict, anything else is
// wrapped with doing.
func result(r store.FinancialAccount, err error, doing string) (Account, error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Account{}, errNotFound
	case errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation:
		return Account{}, errNameTaken
	case err != nil:
		return Account{}, fmt.Errorf("%s: %w", doing, err)
	}
	return fromRow(r), nil
}

func validationError(fields map[string]string) error {
	return httpx.ValidationError{Message: "some fields are not valid", Fields: fields}
}

// checkName trims name and records a problem in fields when it is empty or
// too long.
func checkName(name string, fields map[string]string) string {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		fields["name"] = "required"
	case utf8.RuneCountInString(name) > MaxNameLen:
		fields["name"] = fmt.Sprintf("must be at most %d characters", MaxNameLen)
	}
	return name
}

func checkType(t store.FinancialAccountType, fields map[string]string) {
	switch t {
	case store.FinancialAccountTypeChecking, store.FinancialAccountTypeSavings,
		store.FinancialAccountTypeCreditCard, store.FinancialAccountTypeCash,
		store.FinancialAccountTypeOther:
	case "":
		fields["type"] = "required"
	default:
		fields["type"] = "must be one of checking, savings, credit_card, cash, other"
	}
}

// checkLast4 trims last4. nil or "" means no last4 (a NULL).
func checkLast4(last4 *string, fields map[string]string) pgtype.Text {
	if last4 == nil {
		return pgtype.Text{}
	}
	v := strings.TrimSpace(*last4)
	if v == "" {
		return pgtype.Text{}
	}
	if !last4Pattern.MatchString(v) {
		fields["last4"] = "must be exactly 4 digits"
	}
	return pgtype.Text{String: v, Valid: true}
}
