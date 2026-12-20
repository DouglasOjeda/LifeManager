// Package plan stores the yearly plan: a planned amount per subcategory per
// month, or one yearly amount for subcategories planned yearly (yearly
// items). Parents are never planned; they add up their subcategories.
//
// Which stored rows count depends on the subcategory's current
// plan_period: months 1 to 12 for monthly, the one row with no month for
// yearly. Rows of the other shape are left from a period switch; they are
// ignored, and the next Set for that subcategory removes them.
package plan

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const (
	// MinYear and MaxYear bound the plan year, as the table does.
	MinYear = 2000
	MaxYear = 2100
	// MaxAmountCents is the sanity bound on one planned amount: $1M.
	MaxAmountCents = 100_000_000

	// pgUniqueViolation is the Postgres code for a unique index violation.
	pgUniqueViolation = "23505"
)

var (
	errCategoryNotFound = httpx.WithMessage(httpx.ErrNotFound, "category not found")
	errYearNotEmpty     = httpx.WithMessage(httpx.ErrConflict, "this year already has a plan; copy with overwrite=true to replace it")
)

// Plan is a household's whole plan for one year.
type Plan struct {
	Year    int16    `json:"year"`
	Totals  Totals   `json:"totals"`
	Parents []Parent `json:"parents"`
}

// Totals add up the plan. Monthly sums count only monthly subcategories.
// YearlyItemsCents is the yearly expense subcategories and
// YearlyIncomeCents the yearly income ones, neither spread into months.
// The plan warning (here and on the month screen) adds a twelfth of each,
// rounded down, to its side.
type Totals struct {
	ExpenseMonthlyCents [12]int64 `json:"expense_monthly_cents"`
	IncomeMonthlyCents  [12]int64 `json:"income_monthly_cents"`
	YearlyItemsCents    int64     `json:"yearly_items_cents"`
	YearlyIncomeCents   int64     `json:"yearly_income_cents"`
}

// Parent is a fixed parent with its subcategories' plans. MonthlyCents
// sums only its monthly subcategories.
type Parent struct {
	ID           uuid.UUID          `json:"id"`
	Slug         string             `json:"slug"`
	Name         string             `json:"name"`
	Kind         store.CategoryKind `json:"kind"`
	MonthlyCents [12]int64          `json:"monthly_cents"`
	Categories   []Category         `json:"categories"`
}

// Category is one subcategory's plan for the year. A monthly subcategory
// has its 12 months and a null YearlyCents. A yearly one has 12 zero
// months and its amount in YearlyCents. SameEveryMonth is true when all 12
// months are equal, so the UI can show one field.
type Category struct {
	ID             uuid.UUID        `json:"id"`
	Name           string           `json:"name"`
	PlanPeriod     store.PlanPeriod `json:"plan_period"`
	Archived       bool             `json:"archived"`
	Months         [12]int64        `json:"months"`
	SameEveryMonth bool             `json:"same_every_month"`
	YearlyCents    *int64           `json:"yearly_cents"`
}

// amounts is what the stored rows of one subcategory say, of both shapes.
type amounts struct {
	months    [12]int64
	monthRows bool
	yearly    *int64
}

// newCategory builds the plan of subcategory c from its stored rows,
// keeping only the shape its plan_period reads.
func newCategory(c store.Category, a amounts) Category {
	out := Category{
		ID:         c.ID,
		Name:       c.Name,
		PlanPeriod: c.PlanPeriod,
		Archived:   c.ArchivedAt != nil,
	}
	if c.PlanPeriod == store.PlanPeriodYearly {
		var y int64
		if a.yearly != nil {
			y = *a.yearly
		}
		out.YearlyCents = &y
	} else {
		out.Months = a.months
	}
	out.SameEveryMonth = sameEveryMonth(out.Months)
	return out
}

// hasAmounts reports whether c has stored rows of the shape it reads.
func hasAmounts(c store.Category, a amounts) bool {
	if c.PlanPeriod == store.PlanPeriodYearly {
		return a.yearly != nil
	}
	return a.monthRows
}

func sameEveryMonth(m [12]int64) bool {
	for _, v := range m[1:] {
		if v != m[0] {
			return false
		}
	}
	return true
}

// Service runs plan actions. Every method takes the household id from the
// session and only ever touches that household's rows.
type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

// NewService returns a Service backed by pool. It needs the pool, not just
// queries, because writes replace rows in a transaction.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: store.New(pool)}
}

// CheckYear returns a validation error under field when year is outside
// MinYear to MaxYear.
func CheckYear(field string, year int) error {
	if year < MinYear || year > MaxYear {
		return httpx.ValidationError{
			Message: fmt.Sprintf("%s must be from %d to %d", field, MinYear, MaxYear),
			Fields:  map[string]string{field: fmt.Sprintf("must be from %d to %d", MinYear, MaxYear)},
		}
	}
	return nil
}

