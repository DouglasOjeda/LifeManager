package overview_test

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/overview"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// TestYear builds a 2026 with entries, refunds, discounts, a yearly item,
// yearly income, an archived subcategory and a period switch, then checks
// every month of the year view against the month endpoint, plus a few
// exact numbers.
func TestYear(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	restaurants := f.cat(t, "food", "Restaurants")
	rent := f.cat(t, "housing", "Rent/Mortgage")
	carInsurance := f.cat(t, "transportation", "Car Insurance")
	gas := f.cat(t, "transportation", "Gas")
	fitness := f.cat(t, "health", "Fitness")
	haircut := f.cat(t, "personal", "Haircut")
	clothing := f.cat(t, "personal", "Clothing")
	paycheck := f.cat(t, "income", "Paycheck")
	bonus := f.cat(t, "income", "Other Income")

	f.plan(t, 2026, groceries, `{"every_month":35000}`)
	f.plan(t, 2026, restaurants, `{"months":[1000,2000,3000,4000,5000,6000,7000,8000,9000,10500,20000,10000]}`)
	f.plan(t, 2026, rent, `{"every_month":150000}`)
	f.plan(t, 2026, carInsurance, `{"yearly":120000}`)
	f.plan(t, 2026, paycheck, `{"every_month":420000}`)
	f.plan(t, 2026, fitness, `{"every_month":5000}`)
	f.patch(t, "/categories/"+fitness.String(), `{"plan_period":"yearly"}`) // its monthly rows linger, ignored
	f.patch(t, "/categories/"+bonus.String(), `{"plan_period":"yearly"}`)
	f.plan(t, 2026, bonus, `{"yearly":500000}`)

	for _, e := range []struct {
		cat              uuid.UUID
		date             string
		amount, original int64
	}{
		{groceries, "2026-01-01", -20000, 22000},
		{groceries, "2026-01-31", -15000, 0},
		{groceries, "2026-02-14", 3000, 0}, // refund only: below zero
		{groceries, "2026-06-30", -36000, 0},
		{groceries, "2026-12-01", -9000, 10000},
		{groceries, "2027-01-01", -7777, 0},
		{groceries, "2025-12-31", -8888, 0},
		{restaurants, "2026-03-03", -2999, 0},
		{restaurants, "2026-11-20", -25000, 0},
		{rent, "2026-01-01", -150000, 160000},
		{rent, "2026-07-01", -150000, 0},
		{rent, "2026-07-15", -100000, 0}, // July goes over
		{carInsurance, "2026-03-10", -60000, 65000},
		{carInsurance, "2026-09-10", -70000, 0},
		{gas, "2026-04-04", -4000, 0},
		{fitness, "2026-05-05", -4000, 0},
		{haircut, "2026-08-08", -3000, 0},
		{paycheck, "2026-01-15", 420000, 0},
		{paycheck, "2026-12-15", 430000, 0},
		{bonus, "2026-03-01", 500000, 0},
	} {
		f.insert(t, e.cat, e.date, e.amount, e.original)
	}
	for _, id := range []uuid.UUID{haircut, clothing} {
		f.post(t, "/categories/"+id.String()+"/archive", "")
	}

	y := f.year(t, 2026)

	t.Run("matches the month screen", func(t *testing.T) {
		for m, month := range y.Months {
			matchMonth(t, y, m, f.month(t, month))
		}
	})

	t.Run("numbers", func(t *testing.T) {
		if y.Year != 2026 || y.Months[0] != "2026-01" || y.Months[11] != "2026-12" || len(y.Months) != 12 {
			t.Errorf("year %d months %v, want 2026 January to December", y.Year, y.Months)
		}
		if y.CurrentMonthIndex == nil || *y.CurrentMonthIndex != 11 {
			t.Errorf("current_month_index = %v, want 11", y.CurrentMonthIndex)
		}

		g := findYearCat(t, y, groceries)
		wantActual := [12]int64{35000, -3000, 0, 0, 0, 36000, 0, 0, 0, 0, 0, 9000}
		if g.ActualCents != wantActual || g.TotalActualCents != 77000 || g.TotalPlannedCents != 420000 {
			t.Errorf("groceries = %+v, want %v totalling 77000 of 420000", g.YearAmounts, wantActual)
		}
		if r := findYearCat(t, y, restaurants); r.PlannedCents[9] != 10500 || r.ActualCents[10] != 25000 {
			t.Errorf("restaurants = %+v, want October's plan 10500 and November's 25000", r.YearAmounts)
		}

		// Yearly items and yearly income stay out of the table.
		if _, ok := lookupYearCat(y, carInsurance); ok {
			t.Error("car insurance is listed under its parent, want it only in yearly_items")
		}
		if y.Income.ActualCents[2] != 0 || y.Income.TotalActualCents != 850000 || y.Income.TotalPlannedCents != 12*420000 {
			t.Errorf("income = %+v, want the paychecks only", y.Income)
		}
		if y.Spending.TotalActualCents != 77000+27999+400000+4000+3000 {
			t.Errorf("spending total = %d, want groceries, restaurants, rent, gas and the haircut", y.Spending.TotalActualCents)
		}

		wantItems := []overview.YearYearlyItem{
			{ID: carInsurance, Name: "Car Insurance", ParentID: f.parent(t, "transportation"), ParentName: "Transportation",
				ActualCents: [12]int64{2: 60000, 8: 70000}, TotalActualCents: 130000, PlannedYearCents: 120000, Over: true},
			{ID: fitness, Name: "Fitness", ParentID: f.parent(t, "health"), ParentName: "Health",
				ActualCents: [12]int64{4: 4000}, TotalActualCents: 4000, Over: true},
		}
		items := slices.Clone(y.YearlyItems)
		slices.SortFunc(items, func(a, b overview.YearYearlyItem) int { return strings.Compare(a.Name, b.Name) })
		if !slices.Equal(items, wantItems) {
			t.Errorf("yearly_items = %+v, want %+v", items, wantItems)
		}

		// Every discount counts, the yearly item's too.
		if y.DiscountsSavedCents != [12]int64{0: 12000, 2: 5000, 11: 1000} || y.TotalDiscountsSavedCents != 18000 {
			t.Errorf("discounts = %v total %d, want 12000 in Jan, 5000 in Mar, 1000 in Dec", y.DiscountsSavedCents, y.TotalDiscountsSavedCents)
		}
		// February: 187000 planned, the refund makes actual -3000. July:
		// 192000 planned, 250000 of rent.
		if y.ResultCents[1] != 190000 || y.ResultCents[6] != -58000 {
			t.Errorf("result = %v, want 190000 under in Feb and 58000 over in Jul", y.ResultCents)
		}

		// Archived: haircut has an August entry and stays; clothing has
		// nothing all year and drops out.
		if h := findYearCat(t, y, haircut); !h.Archived || h.ActualCents[7] != 3000 {
			t.Errorf("haircut = %+v, want archived with its August entry", h)
		}
		if _, ok := lookupYearCat(y, clothing); ok {
			t.Error("archived clothing with nothing all year is listed")
		}

		var slugs []string
		for _, p := range y.Parents {
			slugs = append(slugs, p.Slug)
		}
		wantSlugs := []string{"housing", "food", "transportation", "utilities", "health", "personal", "entertainment", "giving", "savings", "other"}
		if !slices.Equal(slugs, wantSlugs) {
			t.Errorf("parents = %v, want %v", slugs, wantSlugs)
		}
	})

	t.Run("other years", func(t *testing.T) {
		next := f.year(t, 2027)
		if next.CurrentMonthIndex != nil {
			t.Errorf("2027 current_month_index = %d, want null", *next.CurrentMonthIndex)
		}
		if g := findYearCat(t, next, groceries); g.ActualCents[0] != 7777 || g.TotalPlannedCents != 0 {
			t.Errorf("2027 groceries = %+v, want only the Jan 1 entry and no plan", g.YearAmounts)
		}
		if len(next.YearlyItems) != 0 {
			t.Errorf("2027 yearly_items = %+v, want none", next.YearlyItems)
		}
		prev := f.year(t, 2025)
		if prev.Spending.TotalActualCents != 8888 || prev.Spending.ActualCents[11] != 8888 {
			t.Errorf("2025 spending = %+v, want the Dec 31 groceries only", prev.Spending)
		}
		for m, month := range prev.Months {
			matchMonth(t, prev, m, f.month(t, month))
		}
	})
}

