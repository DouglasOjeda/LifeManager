// Package overview builds the month screen: spending and income against
// the plan, the result line, parent rollups with their subcategories, and
// yearly items. It only reads.
//
// Definitions (ticket 024, DESIGN.md "1. Month"):
//
//   - actual for an expense subcategory is minus the sum of its entries in
//     the month, so spending is positive and refunds reduce it (it can go
//     below zero). For income it is the sum of the entries.
//   - spending and income count monthly subcategories only. Yearly expense
//     subcategories (yearly items) are left out of spending, parent totals
//     and the result, and reported in yearly_items. Yearly income
//     subcategories are left out of income and its plan, and are never
//     listed in yearly_items; their yearly plan only counts in
//     plan_warning.
//   - planned comes from plan_amounts for the month's year and month. A row
//     counts only when its shape matches the subcategory's current
//     plan_period (month 1 to 12 for monthly, no month for yearly). Missing
//     rows mean 0.
//   - result is spending planned minus spending actual: under when 0 or
//     more, over when below 0, with the absolute value as the amount. The
//     same formula for every state; the UI words it by state.
//   - discounts add up original minus paid over the month's entries that
//     have an original price (yearly items included). A stat only: it never
//     changes spending or the result.
//   - plan_warning is set when spending planned plus a twelfth of the yearly
//     items planned for the year (rounded down) is more than income planned
//     plus a twelfth of the yearly income planned for the year (rounded
//     down). Archived yearly subcategories with a plan count on both sides.
//     The same test as the plan screen (025).
//   - over is actual more than planned, so a subcategory with no plan and
//     any spending is over.
//   - a parent or subcategory is empty when it has no plan (planned 0) and
//     no entries this month. Empty ones are still returned, flagged, except
//     archived subcategories, which are left out when empty.
//   - yearly_items are the yearly expense subcategories with a plan for the
//     year or entries in the year. Year to date is January 1 through the end
//     of the month.
package overview

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/plan"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// State says where a month is relative to today in APP_TIMEZONE.
type State string

const (
	StatePast    State = "past"
	StateCurrent State = "current"
	StateFuture  State = "future"
)

// Direction says which side of the plan spending is on.
type Direction string

const (
	DirectionUnder Direction = "under"
	DirectionOver  Direction = "over"
)

// Month is everything the month screen shows.
type Month struct {
	Month       string       `json:"month"`
	State       State        `json:"state"`
	Spending    Amounts      `json:"spending"`
	Income      Amounts      `json:"income"`
	Result      Result       `json:"result"`
	Discounts   Discounts    `json:"discounts"`
	PlanWarning *PlanWarning `json:"plan_warning"`
	// PendingRecurringCount is how many recurring occurrences wait for a
	// confirm, due on or before the month's last day.
	PendingRecurringCount int64        `json:"pending_recurring_count"`
	Parents               []Parent     `json:"parents"`
	YearlyItems           []YearlyItem `json:"yearly_items"`
}

// Amounts is an actual total against its plan.
type Amounts struct {
	ActualCents  int64 `json:"actual_cents"`
	PlannedCents int64 `json:"planned_cents"`
}

// Result is how far spending is from the plan. AmountCents is never
// negative; Direction gives the side.
type Result struct {
	Direction   Direction `json:"direction"`
	AmountCents int64     `json:"amount_cents"`
}

// Discounts is what discounts saved this month, over Count entries.
type Discounts struct {
	SavedCents int64 `json:"saved_cents"`
	Count      int64 `json:"count"`
}

// PlanWarning says the plan spends more than the planned income, by how
// much.
type PlanWarning struct {
	SpendingOverIncomeCents int64 `json:"spending_over_income_cents"`
}

// Parent is a fixed expense parent: the sum of its monthly subcategories.
type Parent struct {
	ID           uuid.UUID  `json:"id"`
	Slug         string     `json:"slug"`
	Name         string     `json:"name"`
	ActualCents  int64      `json:"actual_cents"`
	PlannedCents int64      `json:"planned_cents"`
	Over         bool       `json:"over"`
	Empty        bool       `json:"empty"`
	Categories   []Category `json:"categories"`
}

// Category is one monthly expense subcategory for the month.
type Category struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Archived     bool      `json:"archived"`
	ActualCents  int64     `json:"actual_cents"`
	PlannedCents int64     `json:"planned_cents"`
	Over         bool      `json:"over"`
	Empty        bool      `json:"empty"`
	// Count is how many entries it has this month.
	Count int64 `json:"count"`
}