// Get returns the household's plan for year: every parent, each with its
// non archived subcategories plus archived ones that have amounts this
// year.
func (s *Service) Get(ctx context.Context, householdID uuid.UUID, year int16) (Plan, error) {
	cats, err := s.q.ListCategories(ctx, store.ListCategoriesParams{HouseholdID: householdID, IncludeArchived: true})
	if err != nil {
		return Plan{}, fmt.Errorf("listing categories: %w", err)
	}
	rows, err := s.q.ListPlanAmounts(ctx, store.ListPlanAmountsParams{HouseholdID: householdID, Year: year})
	if err != nil {
		return Plan{}, fmt.Errorf("listing plan amounts: %w", err)
	}

	byCategory := map[uuid.UUID]*amounts{}
	for _, r := range rows {
		a := byCategory[r.CategoryID]
		if a == nil {
			a = &amounts{}
			byCategory[r.CategoryID] = a
		}
		if r.Month.Valid {
			a.months[r.Month.Int16-1] = r.PlannedCents
			a.monthRows = true
		} else {
			cents := r.PlannedCents
			a.yearly = &cents
		}
	}

	p := Plan{Year: year, Parents: []Parent{}}
	index := map[uuid.UUID]int{}
	for _, c := range cats {
		if !c.ParentID.Valid {
			index[c.ID] = len(p.Parents)
			p.Parents = append(p.Parents, Parent{
				ID:         c.ID,
				Slug:       c.Slug.String,
				Name:       c.Name,
				Kind:       c.Kind,
				Categories: []Category{},
			})
		}
	}
	for _, c := range cats {
		if !c.ParentID.Valid {
			continue
		}
		i, ok := index[c.ParentID.UUID]
		if !ok {
			// Cannot happen: parents are in the same household and never
			// archived or deleted.
			return Plan{}, fmt.Errorf("building plan: subcategory %s has no parent in the list", c.ID)
		}
		var a amounts
		if stored := byCategory[c.ID]; stored != nil {
			a = *stored
		}
		if c.ArchivedAt != nil && !hasAmounts(c, a) {
			continue
		}
		pc := newCategory(c, a)
		parent := &p.Parents[i]
		parent.Categories = append(parent.Categories, pc)

		if pc.YearlyCents != nil {
			if c.Kind == store.CategoryKindExpense {
				p.Totals.YearlyItemsCents += *pc.YearlyCents
			} else {
				p.Totals.YearlyIncomeCents += *pc.YearlyCents
			}
			continue
		}
		for m, v := range pc.Months {
			parent.MonthlyCents[m] += v
			if c.Kind == store.CategoryKindIncome {
				p.Totals.IncomeMonthlyCents[m] += v
			} else {
				p.Totals.ExpenseMonthlyCents[m] += v
			}
		}
	}
	return p, nil
}

// SetParams is the new plan of one subcategory: exactly one of EveryMonth
// (the same amount in all 12 months), Months (12 amounts) or Yearly.
type SetParams struct {
	EveryMonth *int64
	Months     []int64
	Yearly     *int64
}

