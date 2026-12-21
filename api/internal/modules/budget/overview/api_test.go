package overview_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/overview"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// TestMonth builds a household with a 2026 plan and entries around
// December 2026, then checks exact numbers for December and its neighbours.
func TestMonth(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	restaurants := f.cat(t, "food", "Restaurants")
	coffee := f.cat(t, "food", "Coffee")
	rent := f.cat(t, "housing", "Rent/Mortgage")
	carInsurance := f.cat(t, "transportation", "Car Insurance")
	gas := f.cat(t, "transportation", "Gas")
	paycheck := f.cat(t, "income", "Paycheck")

	f.plan(t, 2026, groceries, `{"every_month":35000}`)
	// Each month different, so reading the wrong month's row shows.
	f.plan(t, 2026, restaurants, `{"months":[1000,2000,3000,4000,5000,6000,7000,8000,9000,10500,20000,10000]}`)
	f.plan(t, 2026, rent, `{"every_month":150000}`)
	f.plan(t, 2026, carInsurance, `{"yearly":120000}`)
	f.plan(t, 2026, paycheck, `{"every_month":420000}`)

	// December 2026.
	f.insert(t, groceries, "2026-12-01", -20000, 22000) // saved 20.00
	f.insert(t, groceries, "2026-12-10", 3000, 0)       // refund
	f.insert(t, groceries, "2026-12-31", -5000, 0)
	f.insert(t, restaurants, "2026-12-05", -12000, 0)
	f.insert(t, coffee, "2026-12-06", -500, 0)             // no plan
	f.insert(t, rent, "2026-12-01", -150000, 160000)       // saved 100.00
	f.insert(t, carInsurance, "2026-12-20", -30000, 35000) // saved 50.00, yearly
	f.insert(t, paycheck, "2026-12-15", 420000, 0)
	f.insert(t, paycheck, "2026-12-31", 10000, 0)
	// Around it.
	f.insert(t, groceries, "2026-11-30", -9999, 0)
	f.insert(t, groceries, "2027-01-01", -7777, 0)
	f.insert(t, carInsurance, "2026-03-10", -60000, 0)
	f.insert(t, carInsurance, "2027-01-02", -1000, 0)
	f.insert(t, gas, "2025-12-31", -4000, 0)

	t.Run("december", func(t *testing.T) {
		m := f.month(t, "2026-12")
		if m.Month != "2026-12" || m.State != overview.StateCurrent {
			t.Errorf("month %s state %s, want 2026-12 current", m.Month, m.State)
		}

		g := findCat(t, m, groceries)
		if g.ActualCents != 22000 || g.PlannedCents != 35000 || g.Count != 3 || g.Over || g.Empty {
			t.Errorf("groceries = %+v, want 22000 of 35000 (refund taken off), 3 entries, not over", g)
		}
		if r := findCat(t, m, restaurants); r.ActualCents != 12000 || r.PlannedCents != 10000 || !r.Over {
			t.Errorf("restaurants = %+v, want 12000 of 10000, over", r)
		}
		if c := findCat(t, m, coffee); c.ActualCents != 500 || c.PlannedCents != 0 || !c.Over || c.Empty {
			t.Errorf("coffee = %+v, want 500 with no plan, over", c)
		}
		if r := findCat(t, m, rent); r.ActualCents != 150000 || r.PlannedCents != 150000 || r.Over {
			t.Errorf("rent = %+v, want exactly on plan, not over", r)
		}

		food := findParent(t, m, "food")
		if food.ActualCents != 34500 || food.PlannedCents != 45000 || food.Over || food.Empty || food.Name != "Food" {
			t.Errorf("food = %+v, want 34500 of 45000", food)
		}

		// Yearly items stay out of spending, parents and the result.
		transportation := findParent(t, m, "transportation")
		if transportation.ActualCents != 0 || transportation.PlannedCents != 0 || !transportation.Empty {
			t.Errorf("transportation = %+v, want empty: car insurance is a yearly item", transportation)
		}
		if _, ok := lookupCat(m, carInsurance); ok {
			t.Errorf("car insurance is listed under its parent, want it only in yearly_items")
		}
		if m.Spending != (overview.Amounts{ActualCents: 184500, PlannedCents: 195000}) {
			t.Errorf("spending = %+v, want 184500 of 195000", m.Spending)
		}
		if m.Result != (overview.Result{Direction: overview.DirectionUnder, AmountCents: 10500}) {
			t.Errorf("result = %+v, want 10500 under", m.Result)
		}
		if m.Income != (overview.Amounts{ActualCents: 430000, PlannedCents: 420000}) {
			t.Errorf("income = %+v, want 430000 of 420000", m.Income)
		}

		want := []overview.YearlyItem{{
			ID:                    carInsurance,
			Name:                  "Car Insurance",
			ParentName:            "Transportation",
			ActualThisMonthCents:  30000,
			ActualYearToDateCents: 90000,
			PlannedYearCents:      120000,
		}}
		if !slices.Equal(m.YearlyItems, want) {
			t.Errorf("yearly_items = %+v, want %+v", m.YearlyItems, want)
		}

		// Discounts count every discounted entry, the yearly item's too,
		// and change nothing else: groceries is 22000 paid, not 24000.
		if m.Discounts != (overview.Discounts{SavedCents: 17000, Count: 3}) {
			t.Errorf("discounts = %+v, want 17000 over 3 entries", m.Discounts)
		}
		if m.PlanWarning != nil {
			t.Errorf("plan_warning = %+v, want none", *m.PlanWarning)
		}
		if m.PendingRecurringCount != 0 {
			t.Errorf("pending_recurring_count = %d, want 0", m.PendingRecurringCount)
		}

		// Only expense parents, in their fixed order, every one returned.
		var slugs []string
		for _, p := range m.Parents {
			slugs = append(slugs, p.Slug)
		}
		wantSlugs := []string{"housing", "food", "transportation", "utilities", "health", "personal", "entertainment", "giving", "savings", "other"}
		if !slices.Equal(slugs, wantSlugs) {
			t.Errorf("parents = %v, want %v", slugs, wantSlugs)
		}
		if p := findParent(t, m, "utilities"); !p.Empty || len(p.Categories) != 4 {
			t.Errorf("utilities = %+v, want empty with its 4 empty subcategories", p)
		}
		housing := findParent(t, m, "housing")
		if housing.Empty || len(housing.Categories) != 3 || !housing.Categories[1].Empty || housing.Categories[0].ID != rent {
			t.Errorf("housing = %+v, want rent first and two empty subcategories", housing)
		}
	})

	t.Run("month boundaries", func(t *testing.T) {
		nov := f.month(t, "2026-11")
		if nov.State != overview.StatePast {
			t.Errorf("november state = %s, want past", nov.State)
		}
		if g := findCat(t, nov, groceries); g.ActualCents != 9999 || g.Count != 1 {
			t.Errorf("november groceries = %+v, want only the Nov 30 entry", g)
		}
		if r := findCat(t, nov, restaurants); r.PlannedCents != 20000 || r.Empty {
			t.Errorf("november restaurants = %+v, want November's plan of 20000", r)
		}
		if nov.Income.ActualCents != 0 || nov.Income.PlannedCents != 420000 || nov.Discounts != (overview.Discounts{}) {
			t.Errorf("november income %+v discounts %+v, want 0 of 420000 and none", nov.Income, nov.Discounts)
		}
		if y, ok := findYearly(nov, carInsurance); !ok || y.ActualThisMonthCents != 0 || y.ActualYearToDateCents != 60000 {
			t.Errorf("november car insurance = %+v, want 0 this month, 60000 year to date", y)
		}

		jan := f.month(t, "2027-01")
		if jan.State != overview.StateFuture {
			t.Errorf("january state = %s, want future", jan.State)
		}
		if g := findCat(t, jan, groceries); g.ActualCents != 7777 || g.PlannedCents != 0 || !g.Over {
			t.Errorf("january groceries = %+v, want 7777 with no 2027 plan", g)
		}
		// A new year starts year to date over, and 2026's plan does not carry.
		want := overview.YearlyItem{ID: carInsurance, Name: "Car Insurance", ParentName: "Transportation",
			ActualThisMonthCents: 1000, ActualYearToDateCents: 1000, PlannedYearCents: 0, Over: true}
		if y, ok := findYearly(jan, carInsurance); !ok || y != want {
			t.Errorf("january car insurance = %+v, want %+v", y, want)
		}
		if jan.Result != (overview.Result{Direction: overview.DirectionOver, AmountCents: 7777}) {
			t.Errorf("january result = %+v, want 7777 over", jan.Result)
		}

		// Only the yearly item's own year counts: Jan 2026 sees the March
		// payment as activity this year, not as year to date.
		jan26 := f.month(t, "2026-01")
		if y, ok := findYearly(jan26, carInsurance); !ok || y.ActualYearToDateCents != 0 || y.ActualThisMonthCents != 0 {
			t.Errorf("january 2026 car insurance = %+v, want 0 year to date", y)
		}
		if p := findParent(t, jan26, "transportation"); p.ActualCents != 0 {
			t.Errorf("january 2026 transportation = %+v, want the Dec 31 2025 gas left out", p)
		}

		dec25 := f.month(t, "2025-12")
		if g := findCat(t, dec25, gas); g.ActualCents != 4000 {
			t.Errorf("december 2025 gas = %+v, want 4000", g)
		}
		if _, ok := findYearly(dec25, carInsurance); ok {
			t.Errorf("december 2025 lists car insurance, want no yearly items: no plan or entries that year")
		}
	})
}