func TestBadYear(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	for _, year := range []string{"1999", "2101", "026", "02026", "+2026", "2026-12", "abcd", "２０２６"} {
		b := wantError(t, f.send(t, http.MethodGet, "/budget/years/"+year, ""), http.StatusBadRequest, "validation_failed")
		if _, ok := b.Error.Fields["year"]; !ok {
			t.Errorf("%s: fields = %v, want year", year, b.Error.Fields)
		}
	}
	f.year(t, 2000)
	f.year(t, 2100)

	wantError(t, send(t, srv, nil, http.MethodGet, "/budget/years/2026", ""), http.StatusUnauthorized, "unauthenticated")
}

func TestYearHouseholdIsolation(t *testing.T) {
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
	v := viewer.year(t, 2026)
	if v.Spending.TotalActualCents != 700 || v.Spending.TotalPlannedCents != 0 || v.Income.TotalActualCents != 0 {
		t.Errorf("viewer spending %+v income %+v, want only its own 700", v.Spending, v.Income)
	}
	if v.TotalDiscountsSavedCents != 0 || len(v.YearlyItems) != 0 {
		t.Errorf("viewer discounts %d yearly %+v, want none of A's", v.TotalDiscountsSavedCents, v.YearlyItems)
	}
	ay := a.year(t, 2026)
	for i, p := range v.Parents {
		if p.ID == ay.Parents[i].ID {
			t.Errorf("viewer sees A's parent %s", p.Slug)
		}
	}

	// And A sees nothing of the viewer's.
	if ay.Spending.TotalActualCents != 20000 || ay.Spending.TotalPlannedCents != 12*35000 || ay.Income.TotalActualCents != 100000 {
		t.Errorf("A spending %+v income %+v, want only its own", ay.Spending, ay.Income)
	}
}

