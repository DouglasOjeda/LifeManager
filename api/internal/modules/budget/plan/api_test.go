package plan_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/plan"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

func TestSetWritesRows(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	restaurants := f.cat(t, "food", "Restaurants")
	carInsurance := f.cat(t, "transportation", "Car Insurance")

	t.Run("every_month writes 12 rows", func(t *testing.T) {
		c := f.put(t, 2027, groceries, `{"every_month":35000}`)
		if c.Months != every(35000) || !c.SameEveryMonth || c.YearlyCents != nil || c.PlanPeriod != store.PlanPeriodMonthly {
			t.Errorf("response = %+v", c)
		}
		if total, yearly := f.rows(t, 2027, groceries); total != 12 || yearly != 0 {
			t.Errorf("rows = %d (%d yearly), want 12 monthly", total, yearly)
		}
		// Setting again replaces, never adds.
		f.put(t, 2027, groceries, `{"every_month":40000}`)
		if total, _ := f.rows(t, 2027, groceries); total != 12 {
			t.Errorf("rows after second PUT = %d, want 12", total)
		}
	})

	t.Run("months writes 12 rows, zeros included", func(t *testing.T) {
		c := f.put(t, 2027, restaurants, `{"months":[10000,10000,0,10000,10000,10000,10000,10000,10000,10000,10000,25000]}`)
		want := every(10000)
		want[2], want[11] = 0, 25000
		if c.Months != want || c.SameEveryMonth {
			t.Errorf("response = %+v, want months %v and not same", c, want)
		}
		if total, _ := f.rows(t, 2027, restaurants); total != 12 {
			t.Errorf("rows = %d, want 12", total)
		}
	})

	t.Run("yearly writes 1 row", func(t *testing.T) {
		c := f.put(t, 2027, carInsurance, `{"yearly":120000}`)
		if c.YearlyCents == nil || *c.YearlyCents != 120000 || c.Months != [12]int64{} || c.PlanPeriod != store.PlanPeriodYearly {
			t.Errorf("response = %+v", c)
		}
		if total, yearly := f.rows(t, 2027, carInsurance); total != 1 || yearly != 1 {
			t.Errorf("rows = %d (%d yearly), want 1 yearly", total, yearly)
		}
	})

	t.Run("all zeros deletes", func(t *testing.T) {
		for _, tc := range []struct {
			cat  uuid.UUID
			body string
		}{
			{groceries, `{"every_month":0}`},
			{restaurants, `{"months":[0,0,0,0,0,0,0,0,0,0,0,0]}`},
			{carInsurance, `{"yearly":0}`},
		} {
			c := f.put(t, 2027, tc.cat, tc.body)
			if total, _ := f.rows(t, 2027, tc.cat); total != 0 {
				t.Errorf("%s: rows = %d, want 0", tc.body, total)
			}
			if c.Months != [12]int64{} || (c.YearlyCents != nil && *c.YearlyCents != 0) {
				t.Errorf("%s: response = %+v, want zeros", tc.body, c)
			}
		}
	})

	// Other years are untouched by a PUT.
	f.put(t, 2026, groceries, `{"every_month":30000}`)
	f.put(t, 2027, groceries, `{"every_month":0}`)
	if total, _ := f.rows(t, 2026, groceries); total != 12 {
		t.Errorf("2026 rows = %d, want 12", total)
	}
}