// YearlyItem is one yearly expense subcategory: used of its yearly total.
type YearlyItem struct {
	ID                    uuid.UUID `json:"id"`
	Name                  string    `json:"name"`
	ParentName            string    `json:"parent_name"`
	ActualThisMonthCents  int64     `json:"actual_this_month_cents"`
	ActualYearToDateCents int64     `json:"actual_year_to_date_cents"`
	PlannedYearCents      int64     `json:"planned_year_cents"`
	Over                  bool      `json:"over"`
}

var monthPattern = regexp.MustCompile(`^\d{4}-\d{2}$`)

// ParseMonth reads a month written yyyy-mm, from January of plan.MinYear
// to December of plan.MaxYear. Anything else is a 400 on the month field.
func ParseMonth(s string) (time.Time, error) {
	bad := httpx.ValidationError{
		Message: fmt.Sprintf("month must be yyyy-mm, from %d-01 to %d-12", plan.MinYear, plan.MaxYear),
		Fields:  map[string]string{"month": "must be yyyy-mm"},
	}
	if !monthPattern.MatchString(s) {
		return time.Time{}, bad
	}
	m, err := time.Parse("2006-01", s)
	if err != nil || m.Year() < plan.MinYear || m.Year() > plan.MaxYear {
		return time.Time{}, bad
	}
	return m, nil
}

// Service builds overviews. Every method takes the household id from the
// session and only ever reads that household's rows.
type Service struct {
	q     *store.Queries
	clock clock.Clock
}

// NewService returns a Service on q. clk says what today is, for State.
func NewService(q *store.Queries, clk clock.Clock) *Service {
	return &Service{q: q, clock: clk}
}

// sums is what a subcategory's entries add up to this month.
type sums struct {
	actual int64
	count  int64
}