func TestState(t *testing.T) {
	t.Parallel()
	// 03:30 UTC on December 1 is still November 30 in Chicago.
	srv := testutil.NewTestServerWithClock(t, clock.Fixed(time.Date(2026, 12, 1, 3, 30, 0, 0, time.UTC).In(chicago)))
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	for month, want := range map[string]overview.State{
		"2025-11": overview.StatePast,
		"2026-10": overview.StatePast,
		"2026-11": overview.StateCurrent,
		"2026-12": overview.StateFuture,
		"2027-11": overview.StateFuture,
	} {
		if got := f.month(t, month).State; got != want {
			t.Errorf("%s state = %s, want %s", month, got, want)
		}
	}
}

func TestPlanWarning(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	f.plan(t, 2026, f.cat(t, "income", "Paycheck"), `{"every_month":100000}`)
	f.plan(t, 2026, f.cat(t, "food", "Groceries"), `{"every_month":90000}`)
	carInsurance := f.cat(t, "transportation", "Car Insurance")

	// 120011 / 12 rounds down to 10000: 90000 + 10000 is not more than
	// 100000.
	f.plan(t, 2026, carInsurance, `{"yearly":120011}`)
	if m := f.month(t, "2026-06"); m.PlanWarning != nil {
		t.Errorf("at the boundary plan_warning = %+v, want none", *m.PlanWarning)
	}

	// 120012 / 12 is 10001: one cent over.
	f.plan(t, 2026, carInsurance, `{"yearly":120012}`)
	m := f.month(t, "2026-06")
	if m.PlanWarning == nil || m.PlanWarning.SpendingOverIncomeCents != 1 {
		t.Errorf("one cent over plan_warning = %+v, want 1", m.PlanWarning)
	}
	// It is about the plan, not the spending result.
	if m.Spending.PlannedCents != 90000 || m.Result != (overview.Result{Direction: overview.DirectionUnder, AmountCents: 90000}) {
		t.Errorf("spending %+v result %+v, want the yearly item left out", m.Spending, m.Result)
	}

	// Yearly income is not in income, but its twelfth (rounded down) goes
	// on the income side of the warning: 12 / 12 = 1 cent cancels the one
	// cent over.
	bonus := f.cat(t, "income", "Other Income")
	f.patch(t, "/categories/"+bonus.String(), `{"plan_period":"yearly"}`)
	f.plan(t, 2026, bonus, `{"yearly":23}`)
	f.insert(t, bonus, "2026-06-01", 500000, 0)
	m = f.month(t, "2026-06")
	if m.Income != (overview.Amounts{ActualCents: 0, PlannedCents: 100000}) {
		t.Errorf("income = %+v, want yearly income left out", m.Income)
	}
	if m.PlanWarning != nil {
		t.Errorf("yearly income 23 (twelfth 1) plan_warning = %+v, want none", *m.PlanWarning)
	}
	if _, ok := findYearly(m, bonus); ok {
		t.Errorf("yearly income is listed as a yearly item")
	}
	// 11 / 12 rounds down to 0: the one cent over is back.
	f.plan(t, 2026, bonus, `{"yearly":11}`)
	if m = f.month(t, "2026-06"); m.PlanWarning == nil || m.PlanWarning.SpendingOverIncomeCents != 1 {
		t.Errorf("yearly income 11 (twelfth 0) plan_warning = %+v, want 1", m.PlanWarning)
	}
}