func TestSetValidation(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	carInsurance := f.cat(t, "transportation", "Car Insurance")
	food := f.parent(t, "food")

	for _, tc := range []struct {
		name  string
		cat   uuid.UUID
		body  string
		field string // "" when the 400 names no field
	}{
		{"yearly body on a monthly subcategory", groceries, `{"yearly":120000}`, "yearly"},
		{"every_month on a yearly subcategory", carInsurance, `{"every_month":10000}`, "every_month"},
		{"months on a yearly subcategory", carInsurance, `{"months":[1,1,1,1,1,1,1,1,1,1,1,1]}`, "months"},
		{"two shapes", groceries, `{"every_month":100,"months":[1,1,1,1,1,1,1,1,1,1,1,1]}`, ""},
		{"no shape", groceries, `{}`, ""},
		{"null counts as not sent", groceries, `{"every_month":null}`, ""},
		{"11 months", groceries, `{"months":[1,1,1,1,1,1,1,1,1,1,1]}`, "months"},
		{"13 months", groceries, `{"months":[1,1,1,1,1,1,1,1,1,1,1,1,1]}`, "months"},
		{"negative month", groceries, `{"months":[1,1,1,1,-1,1,1,1,1,1,1,1]}`, "months"},
		{"negative", groceries, `{"every_month":-1}`, "every_month"},
		{"too big", groceries, fmt.Sprintf(`{"every_month":%d}`, plan.MaxAmountCents+1), "every_month"},
		{"too big yearly", carInsurance, fmt.Sprintf(`{"yearly":%d}`, plan.MaxAmountCents+1), "yearly"},
		{"float", groceries, `{"every_month":12.5}`, "every_month"},
		{"unknown field", groceries, `{"monthly":100}`, "monthly"},
		{"parent category", food, `{"every_month":10000}`, "category_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := wantError(t, f.send(t, http.MethodPut, setPath(2027, tc.cat), tc.body), http.StatusBadRequest, "validation_failed")
			if tc.field != "" {
				if _, ok := b.Error.Fields[tc.field]; !ok {
					t.Errorf("fields = %v, want %q", b.Error.Fields, tc.field)
				}
			}
		})
	}

	// Nothing was written by any of them.
	var n int
	if err := srv.Pool.QueryRow(t.Context(), "SELECT count(*) FROM plan_amounts").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("plan rows = %d, want 0", n)
	}

	t.Run("bad years", func(t *testing.T) {
		for _, y := range []string{"1999", "2101", "abc", "-1", "99999999999"} {
			r := f.send(t, http.MethodPut, "/budget/plans/"+y+"/categories/"+groceries.String(), `{"every_month":1}`)
			wantError(t, r, http.StatusBadRequest, "validation_failed")
			wantError(t, f.send(t, http.MethodGet, "/budget/plans/"+y, ""), http.StatusBadRequest, "validation_failed")
		}
	})

	t.Run("unknown and malformed category ids are 404", func(t *testing.T) {
		wantError(t, f.send(t, http.MethodPut, setPath(2027, uuid.New()), `{"every_month":1}`), http.StatusNotFound, "not_found")
		wantError(t, f.send(t, http.MethodPut, "/budget/plans/2027/categories/nope", `{"every_month":1}`), http.StatusNotFound, "not_found")
	})
}

func TestPeriodSwitch(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	gym := f.cat(t, "health", "Fitness")

	f.put(t, 2027, gym, `{"every_month":5000}`)

	// Switched to yearly: the monthly rows are ignored, not lost.
	f.setPeriod(t, gym, store.PlanPeriodYearly)
	c := find(t, f.get(t, 2027), gym)
	if c.PlanPeriod != store.PlanPeriodYearly || c.YearlyCents == nil || *c.YearlyCents != 0 || c.Months != [12]int64{} {
		t.Errorf("after switch to yearly = %+v, want yearly 0", c)
	}
	if total, _ := f.rows(t, 2027, gym); total != 12 {
		t.Errorf("rows = %d, want the 12 monthly rows kept", total)
	}

	// Switched back with no PUT in between: the monthly rows read again.
	f.setPeriod(t, gym, store.PlanPeriodMonthly)
	c = find(t, f.get(t, 2027), gym)
	if c.Months != every(5000) || c.YearlyCents != nil {
		t.Errorf("after switch back = %+v, want 5000 every month", c)
	}

	// Yearly again, and a PUT: it replaces both shapes.
	f.setPeriod(t, gym, store.PlanPeriodYearly)
	f.put(t, 2027, gym, `{"yearly":50000}`)
	if total, yearly := f.rows(t, 2027, gym); total != 1 || yearly != 1 {
		t.Errorf("rows = %d (%d yearly), want only the yearly row", total, yearly)
	}
	c = find(t, f.get(t, 2027), gym)
	if c.YearlyCents == nil || *c.YearlyCents != 50000 {
		t.Errorf("yearly = %+v, want 50000", c)
	}

	// Back to monthly: the yearly row is ignored and months are zero.
	f.setPeriod(t, gym, store.PlanPeriodMonthly)
	c = find(t, f.get(t, 2027), gym)
	if c.Months != [12]int64{} || c.YearlyCents != nil || !c.SameEveryMonth {
		t.Errorf("after switch back = %+v, want zero months", c)
	}
	p := f.get(t, 2027)
	if p.Totals.YearlyItemsCents != 0 {
		t.Errorf("yearly_items_cents = %d, want 0: the ignored yearly row still counts", p.Totals.YearlyItemsCents)
	}
	// A year whose only rows are ignored has no plan.
	if got := f.years(t); len(got) != 0 {
		t.Errorf("years = %v, want none", got)
	}
}

