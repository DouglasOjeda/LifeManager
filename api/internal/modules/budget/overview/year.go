package overview

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/plan"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// Year is the year view (ticket 028, DESIGN.md "7. Year view"): every
// month of the year side by side, with the same definitions as Month, so
// each month's numbers match the month screen. Arrays always hold 12
// months, January first.
type Year struct {
	Year int `json:"year"`
	// Months are "yyyy-mm", January to December.
	Months []string `json:"months"`
	// CurrentMonthIndex is this month's index in Months (0 for January),
	// or nil when the year is not this year.
	CurrentMonthIndex *int         `json:"current_month_index"`
	Parents           []YearParent `json:"parents"`
	Spending          YearAmounts  `json:"spending"`
	Income            YearAmounts  `json:"income"`
	// ResultCents is spending planned minus actual per month, negative
	// when over.
	ResultCents              [12]int64        `json:"result_cents"`
	DiscountsSavedCents      [12]int64        `json:"discounts_saved_cents"`
	TotalDiscountsSavedCents int64            `json:"total_discounts_saved_cents"`
	YearlyItems              []YearYearlyItem `json:"yearly_items"`
}

// YearAmounts is actual against planned for each month, and for the year.
type YearAmounts struct {
	ActualCents       [12]int64 `json:"actual_cents"`
	PlannedCents      [12]int64 `json:"planned_cents"`
	TotalActualCents  int64     `json:"total_actual_cents"`
	TotalPlannedCents int64     `json:"total_planned_cents"`
}

func (a *YearAmounts) add(month int, actual, planned int64) {
	a.ActualCents[month] += actual
	a.PlannedCents[month] += planned
	a.TotalActualCents += actual
	a.TotalPlannedCents += planned
}

// YearParent is a fixed expense parent: the sum of its monthly
// subcategories, month by month.
type YearParent struct {
	ID   uuid.UUID `json:"id"`
	Slug string    `json:"slug"`
	Name string    `json:"name"`
	YearAmounts
	Categories []YearCategory `json:"categories"`
}

// YearCategory is one monthly expense subcategory over the year.
type YearCategory struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Archived bool      `json:"archived"`
	YearAmounts
}

// YearYearlyItem is one yearly expense subcategory: what was paid each
// month against its plan for the year.
type YearYearlyItem struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	ParentID         uuid.UUID `json:"parent_id"`
	ParentName       string    `json:"parent_name"`
	ActualCents      [12]int64 `json:"actual_cents"`
	TotalActualCents int64     `json:"total_actual_cents"`
	PlannedYearCents int64     `json:"planned_year_cents"`
	// Over is the year's actual more than its plan.
	Over bool `json:"over"`
}

var yearPattern = regexp.MustCompile(`^\d{4}$`)

// ParseYear reads a year written yyyy, from plan.MinYear to plan.MaxYear.
// Anything else is a 400 on the year field.
func ParseYear(s string) (int, error) {
	n := 0
	if yearPattern.MatchString(s) {
		n, _ = strconv.Atoi(s)
	}
	if err := plan.CheckYear("year", n); err != nil {
		return 0, err
	}
	return n, nil
}