// Set replaces every stored row of one subcategory for year with p, in one
// transaction, and returns its new plan. EveryMonth and Months write 12
// rows and Yearly one; all zeros writes none. The body must match the
// subcategory's plan_period. Archived subcategories can still be set, so
// an old amount can be cleared.
//
// The category row is locked for the whole transaction. Without the lock,
// two saves at once would both delete, then both insert, and the second
// would hit the unique index. With it they run one after the other, the
// last one wins, and each checks the body against the current period.
func (s *Service) Set(ctx context.Context, householdID uuid.UUID, year int16, categoryID uuid.UUID, p SetParams) (Category, error) {
	var c store.Category
	var a amounts
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		c, err = q.GetCategoryForUpdate(ctx, store.GetCategoryForUpdateParams{ID: categoryID, HouseholdID: householdID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return errCategoryNotFound
		case err != nil:
			return fmt.Errorf("loading category: %w", err)
		case !c.ParentID.Valid:
			return httpx.ValidationError{
				Message: "parent categories are not planned directly; plan their subcategories",
				Fields:  map[string]string{"category_id": "must be a subcategory, not a parent category"},
			}
		}
		if a, err = checkSet(c.PlanPeriod, p); err != nil {
			return err
		}

		if err := q.DeletePlanAmountsForCategory(ctx, store.DeletePlanAmountsForCategoryParams{
			HouseholdID: householdID,
			Year:        year,
			CategoryID:  categoryID,
		}); err != nil {
			return fmt.Errorf("deleting plan amounts: %w", err)
		}
		insert := func(month pgtype.Int2, cents int64) error {
			if err := q.InsertPlanAmount(ctx, store.InsertPlanAmountParams{
				HouseholdID:  householdID,
				Year:         year,
				CategoryID:   categoryID,
				Month:        month,
				PlannedCents: cents,
			}); err != nil {
				return fmt.Errorf("inserting plan amount: %w", err)
			}
			return nil
		}
		switch {
		case a.yearly != nil:
			if *a.yearly != 0 {
				return insert(pgtype.Int2{}, *a.yearly)
			}
		case a.monthRows:
			for m, v := range a.months {
				if err := insert(pgtype.Int2{Int16: int16(m + 1), Valid: true}, v); err != nil { //nolint:gosec // G115: m is 0 to 11
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return Category{}, err
	}
	return newCategory(c, a), nil
}

// checkSet validates p against the subcategory's period and returns the
// amounts to store. monthRows is false when every month is zero, so no
// rows are written.
func checkSet(period store.PlanPeriod, p SetParams) (amounts, error) {
	sent := 0
	for _, ok := range []bool{p.EveryMonth != nil, p.Months != nil, p.Yearly != nil} {
		if ok {
			sent++
		}
	}
	if sent != 1 {
		return amounts{}, httpx.ValidationError{Message: "send exactly one of every_month, months or yearly"}
	}

	fields := map[string]string{}
	var a amounts
	switch {
	case p.Yearly != nil:
		if period != store.PlanPeriodYearly {
			fields["yearly"] = "this subcategory is planned monthly; send every_month or months"
		}
		checkAmount("yearly", *p.Yearly, fields)
		y := *p.Yearly
		a.yearly = &y
	case p.EveryMonth != nil:
		if period != store.PlanPeriodMonthly {
			fields["every_month"] = "this subcategory is planned yearly; send yearly"
		}
		checkAmount("every_month", *p.EveryMonth, fields)
		for m := range a.months {
			a.months[m] = *p.EveryMonth
		}
	default:
		switch {
		case period != store.PlanPeriodMonthly:
			fields["months"] = "this subcategory is planned yearly; send yearly"
		case len(p.Months) != 12:
			fields["months"] = "must have 12 amounts, January to December"
		default:
			for m, v := range p.Months {
				if checkAmount("months", v, fields) {
					break
				}
				a.months[m] = v
			}
		}
	}
	if len(fields) > 0 {
		return amounts{}, httpx.ValidationError{Message: "some fields are not valid", Fields: fields}
	}
	a.monthRows = a.yearly == nil && a.months != [12]int64{}
	return a, nil
}

// checkAmount records a problem with a planned amount and reports whether
// there was one. Zero is allowed: it means nothing planned.
func checkAmount(name string, cents int64, fields map[string]string) bool {
	switch {
	case cents < 0:
		fields[name] = "must be 0 or more cents"
	case cents > MaxAmountCents:
		fields[name] = fmt.Sprintf("must be at most %d cents", MaxAmountCents)
	default:
		return false
	}
	return true
}

// Copy copies the plan of fromYear into year and returns how many rows it
// copied. Archived subcategories and rows left from a period switch are
// skipped. When year already has a plan it is a conflict, unless overwrite
// is true: then year's rows are all removed first, in the same
// transaction.
//
// It locks every subcategory of the household first, so saves (Set) and
// other copies wait for it, and it waits for them, instead of both writing
// the same rows and one hitting the unique index.
func (s *Service) Copy(ctx context.Context, householdID uuid.UUID, year, fromYear int16, overwrite bool) (int64, error) {
	if year == fromYear {
		return 0, httpx.ValidationError{
			Message: "cannot copy a year onto itself",
			Fields:  map[string]string{"from_year": "must be a different year"},
		}
	}
	var copied int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockSubcategories(ctx, householdID); err != nil {
			return fmt.Errorf("locking subcategories: %w", err)
		}
		if overwrite {
			if err := q.DeletePlanYear(ctx, store.DeletePlanYearParams{HouseholdID: householdID, Year: year}); err != nil {
				return fmt.Errorf("deleting plan year: %w", err)
			}
		} else {
			has, err := q.PlanYearHasAmounts(ctx, store.PlanYearHasAmountsParams{HouseholdID: householdID, Year: year})
			switch {
			case err != nil:
				return fmt.Errorf("checking plan year: %w", err)
			case has:
				return errYearNotEmpty
			}
		}
		n, err := q.CopyPlanYear(ctx, store.CopyPlanYearParams{HouseholdID: householdID, ToYear: year, FromYear: fromYear})
		if err != nil {
			return fmt.Errorf("copying plan year: %w", err)
		}
		copied = n
		return nil
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		// Cannot happen while the lock is held; kept so a missed case is
		// still a 409, not a 500.
		return 0, errYearNotEmpty
	}
	if err != nil {
		return 0, err
	}
	return copied, nil
}

// Years returns the years that have a plan, oldest first.
func (s *Service) Years(ctx context.Context, householdID uuid.UUID) ([]int16, error) {
	years, err := s.q.ListPlanYears(ctx, householdID)
	if err != nil {
		return nil, fmt.Errorf("listing plan years: %w", err)
	}
	return years, nil
}