func TestGetTotals(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	restaurants := f.cat(t, "food", "Restaurants")
	gas := f.cat(t, "transportation", "Gas")
	carInsurance := f.cat(t, "transportation", "Car Insurance")
	paycheck := f.cat(t, "income", "Paycheck")
	other := f.cat(t, "income", "Other Income")
	charity := f.cat(t, "giving", "Charity")
	gifts := f.cat(t, "giving", "Gifts")

	f.put(t, 2027, groceries, `{"every_month":35000}`)
	f.put(t, 2027, restaurants, `{"months":[10000,10000,10000,10000,10000,10000,10000,10000,10000,10000,10000,30000]}`)
	f.put(t, 2027, gas, `{"every_month":15000}`)
	f.put(t, 2027, carInsurance, `{"yearly":120000}`)
	f.put(t, 2027, paycheck, `{"every_month":420000}`)
	f.put(t, 2027, gifts, `{"months":[0,0,0,0,0,0,0,0,0,0,0,50000]}`)
	// A yearly income item shows on its subcategory and in yearly_income
	// only, never in the monthly income.
	f.setPeriod(t, other, store.PlanPeriodYearly)
	f.put(t, 2027, other, `{"yearly":300000}`)
	// Another year must not leak in.
	f.put(t, 2026, groceries, `{"every_month":99999}`)

	// Archived with rows this year: shown. Archived without: hidden.
	for _, c := range []uuid.UUID{gifts, charity} {
		if r := f.send(t, http.MethodPost, "/categories/"+c.String()+"/archive", ""); r.Status != http.StatusOK {
			t.Fatalf("archiving: %d %s", r.Status, r.Body)
		}
	}

	r := f.send(t, http.MethodGet, "/budget/plans/2027", "")
	p := decode[plan.Plan](t, r, http.StatusOK)
	if p.Year != 2027 {
		t.Errorf("year = %d", p.Year)
	}

	food := findParent(t, p, "food")
	wantFood := every(45000)
	wantFood[11] = 65000
	if food.MonthlyCents != wantFood || food.Kind != store.CategoryKindExpense || food.Name != "Food" {
		t.Errorf("food = %+v, want monthly %v", food, wantFood)
	}
	if len(food.Categories) != 3 {
		t.Errorf("food has %d subcategories, want 3 (zero plans included)", len(food.Categories))
	}
	if c := find(t, p, f.cat(t, "food", "Coffee")); c.Months != [12]int64{} || !c.SameEveryMonth {
		t.Errorf("unplanned coffee = %+v, want zeros", c)
	}
	if c := find(t, p, restaurants); c.SameEveryMonth {
		t.Error("restaurants same_every_month = true, want false")
	}
	if c := find(t, p, groceries); !c.SameEveryMonth || c.Months != every(35000) {
		t.Errorf("groceries = %+v", c)
	}

	transport := findParent(t, p, "transportation")
	if transport.MonthlyCents != every(15000) {
		t.Errorf("transportation monthly = %v, want 15000 each: the yearly item must not spread", transport.MonthlyCents)
	}
	if c := find(t, p, carInsurance); c.YearlyCents == nil || *c.YearlyCents != 120000 || c.Months != [12]int64{} {
		t.Errorf("car insurance = %+v", c)
	}

	giving := findParent(t, p, "giving")
	if !has(p, gifts) || has(p, charity) {
		t.Errorf("giving = %+v, want archived Gifts (has rows) and not archived Charity (none)", giving.Categories)
	}
	if !find(t, p, gifts).Archived {
		t.Error("gifts archived = false")
	}

	income := findParent(t, p, "income")
	if income.MonthlyCents != every(420000) {
		t.Errorf("income monthly = %v", income.MonthlyCents)
	}

	wantExpense := every(35000 + 10000 + 15000)
	wantExpense[11] = 35000 + 30000 + 15000 + 50000
	if p.Totals.ExpenseMonthlyCents != wantExpense {
		t.Errorf("expense totals = %v, want %v", p.Totals.ExpenseMonthlyCents, wantExpense)
	}
	if p.Totals.IncomeMonthlyCents != every(420000) {
		t.Errorf("income totals = %v", p.Totals.IncomeMonthlyCents)
	}
	if p.Totals.YearlyItemsCents != 120000 {
		t.Errorf("yearly items = %d, want 120000", p.Totals.YearlyItemsCents)
	}
	if p.Totals.YearlyIncomeCents != 300000 {
		t.Errorf("yearly income = %d, want 300000", p.Totals.YearlyIncomeCents)
	}
	// Parents add up to the totals.
	var sum [12]int64
	for _, par := range p.Parents {
		if par.Kind != store.CategoryKindExpense {
			continue
		}
		for m, v := range par.MonthlyCents {
			sum[m] += v
		}
	}
	if sum != p.Totals.ExpenseMonthlyCents {
		t.Errorf("sum of expense parents = %v, want the totals %v", sum, p.Totals.ExpenseMonthlyCents)
	}

	// Exactly the documented keys, and every parent is there in order.
	var raw struct {
		Totals  map[string]json.RawMessage   `json:"totals"`
		Parents []map[string]json.RawMessage `json:"parents"`
	}
	if err := json.Unmarshal([]byte(r.Body), &raw); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(slices.Sorted(maps.Keys(raw.Totals)), ","); got != "expense_monthly_cents,income_monthly_cents,yearly_income_cents,yearly_items_cents" {
		t.Errorf("totals keys = %s", got)
	}
	if got := strings.Join(slices.Sorted(maps.Keys(raw.Parents[0])), ","); got != "categories,id,kind,monthly_cents,name,slug" {
		t.Errorf("parent keys = %s", got)
	}
	var slugs []string
	for _, par := range p.Parents {
		slugs = append(slugs, par.Slug)
	}
	if got := strings.Join(slugs, ","); got != "housing,food,transportation,utilities,health,personal,entertainment,giving,savings,other,income" {
		t.Errorf("parents = %s", got)
	}
	var cats []map[string]json.RawMessage
	if err := json.Unmarshal(raw.Parents[1]["categories"], &cats); err != nil {
		t.Fatal(err)
	}
	cat := cats[0]
	if got := strings.Join(slices.Sorted(maps.Keys(cat)), ","); got != "archived,id,months,name,plan_period,same_every_month,yearly_cents" {
		t.Errorf("category keys = %s", got)
	}
	if string(cat["yearly_cents"]) != "null" {
		t.Errorf("monthly yearly_cents = %s, want null", cat["yearly_cents"])
	}
}

