package categories_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// The database itself refuses a subcategory whose parent is in another
// household, even if a service check were missed.
func TestParentMustBeInSameHousehold(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	a, _ := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)
	b, _ := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)
	seed(t, pool, a)

	var aFood uuid.UUID
	if err := pool.QueryRow(t.Context(), "SELECT id FROM categories WHERE household_id = $1 AND slug = 'food'", a).Scan(&aFood); err != nil {
		t.Fatal(err)
	}
	_, err := store.New(pool).CreateSubcategory(t.Context(), store.CreateSubcategoryParams{
		HouseholdID: b,
		ParentID:    aFood,
		Name:        "Sneaky",
		Kind:        store.CategoryKindExpense,
		PlanPeriod:  store.PlanPeriodMonthly,
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("err = %v, want a foreign key violation", err)
	}
}

// seed runs SeedDefaults in its own transaction, the way callers must.
func seed(t *testing.T, pool *pgxpool.Pool, householdID uuid.UUID) {
	t.Helper()
	err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		return categories.SeedDefaults(t.Context(), store.New(tx), householdID)
	})
	if err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func TestSeedDefaults(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	householdID, _ := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)

	seed(t, pool, householdID)

	const parents = "SELECT count(*) FROM categories WHERE household_id = $1 AND parent_id IS NULL"
	const subs = "SELECT count(*) FROM categories WHERE household_id = $1 AND parent_id IS NOT NULL"
	if n := countRows(t, pool, parents, householdID); n != 11 {
		t.Errorf("%d parents, want 11", n)
	}
	if n := countRows(t, pool, subs, householdID); n != 30 {
		t.Errorf("%d subcategories, want 30", n)
	}

	tree, err := categories.NewService(store.New(pool)).List(t.Context(), householdID, false)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, p := range tree {
		if p.SortOrder != int32(i) { //nolint:gosec // G115: i < 11
			t.Errorf("%s sort_order = %d, want %d", p.Slug, p.SortOrder, i)
		}
		wantKind := store.CategoryKindExpense
		if p.Slug == "income" {
			wantKind = store.CategoryKindIncome
		}
		if p.Kind != wantKind {
			t.Errorf("%s kind = %s, want %s", p.Slug, p.Kind, wantKind)
		}
		var children []string
		for j, c := range p.Children {
			children = append(children, c.Name)
			if c.Kind != p.Kind || c.Archived || c.SortOrder != int32(j) { //nolint:gosec // G115: j < 5
				t.Errorf("%s/%s = %+v, want kind %s, active, sort_order %d", p.Slug, c.Name, c, p.Kind, j)
			}
			wantPeriod := store.PlanPeriodMonthly
			if c.Name == "Car Insurance" {
				wantPeriod = store.PlanPeriodYearly
			}
			if c.PlanPeriod != wantPeriod {
				t.Errorf("%s plan_period = %s, want %s", c.Name, c.PlanPeriod, wantPeriod)
			}
		}
		got = append(got, p.Slug+"("+p.Name+"): "+strings.Join(children, ", "))
	}
	want := []string{
		"housing(Housing): Rent/Mortgage, Home Maintenance, Home Insurance",
		"food(Food): Groceries, Restaurants, Coffee",
		"transportation(Transportation): Gas, Car Maintenance, Car Insurance, Parking/Tolls",
		"utilities(Utilities): Electric, Water, Internet, Phone",
		"health(Health): Medical, Pharmacy, Fitness",
		"personal(Personal): Clothing, Haircut, Subscriptions",
		"entertainment(Entertainment): Going Out, Hobbies, Travel",
		"giving(Giving): Gifts, Charity",
		"savings(Savings): Emergency Fund, General Savings",
		"other(Other): Miscellaneous",
		"income(Income): Paycheck, Other Income",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("seeded tree:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// Calling it again creates nothing, even after the household changed
	// its tree.
	if _, err := pool.Exec(t.Context(), "UPDATE categories SET archived_at = now() WHERE household_id = $1 AND name = 'Coffee'", householdID); err != nil {
		t.Fatal(err)
	}
	seed(t, pool, householdID)
	if n := countRows(t, pool, "SELECT count(*) FROM categories WHERE household_id = $1", householdID); n != 41 {
		t.Errorf("%d categories after seeding twice, want 41", n)
	}

	// Another household gets its own copy.
	other, _ := testutil.CreateHouseholdWithUser(t, pool, store.HouseholdRoleOwner)
	seed(t, pool, other)
	if n := countRows(t, pool, "SELECT count(*) FROM categories WHERE household_id = $1", other); n != 41 {
		t.Errorf("%d categories in the second household, want 41", n)
	}
}