// Douglas's plan: FSA and 401k planned yearly as both income (gross pay)
// and expenses. They must cancel instead of tipping the plan into a
// warning.
func TestPlanWarningYearlyInAndOut(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	f.plan(t, 2026, f.cat(t, "income", "Paycheck"), `{"every_month":588833}`)
	f.plan(t, 2026, f.cat(t, "food", "Groceries"), `{"every_month":545000}`)
	for _, c := range []struct {
		parent, name string
		yearly       int
	}{
		{"income", "FSA", 350000},
		{"income", "401k", 370000},
		{"health", "FSA", 350000},
		{"savings", "401k", 370000},
	} {
		parent := f.queryID(t, `SELECT id FROM categories WHERE household_id = $1 AND slug = $2`, f.household, c.parent)
		body := fmt.Sprintf(`{"name":%q,"parent_id":%q,"plan_period":"yearly"}`, c.name, parent)
		if r := f.send(t, http.MethodPost, "/categories", body); r.Status != http.StatusCreated {
			t.Fatalf("creating %s: %d %s", c.name, r.Status, r.Body)
		}
		f.plan(t, 2026, f.cat(t, c.parent, c.name), fmt.Sprintf(`{"yearly":%d}`, c.yearly))
	}
	m := f.month(t, "2026-03")
	if m.PlanWarning != nil {
		t.Errorf("plan_warning = %+v, want none: yearly in and out cancel", *m.PlanWarning)
	}
	if m.Spending.PlannedCents != 545000 || m.Income.PlannedCents != 588833 {
		t.Errorf("spending %+v income %+v, want monthly subcategories only", m.Spending, m.Income)
	}
}