func TestGetEmptyYear(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	p := f.get(t, 2030)
	if p.Totals != (plan.Totals{}) || len(p.Parents) != 11 {
		t.Errorf("empty year = %+v, want zero totals and all 11 parents", p)
	}
	if got := f.years(t); got == nil || len(got) != 0 {
		t.Errorf("years = %v, want an empty array", got)
	}
}

func TestCopy(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	coffee := f.cat(t, "food", "Coffee")
	carInsurance := f.cat(t, "transportation", "Car Insurance")
	hobbies := f.cat(t, "entertainment", "Hobbies")
	gym := f.cat(t, "health", "Fitness")

	f.put(t, 2026, groceries, `{"every_month":35000}`)
	f.put(t, 2026, carInsurance, `{"yearly":120000}`)
	f.put(t, 2026, hobbies, `{"every_month":2000}`)
	f.put(t, 2026, gym, `{"every_month":5000}`)
	// Archived: skipped.
	if r := f.send(t, http.MethodPost, "/categories/"+hobbies.String()+"/archive", ""); r.Status != http.StatusOK {
		t.Fatalf("archiving: %d %s", r.Status, r.Body)
	}
	// Switched to yearly after planning: its monthly rows no longer count,
	// so they are skipped too.
	f.setPeriod(t, gym, store.PlanPeriodYearly)

	copyPath := "/budget/plans/2027/copy-from/2026"
	got := decode[struct {
		Copied int `json:"copied"`
	}](t, f.send(t, http.MethodPost, copyPath, ""), http.StatusOK)
	if got.Copied != 13 {
		t.Errorf("copied = %d, want 13 (12 groceries + 1 car insurance)", got.Copied)
	}
	p := f.get(t, 2027)
	if find(t, p, groceries).Months != every(35000) || *find(t, p, carInsurance).YearlyCents != 120000 {
		t.Errorf("copied plan = %+v", p)
	}
	if has(p, hobbies) {
		t.Error("archived Hobbies was copied")
	}
	if total, _ := f.rows(t, 2027, gym); total != 0 {
		t.Errorf("gym rows in 2027 = %d, want 0", total)
	}
	// The source is untouched.
	if total, _ := f.rows(t, 2026, groceries); total != 12 {
		t.Errorf("2026 groceries rows = %d", total)
	}

	// The target has a plan now: 409, and nothing changes.
	f.put(t, 2027, coffee, `{"every_month":4000}`)
	wantError(t, f.send(t, http.MethodPost, copyPath, ""), http.StatusConflict, "conflict")
	wantError(t, f.send(t, http.MethodPost, copyPath+"?overwrite=false", ""), http.StatusConflict, "conflict")
	if total, _ := f.rows(t, 2027, coffee); total != 12 {
		t.Errorf("coffee rows after refused copy = %d, want 12", total)
	}

	// overwrite replaces the whole year.
	f.put(t, 2026, groceries, `{"every_month":40000}`)
	got = decode[struct {
		Copied int `json:"copied"`
	}](t, f.send(t, http.MethodPost, copyPath+"?overwrite=true", ""), http.StatusOK)
	if got.Copied != 13 {
		t.Errorf("copied = %d, want 13", got.Copied)
	}
	p = f.get(t, 2027)
	if find(t, p, groceries).Months != every(40000) {
		t.Errorf("groceries after overwrite = %v", find(t, p, groceries).Months)
	}
	if find(t, p, coffee).Months != [12]int64{} {
		t.Error("coffee survived the overwrite")
	}

	if got := f.years(t); !slices.Equal(got, []int{2026, 2027}) {
		t.Errorf("years = %v, want [2026 2027]", got)
	}

	// Copying from an empty year copies nothing.
	got = decode[struct {
		Copied int `json:"copied"`
	}](t, f.send(t, http.MethodPost, "/budget/plans/2028/copy-from/2020", ""), http.StatusOK)
	if got.Copied != 0 {
		t.Errorf("copied from empty = %d", got.Copied)
	}

	wantError(t, f.send(t, http.MethodPost, "/budget/plans/2027/copy-from/2027", ""), http.StatusBadRequest, "validation_failed")
	wantError(t, f.send(t, http.MethodPost, "/budget/plans/2027/copy-from/1999", ""), http.StatusBadRequest, "validation_failed")
	wantError(t, f.send(t, http.MethodPost, copyPath+"?overwrite=maybe", ""), http.StatusBadRequest, "validation_failed")
}