// year gets the year view and checks every total and rollup adds up.
func (f fixture) year(t *testing.T, year int) overview.Year {
	t.Helper()
	y := decode[overview.Year](t, f.send(t, http.MethodGet, "/budget/years/"+strconv.Itoa(year), ""), http.StatusOK)
	if y.Parents == nil || y.YearlyItems == nil {
		t.Fatalf("parents or yearly_items is null, want arrays")
	}
	var spending overview.YearAmounts
	for _, p := range y.Parents {
		var sum overview.YearAmounts
		for _, c := range p.Categories {
			checkTotals(t, c.Name, c.YearAmounts)
			addAmounts(&sum, c.YearAmounts)
		}
		checkTotals(t, p.Slug, p.YearAmounts)
		if p.YearAmounts != sum {
			t.Errorf("%s = %+v, subcategories add up to %+v", p.Slug, p.YearAmounts, sum)
		}
		addAmounts(&spending, p.YearAmounts)
	}
	if y.Spending != spending {
		t.Errorf("spending = %+v, parents add up to %+v", y.Spending, spending)
	}
	checkTotals(t, "income", y.Income)
	var discounts int64
	for m := range 12 {
		discounts += y.DiscountsSavedCents[m]
		if y.ResultCents[m] != y.Spending.PlannedCents[m]-y.Spending.ActualCents[m] {
			t.Errorf("result %d of %s, want spending planned minus actual", y.ResultCents[m], y.Months[m])
		}
	}
	if discounts != y.TotalDiscountsSavedCents {
		t.Errorf("total discounts %d, months add up to %d", y.TotalDiscountsSavedCents, discounts)
	}
	for _, it := range y.YearlyItems {
		var sum int64
		for _, a := range it.ActualCents {
			sum += a
		}
		if sum != it.TotalActualCents {
			t.Errorf("%s total %d, months add up to %d", it.Name, it.TotalActualCents, sum)
		}
	}
	return y
}