func TestArchivedAndEmpty(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	haircut := f.cat(t, "personal", "Haircut")
	clothing := f.cat(t, "personal", "Clothing")
	subscriptions := f.cat(t, "personal", "Subscriptions")
	gifts := f.cat(t, "giving", "Gifts")
	charity := f.cat(t, "giving", "Charity")

	f.insert(t, haircut, "2026-12-03", -3000, 0)
	f.plan(t, 2026, gifts, `{"every_month":5000}`)
	for _, id := range []string{haircut.String(), clothing.String(), gifts.String(), charity.String()} {
		f.post(t, "/categories/"+id+"/archive", "")
	}

	m := f.month(t, "2026-12")
	personal := findParent(t, m, "personal")
	if personal.Empty || len(personal.Categories) != 2 {
		t.Fatalf("personal = %+v, want haircut and subscriptions", personal)
	}
	if h := findCat(t, m, haircut); !h.Archived || h.ActualCents != 3000 || h.Empty {
		t.Errorf("haircut = %+v, want archived with its entry", h)
	}
	if _, ok := lookupCat(m, clothing); ok {
		t.Errorf("archived clothing with nothing this month is listed")
	}
	if s := findCat(t, m, subscriptions); s.Archived || !s.Empty || s.Over {
		t.Errorf("subscriptions = %+v, want active and empty", s)
	}
	giving := findParent(t, m, "giving")
	if giving.Empty || len(giving.Categories) != 1 || giving.Categories[0].ID != gifts || !giving.Categories[0].Archived {
		t.Errorf("giving = %+v, want only archived gifts, kept for its plan", giving)
	}

	// The month before, haircut had nothing and drops out; gifts has a plan.
	nov := f.month(t, "2026-11")
	if _, ok := lookupCat(nov, haircut); ok {
		t.Errorf("november lists archived haircut with nothing that month")
	}
	if g := findCat(t, nov, gifts); g.PlannedCents != 5000 || g.Empty {
		t.Errorf("november gifts = %+v, want its plan", g)
	}

	// A month with nothing at all: every parent empty, still returned.
	empty := f.month(t, "2030-05")
	for _, p := range empty.Parents {
		if !p.Empty {
			t.Errorf("2030-05 %s = %+v, want empty", p.Slug, p)
		}
	}
	if len(empty.Parents) != 10 || len(empty.YearlyItems) != 0 || empty.Result != (overview.Result{Direction: overview.DirectionUnder}) {
		t.Errorf("2030-05 = %+v, want 10 empty parents, no yearly items, 0 under", empty)
	}
}