func TestCrossHousehold(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	a := newFixture(t, srv, store.HouseholdRoleOwner)
	b := newFixture(t, srv, store.HouseholdRoleOwner)
	aGroceries := a.cat(t, "food", "Groceries")
	a.put(t, 2026, aGroceries, `{"every_month":35000}`)

	// B cannot set A's subcategory: 404, and A's rows are unchanged.
	wantError(t, b.send(t, http.MethodPut, setPath(2026, aGroceries), `{"every_month":1}`), http.StatusNotFound, "not_found")
	wantError(t, b.send(t, http.MethodPut, setPath(2026, aGroceries), `{"every_month":0}`), http.StatusNotFound, "not_found")
	if total, _ := a.rows(t, 2026, aGroceries); total != 12 {
		t.Errorf("A's rows = %d, want 12", total)
	}

	// B sees none of A's plan.
	bp := b.get(t, 2026)
	if bp.Totals != (plan.Totals{}) || has(bp, aGroceries) {
		t.Errorf("B's plan = %+v, want empty and without A's subcategory", bp.Totals)
	}
	if got := b.years(t); len(got) != 0 {
		t.Errorf("B's years = %v, want none", got)
	}

	// B copying 2026 copies nothing of A's, and does not trip on A's 2027.
	a.put(t, 2027, aGroceries, `{"every_month":1}`)
	got := decode[struct {
		Copied int `json:"copied"`
	}](t, b.send(t, http.MethodPost, "/budget/plans/2027/copy-from/2026", ""), http.StatusOK)
	if got.Copied != 0 {
		t.Errorf("B copied %d rows, want 0", got.Copied)
	}
	// B overwriting 2027 leaves A's 2027 alone.
	b.send(t, http.MethodPost, "/budget/plans/2027/copy-from/2026?overwrite=true", "")
	if total, _ := a.rows(t, 2027, aGroceries); total != 12 {
		t.Errorf("A's 2027 rows = %d after B's overwrite, want 12", total)
	}

	// The database itself refuses a plan row pointing across households.
	_, err := srv.Pool.Exec(t.Context(),
		"INSERT INTO plan_amounts (household_id, year, category_id, month, planned_cents) VALUES ($1, 2026, $2, 1, 100)",
		b.household, aGroceries)
	if err == nil {
		t.Error("inserting a plan row for another household's subcategory worked, want a foreign key error")
	}
}