// matchMonth checks month index m of y against the month endpoint's m.
func matchMonth(t *testing.T, y overview.Year, m int, mo overview.Month) {
	t.Helper()
	at := func(a overview.YearAmounts) overview.Amounts {
		return overview.Amounts{ActualCents: a.ActualCents[m], PlannedCents: a.PlannedCents[m]}
	}
	if got := at(y.Spending); got != mo.Spending {
		t.Errorf("%s spending = %+v, month says %+v", mo.Month, got, mo.Spending)
	}
	if got := at(y.Income); got != mo.Income {
		t.Errorf("%s income = %+v, month says %+v", mo.Month, got, mo.Income)
	}
	wantResult := mo.Result.AmountCents
	if mo.Result.Direction == overview.DirectionOver {
		wantResult = -wantResult
	}
	if y.ResultCents[m] != wantResult {
		t.Errorf("%s result = %d, month says %+v", mo.Month, y.ResultCents[m], mo.Result)
	}
	if y.DiscountsSavedCents[m] != mo.Discounts.SavedCents {
		t.Errorf("%s discounts = %d, month says %d", mo.Month, y.DiscountsSavedCents[m], mo.Discounts.SavedCents)
	}

	if len(y.Parents) != len(mo.Parents) {
		t.Fatalf("%s: %d parents, month has %d", mo.Month, len(y.Parents), len(mo.Parents))
	}
	for i, p := range y.Parents {
		mp := mo.Parents[i]
		if p.ID != mp.ID || at(p.YearAmounts) != (overview.Amounts{ActualCents: mp.ActualCents, PlannedCents: mp.PlannedCents}) {
			t.Errorf("%s %s = %+v, month says %d of %d", mo.Month, p.Slug, at(p.YearAmounts), mp.ActualCents, mp.PlannedCents)
		}
		// Every subcategory the month lists is in the year with the same
		// numbers; the year's others (archived, empty this month) are 0.
		listed := map[uuid.UUID]overview.Category{}
		for _, c := range mp.Categories {
			listed[c.ID] = c
		}
		for _, c := range p.Categories {
			mc, ok := listed[c.ID]
			delete(listed, c.ID)
			want := overview.Amounts{ActualCents: mc.ActualCents, PlannedCents: mc.PlannedCents}
			if got := at(c.YearAmounts); got != want || (ok && mc.Archived != c.Archived) {
				t.Errorf("%s %s = %+v, month says %+v (listed %v)", mo.Month, c.Name, got, want, ok)
			}
		}
		for _, c := range listed {
			t.Errorf("%s: month lists %s, the year does not", mo.Month, c.Name)
		}
	}

	if len(y.YearlyItems) != len(mo.YearlyItems) {
		t.Fatalf("%s: %d yearly items, month has %d", mo.Month, len(y.YearlyItems), len(mo.YearlyItems))
	}
	for i, it := range y.YearlyItems {
		mi := mo.YearlyItems[i]
		var ytd int64
		for _, a := range it.ActualCents[:m+1] {
			ytd += a
		}
		if it.ID != mi.ID || it.ActualCents[m] != mi.ActualThisMonthCents || ytd != mi.ActualYearToDateCents || it.PlannedYearCents != mi.PlannedYearCents {
			t.Errorf("%s %s = %d this month, %d to date, of %d; month says %+v", mo.Month, it.Name, it.ActualCents[m], ytd, it.PlannedYearCents, mi)
		}
	}
}

func (f fixture) parent(t *testing.T, slug string) uuid.UUID {
	t.Helper()
	return f.queryID(t, `SELECT id FROM categories WHERE household_id = $1 AND slug = $2`, f.household, slug)
}

func checkTotals(t *testing.T, name string, a overview.YearAmounts) {
	t.Helper()
	var actual, planned int64
	for m := range 12 {
		actual += a.ActualCents[m]
		planned += a.PlannedCents[m]
	}
	if actual != a.TotalActualCents || planned != a.TotalPlannedCents {
		t.Errorf("%s totals %d/%d, months add up to %d/%d", name, a.TotalActualCents, a.TotalPlannedCents, actual, planned)
	}
}

func addAmounts(sum *overview.YearAmounts, a overview.YearAmounts) {
	for m := range 12 {
		sum.ActualCents[m] += a.ActualCents[m]
		sum.PlannedCents[m] += a.PlannedCents[m]
	}
	sum.TotalActualCents += a.TotalActualCents
	sum.TotalPlannedCents += a.TotalPlannedCents
}

func findYearCat(t *testing.T, y overview.Year, id uuid.UUID) overview.YearCategory {
	t.Helper()
	c, ok := lookupYearCat(y, id)
	if !ok {
		t.Fatalf("subcategory %s not in %d", id, y.Year)
	}
	return c
}

func lookupYearCat(y overview.Year, id uuid.UUID) (overview.YearCategory, bool) {
	for _, p := range y.Parents {
		for _, c := range p.Categories {
			if c.ID == id {
				return c, true
			}
		}
	}
	return overview.YearCategory{}, false
}