// After a period switch, plan rows of the old shape are ignored.
func TestPeriodSwitch(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	fitness := f.cat(t, "health", "Fitness")
	carInsurance := f.cat(t, "transportation", "Car Insurance")

	f.plan(t, 2026, fitness, `{"every_month":5000}`)
	f.plan(t, 2026, carInsurance, `{"yearly":120000}`)
	f.patch(t, "/categories/"+fitness.String(), `{"plan_period":"yearly"}`)
	f.patch(t, "/categories/"+carInsurance.String(), `{"plan_period":"monthly"}`)
	f.insert(t, fitness, "2026-12-02", -4000, 0)

	m := f.month(t, "2026-12")
	if m.Spending.PlannedCents != 0 || m.Spending.ActualCents != 0 {
		t.Errorf("spending = %+v, want 0: the monthly rows of a yearly subcategory are ignored", m.Spending)
	}
	if y, ok := findYearly(m, fitness); !ok || y.PlannedYearCents != 0 || y.ActualThisMonthCents != 4000 || !y.Over {
		t.Errorf("fitness = %+v, want a yearly item with no plan, over", y)
	}
	if c := findCat(t, m, carInsurance); c.PlannedCents != 0 || !c.Empty {
		t.Errorf("car insurance = %+v, want monthly with its yearly row ignored", c)
	}
	if _, ok := findYearly(m, carInsurance); ok || m.PlanWarning != nil {
		t.Errorf("car insurance still counts as a yearly item (warning %+v)", m.PlanWarning)
	}
}

func TestBadMonth(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	for _, month := range []string{"2026-13", "2026-00", "2026-1", "26-12", "2026-12-01", "abcd-ef", "1999-12", "2101-01", "２０２６-12"} {
		b := wantError(t, f.send(t, http.MethodGet, "/budget/months/"+month, ""), http.StatusBadRequest, "validation_failed")
		if _, ok := b.Error.Fields["month"]; !ok {
			t.Errorf("%s: fields = %v, want month", month, b.Error.Fields)
		}
	}
	// The bounds themselves are fine.
	f.month(t, "2000-01")
	f.month(t, "2100-12")

	wantError(t, send(t, srv, nil, http.MethodGet, "/budget/months/2026-12", ""), http.StatusUnauthorized, "unauthenticated")
}