func TestRoles(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	viewer := newFixture(t, srv, store.HouseholdRoleViewer)
	groceries := viewer.cat(t, "food", "Groceries")

	// Viewers read.
	viewer.get(t, 2027)
	viewer.years(t)

	// Viewers cannot write.
	wantError(t, viewer.send(t, http.MethodPut, setPath(2027, groceries), `{"every_month":1}`), http.StatusForbidden, "forbidden")
	wantError(t, viewer.send(t, http.MethodPost, "/budget/plans/2027/copy-from/2026", ""), http.StatusForbidden, "forbidden")
	if total, _ := viewer.rows(t, 2027, groceries); total != 0 {
		t.Errorf("rows = %d, want 0", total)
	}

	// Editors write.
	editor := newFixture(t, srv, store.HouseholdRoleEditor)
	editor.put(t, 2027, editor.cat(t, "food", "Groceries"), `{"every_month":1}`)

	// No session: 401 everywhere.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/budget/plans/2027"},
		{http.MethodGet, "/budget/plans/years"},
		{http.MethodPut, setPath(2027, groceries)},
		{http.MethodPost, "/budget/plans/2027/copy-from/2026"},
	} {
		wantError(t, send(t, srv, nil, tc.method, tc.path, ""), http.StatusUnauthorized, "unauthenticated")
	}
}