// Month returns the overview of the month that starts on first (the first
// day of the month, midnight UTC, as ParseMonth returns it).
//
// It runs five queries whatever the size of the household: the categories,
// the year's plan rows, the month's sums per subcategory, the year's sums
// per yearly item and the pending recurring count. The tree is put
// together here.
func (s *Service) Month(ctx context.Context, householdID uuid.UUID, first time.Time) (Month, error) {
	year, month := first.Year(), first.Month()
	last := first.AddDate(0, 1, -1)

	cats, err := s.q.ListCategories(ctx, store.ListCategoriesParams{HouseholdID: householdID, IncludeArchived: true})
	if err != nil {
		return Month{}, fmt.Errorf("listing categories: %w", err)
	}
	planRows, err := s.q.ListPlanAmounts(ctx, store.ListPlanAmountsParams{
		HouseholdID: householdID,
		Year:        int16(year), //nolint:gosec // G115: ParseMonth bounds year to 2000..2100
	})
	if err != nil {
		return Month{}, fmt.Errorf("listing plan amounts: %w", err)
	}
	actualRows, err := s.q.CategoryActuals(ctx, store.CategoryActualsParams{
		HouseholdID: householdID,
		FromDate:    date(first),
		ToDate:      date(last),
	})
	if err != nil {
		return Month{}, fmt.Errorf("summing the month: %w", err)
	}
	yearRows, err := s.q.YearlyItemActuals(ctx, store.YearlyItemActualsParams{
		HouseholdID: householdID,
		YearStart:   date(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)),
		YearEnd:     date(time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)),
		ThroughDate: date(last),
	})
	if err != nil {
		return Month{}, fmt.Errorf("summing yearly items: %w", err)
	}
	pending, err := s.q.CountPendingOccurrences(ctx, store.CountPendingOccurrencesParams{
		HouseholdID: householdID,
		Through:     date(last),
	})
	if err != nil {
		return Month{}, fmt.Errorf("counting pending recurring: %w", err)
	}

	// Plan rows of both shapes; each subcategory reads the one its period
	// says.
	monthPlan := map[uuid.UUID]int64{}
	yearPlan := map[uuid.UUID]int64{}
	for _, r := range planRows {
		switch {
		case !r.Month.Valid:
			yearPlan[r.CategoryID] = r.PlannedCents
		case int(r.Month.Int16) == int(month):
			monthPlan[r.CategoryID] = r.PlannedCents
		}
	}
	monthSums := map[uuid.UUID]sums{}
	out := Month{
		Month:                 first.Format("2006-01"),
		State:                 s.state(first),
		Parents:               []Parent{},
		PendingRecurringCount: pending,
		YearlyItems:           []YearlyItem{},
	}
	for _, r := range actualRows {
		monthSums[r.CategoryID] = sums{actual: r.ActualCents, count: r.EntryCount}
		out.Discounts.SavedCents += r.DiscountCents
		out.Discounts.Count += r.DiscountCount
	}
	yearToDate := map[uuid.UUID]int64{}
	for _, r := range yearRows {
		yearToDate[r.CategoryID] = r.YearToDateCents
	}

	parents, children := groupCategories(cats)

	var yearlyPlanned, yearlyIncomePlanned int64
	for _, p := range parents {
		if p.Kind == store.CategoryKindIncome {
			for _, c := range children[p.ID] {
				if c.PlanPeriod != store.PlanPeriodMonthly {
					// Yearly income only counts in plan_warning.
					yearlyIncomePlanned += yearPlan[c.ID]
					continue
				}
				out.Income.ActualCents += monthSums[c.ID].actual
				out.Income.PlannedCents += monthPlan[c.ID]
			}
			continue
		}

		parent := Parent{ID: p.ID, Slug: p.Slug.String, Name: p.Name, Empty: true, Categories: []Category{}}
		for _, c := range children[p.ID] {
			if c.PlanPeriod == store.PlanPeriodYearly {
				planned := yearPlan[c.ID]
				yearlyPlanned += planned
				ytd, active := yearToDate[c.ID]
				if planned == 0 && !active {
					continue
				}
				out.YearlyItems = append(out.YearlyItems, YearlyItem{
					ID:                    c.ID,
					Name:                  c.Name,
					ParentName:            p.Name,
					ActualThisMonthCents:  monthSums[c.ID].actual,
					ActualYearToDateCents: ytd,
					PlannedYearCents:      planned,
					Over:                  ytd > planned,
				})
				continue
			}

			sum, planned := monthSums[c.ID], monthPlan[c.ID]
			empty := planned == 0 && sum.count == 0
			if empty && c.ArchivedAt != nil {
				continue
			}
			parent.Categories = append(parent.Categories, Category{
				ID:           c.ID,
				Name:         c.Name,
				Archived:     c.ArchivedAt != nil,
				ActualCents:  sum.actual,
				PlannedCents: planned,
				Over:         sum.actual > planned,
				Empty:        empty,
				Count:        sum.count,
			})
			parent.ActualCents += sum.actual
			parent.PlannedCents += planned
			if !empty {
				parent.Empty = false
			}
		}
		parent.Over = parent.ActualCents > parent.PlannedCents
		out.Spending.ActualCents += parent.ActualCents
		out.Spending.PlannedCents += parent.PlannedCents
		out.Parents = append(out.Parents, parent)
	}

	diff := out.Spending.PlannedCents - out.Spending.ActualCents
	out.Result = Result{Direction: DirectionUnder, AmountCents: diff}
	if diff < 0 {
		out.Result = Result{Direction: DirectionOver, AmountCents: -diff}
	}
	// The same test as the plan screen's warning (planMath.ts
	// monthsOverIncome): each twelfth is of its total, rounded down.
	spend := out.Spending.PlannedCents + yearlyPlanned/12
	income := out.Income.PlannedCents + yearlyIncomePlanned/12
	if over := spend - income; over > 0 {
		out.PlanWarning = &PlanWarning{SpendingOverIncomeCents: over}
	}
	return out, nil
}

// groupCategories splits ListCategories into parents and their
// subcategories. ListCategories puts parents first in sort_order, then
// subcategories grouped by parent id (not parent order), each group in
// sort_order. Grouping them under their parent lets both lists follow
// parent order.
func groupCategories(cats []store.Category) ([]store.Category, map[uuid.UUID][]store.Category) {
	var parents []store.Category
	children := map[uuid.UUID][]store.Category{}
	for _, c := range cats {
		if c.ParentID.Valid {
			children[c.ParentID.UUID] = append(children[c.ParentID.UUID], c)
		} else {
			parents = append(parents, c)
		}
	}
	return parents, children
}

// state places the month that starts on first against today.
func (s *Service) state(first time.Time) State {
	today := clock.Today(s.clock)
	this := first.Year()*12 + int(first.Month())
	now := today.Year()*12 + int(today.Month())
	switch {
	case this < now:
		return StatePast
	case this > now:
		return StateFuture
	default:
		return StateCurrent
	}
}

func date(t time.Time) pgtype.Date {
	return pgtype.Date{Time: t, Valid: true}
}