func TestHouseholdIsolation(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	a := newFixture(t, srv, store.HouseholdRoleOwner)
	viewer := newFixture(t, srv, store.HouseholdRoleViewer)

	a.plan(t, 2026, a.cat(t, "food", "Groceries"), `{"every_month":35000}`)
	a.plan(t, 2026, a.cat(t, "transportation", "Car Insurance"), `{"yearly":120000}`)
	a.insert(t, a.cat(t, "food", "Groceries"), "2026-12-01", -20000, 22000)
	a.insert(t, a.cat(t, "income", "Paycheck"), "2026-12-01", 100000, 0)
	viewer.insert(t, viewer.cat(t, "food", "Coffee"), "2026-12-02", -700, 0)

	// The viewer reads its own household, and nothing of A's.
	m := viewer.month(t, "2026-12")
	if m.Spending != (overview.Amounts{ActualCents: 700}) || m.Income != (overview.Amounts{}) {
		t.Errorf("viewer spending %+v income %+v, want only its own 700", m.Spending, m.Income)
	}
	if m.Discounts != (overview.Discounts{}) || len(m.YearlyItems) != 0 {
		t.Errorf("viewer discounts %+v yearly %+v, want none of A's", m.Discounts, m.YearlyItems)
	}
	for _, p := range m.Parents {
		if p.ID == findParent(t, a.month(t, "2026-12"), p.Slug).ID {
			t.Errorf("viewer sees A's parent %s", p.Slug)
		}
	}

	// And A sees nothing of the viewer's.
	am := a.month(t, "2026-12")
	if am.Spending != (overview.Amounts{ActualCents: 20000, PlannedCents: 35000}) || am.Income.ActualCents != 100000 {
		t.Errorf("A spending %+v income %+v, want only its own", am.Spending, am.Income)
	}
}

// The parent screen's "All" list asks for plan_period=monthly, so a yearly
// item paid this month (car insurance under Transportation) stays out of
// it, the same as it stays out of the parent's total and counts. Without
// the filter the list would show it and its total would not match.
func TestParentListMatchesParent(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	gas := f.cat(t, "transportation", "Gas")
	parking := f.cat(t, "transportation", "Parking/Tolls")
	carInsurance := f.cat(t, "transportation", "Car Insurance")
	f.insert(t, gas, "2026-12-02", -4000, 0)
	f.insert(t, gas, "2026-12-09", -3500, 0)
	f.insert(t, parking, "2026-12-03", -800, 0)
	f.insert(t, carInsurance, "2026-12-05", -60000, 0)

	m := f.month(t, "2026-12")
	parent := findParent(t, m, "transportation")
	var count int64
	for _, c := range parent.Categories {
		count += c.Count
	}
	if parent.ActualCents != 8300 || count != 3 {
		t.Fatalf("transportation = %d over %d entries, want 8300 over 3", parent.ActualCents, count)
	}

	type list struct {
		Items []struct {
			Category struct {
				ID string `json:"id"`
			} `json:"category"`
		} `json:"items"`
		TotalDisplayCents int64 `json:"total_display_cents"`
	}
	path := fmt.Sprintf("/budget/transactions?month=2026-12&parent_id=%s", parent.ID)
	all := decode[list](t, f.send(t, http.MethodGet, path+"&plan_period=monthly", ""), http.StatusOK)
	if all.TotalDisplayCents != parent.ActualCents || int64(len(all.Items)) != count {
		t.Errorf("monthly list = %d over %d entries, want the parent's %d over %d", all.TotalDisplayCents, len(all.Items), parent.ActualCents, count)
	}
	for _, it := range all.Items {
		if it.Category.ID == carInsurance.String() {
			t.Error("monthly list includes the yearly car insurance")
		}
	}

	// The yearly filter is the other half, and no filter is both.
	yearly := decode[list](t, f.send(t, http.MethodGet, path+"&plan_period=yearly", ""), http.StatusOK)
	if yearly.TotalDisplayCents != 60000 || len(yearly.Items) != 1 {
		t.Errorf("yearly list = %+v, want the car insurance", yearly)
	}
	if y, ok := findYearly(m, carInsurance); !ok || y.ActualThisMonthCents != yearly.TotalDisplayCents {
		t.Errorf("yearly item = %+v, want this month's %d", y, yearly.TotalDisplayCents)
	}
	both := decode[list](t, f.send(t, http.MethodGet, path, ""), http.StatusOK)
	if both.TotalDisplayCents != 68300 || len(both.Items) != 4 {
		t.Errorf("unfiltered list = %d over %d entries, want 68300 over 4", both.TotalDisplayCents, len(both.Items))
	}
	wantError(t, f.send(t, http.MethodGet, path+"&plan_period=weekly", ""), http.StatusBadRequest, "validation_failed")
}