// TestConcurrentSets is tabbing quickly through month fields: many saves of
// one subcategory at once. Every one must succeed, and the year must end
// with exactly one save's rows, not a mix.
func TestConcurrentSets(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	carInsurance := f.cat(t, "transportation", "Car Insurance")

	const n = 20
	for _, tc := range []struct {
		name  string
		cat   uuid.UUID
		body  func(i int) string
		rows  int
		check func(c plan.Category) bool
	}{
		{"every_month", groceries, func(i int) string { return fmt.Sprintf(`{"every_month":%d}`, (i+1)*100) }, 12,
			func(c plan.Category) bool { return c.SameEveryMonth && c.Months[0] > 0 }},
		{"yearly", carInsurance, func(i int) string { return fmt.Sprintf(`{"yearly":%d}`, (i+1)*100) }, 1,
			func(c plan.Category) bool { return c.YearlyCents != nil && *c.YearlyCents > 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			statuses := make([]int, n)
			errs := make([]error, n)
			var wg sync.WaitGroup
			start := make(chan struct{})
			for i := range n {
				wg.Add(1)
				go func() {
					defer wg.Done()
					req, err := http.NewRequestWithContext(t.Context(), http.MethodPut,
						srv.URL+"/api/v1"+setPath(2027, tc.cat), strings.NewReader(tc.body(i)))
					if err != nil {
						errs[i] = err
						return
					}
					req.Header.Set("Origin", testutil.AppOrigin)
					req.Header.Set("Content-Type", "application/json")
					req.AddCookie(f.cookie)
					<-start
					resp, err := srv.Client().Do(req)
					if err != nil {
						errs[i] = err
						return
					}
					_ = resp.Body.Close()
					statuses[i] = resp.StatusCode
				}()
			}
			close(start)
			wg.Wait()

			for i := range n {
				if errs[i] != nil {
					t.Errorf("save %d: %v", i, errs[i])
				} else if statuses[i] != http.StatusOK {
					t.Errorf("save %d: status %d, want 200", i, statuses[i])
				}
			}
			if total, _ := f.rows(t, 2027, tc.cat); total != tc.rows {
				t.Errorf("rows = %d, want %d", total, tc.rows)
			}
			if c := find(t, f.get(t, 2027), tc.cat); !tc.check(c) {
				t.Errorf("plan = %+v, want one save's amounts", c)
			}
		})
	}
}

// TestConcurrentSetAndCopy is saving a subcategory while "copy from last
// year" overwrites the same year. Every request must succeed: the copy and
// the saves take turns.
func TestConcurrentSetAndCopy(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	coffee := f.cat(t, "food", "Coffee")
	f.put(t, 2026, groceries, `{"every_month":35000}`)
	f.put(t, 2026, coffee, `{"every_month":4000}`)

	type req struct{ method, path, body string }
	var reqs []req
	for i := range 10 {
		reqs = append(reqs,
			req{http.MethodPost, "/budget/plans/2027/copy-from/2026?overwrite=true", ""},
			req{http.MethodPut, setPath(2027, groceries), fmt.Sprintf(`{"every_month":%d}`, (i+1)*100)},
			req{http.MethodPut, setPath(2027, coffee), fmt.Sprintf(`{"every_month":%d}`, (i+1)*10)},
		)
	}

	statuses := make([]int, len(reqs))
	errs := make([]error, len(reqs))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, rq := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var body io.Reader
			if rq.body != "" {
				body = strings.NewReader(rq.body)
			}
			r, err := http.NewRequestWithContext(t.Context(), rq.method, srv.URL+"/api/v1"+rq.path, body)
			if err != nil {
				errs[i] = err
				return
			}
			r.Header.Set("Origin", testutil.AppOrigin)
			if rq.body != "" {
				r.Header.Set("Content-Type", "application/json")
			}
			r.AddCookie(f.cookie)
			<-start
			resp, err := srv.Client().Do(r)
			if err != nil {
				errs[i] = err
				return
			}
			_ = resp.Body.Close()
			statuses[i] = resp.StatusCode
		}()
	}
	close(start)
	wg.Wait()

	for i, rq := range reqs {
		if errs[i] != nil {
			t.Errorf("%s %s: %v", rq.method, rq.path, errs[i])
		} else if statuses[i] != http.StatusOK {
			t.Errorf("%s %s: status %d, want 200", rq.method, rq.path, statuses[i])
		}
	}
	// Whoever went last, each subcategory has one whole plan.
	p := f.get(t, 2027)
	for _, c := range []uuid.UUID{groceries, coffee} {
		if total, _ := f.rows(t, 2027, c); total != 12 {
			t.Errorf("%s rows = %d, want 12", c, total)
		}
		if got := find(t, p, c); !got.SameEveryMonth || got.Months[0] == 0 {
			t.Errorf("%s plan = %+v, want one save's or the copy's amounts", c, got.Months)
		}
	}
}