// Year returns the year view of year (from ParseYear) for the household.
//
// It runs three queries whatever the size of the household: the
// categories, the year's plan rows and the year's sums per subcategory and
// month. The rules on what is listed follow Month, over the whole year:
// archived subcategories are left out when they have no plan and no
// entries all year, and yearly items are the yearly expense subcategories
// with a plan for the year or entries in it.
func (s *Service) Year(ctx context.Context, householdID uuid.UUID, year int) (Year, error) {
	cats, err := s.q.ListCategories(ctx, store.ListCategoriesParams{HouseholdID: householdID, IncludeArchived: true})
	if err != nil {
		return Year{}, fmt.Errorf("listing categories: %w", err)
	}
	planRows, err := s.q.ListPlanAmounts(ctx, store.ListPlanAmountsParams{
		HouseholdID: householdID,
		Year:        int16(year), //nolint:gosec // G115: ParseYear bounds year to 2000..2100
	})
	if err != nil {
		return Year{}, fmt.Errorf("listing plan amounts: %w", err)
	}
	actualRows, err := s.q.CategoryMonthActuals(ctx, store.CategoryMonthActualsParams{
		HouseholdID: householdID,
		YearStart:   date(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)),
		YearEnd:     date(time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)),
	})
	if err != nil {
		return Year{}, fmt.Errorf("summing the year: %w", err)
	}

	// Plan rows of both shapes; each subcategory reads the one its period
	// says. Month indexes run 0 to 11.
	monthPlan := map[uuid.UUID]*[12]int64{}
	yearPlan := map[uuid.UUID]int64{}
	for _, r := range planRows {
		if !r.Month.Valid {
			yearPlan[r.CategoryID] = r.PlannedCents
			continue
		}
		if m := int(r.Month.Int16) - 1; m >= 0 && m < 12 {
			row(monthPlan, r.CategoryID)[m] = r.PlannedCents
		}
	}

	out := Year{
		Year:        year,
		Months:      make([]string, 12),
		Parents:     []YearParent{},
		YearlyItems: []YearYearlyItem{},
	}
	for m := range 12 {
		out.Months[m] = fmt.Sprintf("%04d-%02d", year, m+1)
	}
	if today := clock.Today(s.clock); today.Year() == year {
		i := int(today.Month()) - 1
		out.CurrentMonthIndex = &i
	}

	actual := map[uuid.UUID]*[12]int64{}
	for _, r := range actualRows {
		m := int(r.Month) - 1
		if m < 0 || m >= 12 {
			continue
		}
		row(actual, r.CategoryID)[m] = r.ActualCents
		out.DiscountsSavedCents[m] += r.DiscountCents
		out.TotalDiscountsSavedCents += r.DiscountCents
	}

	parents, children := groupCategories(cats)
	for _, p := range parents {
		if p.Kind == store.CategoryKindIncome {
			for _, c := range children[p.ID] {
				if c.PlanPeriod != store.PlanPeriodMonthly {
					continue // yearly income is never in income
				}
				for m := range 12 {
					out.Income.add(m, at(actual, c.ID, m), at(monthPlan, c.ID, m))
				}
			}
			continue
		}

		parent := YearParent{ID: p.ID, Slug: p.Slug.String, Name: p.Name, Categories: []YearCategory{}}
		for _, c := range children[p.ID] {
			_, active := actual[c.ID]
			if c.PlanPeriod == store.PlanPeriodYearly {
				planned := yearPlan[c.ID]
				if planned == 0 && !active {
					continue
				}
				item := YearYearlyItem{ID: c.ID, Name: c.Name, ParentID: p.ID, ParentName: p.Name, PlannedYearCents: planned}
				for m := range 12 {
					item.ActualCents[m] = at(actual, c.ID, m)
					item.TotalActualCents += item.ActualCents[m]
				}
				item.Over = item.TotalActualCents > planned
				out.YearlyItems = append(out.YearlyItems, item)
				continue
			}

			plans, hasRows := monthPlan[c.ID]
			hasPlan := hasRows && *plans != [12]int64{}
			if c.ArchivedAt != nil && !active && !hasPlan {
				continue
			}
			cat := YearCategory{ID: c.ID, Name: c.Name, Archived: c.ArchivedAt != nil}
			for m := range 12 {
				a, pl := at(actual, c.ID, m), at(monthPlan, c.ID, m)
				cat.add(m, a, pl)
				parent.add(m, a, pl)
				out.Spending.add(m, a, pl)
			}
			parent.Categories = append(parent.Categories, cat)
		}
		out.Parents = append(out.Parents, parent)
	}

	for m := range 12 {
		out.ResultCents[m] = out.Spending.PlannedCents[m] - out.Spending.ActualCents[m]
	}
	return out, nil
}

// row returns id's 12 months in rows, adding zeros when it has none yet.
func row(rows map[uuid.UUID]*[12]int64, id uuid.UUID) *[12]int64 {
	r, ok := rows[id]
	if !ok {
		r = &[12]int64{}
		rows[id] = r
	}
	return r
}

// at is id's amount for month m, 0 when it has none.
func at(rows map[uuid.UUID]*[12]int64, id uuid.UUID, m int) int64 {
	if r, ok := rows[id]; ok {
		return r[m]
	}
	return 0
}
