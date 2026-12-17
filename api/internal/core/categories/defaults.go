package categories

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

type defaultSub struct {
	name   string
	period store.PlanPeriod
}

type defaultParent struct {
	slug string
	name string
	kind store.CategoryKind
	subs []defaultSub
}

func monthly(names ...string) []defaultSub {
	out := make([]defaultSub, 0, len(names))
	for _, n := range names {
		out = append(out, defaultSub{name: n, period: store.PlanPeriodMonthly})
	}
	return out
}

// defaults are the fixed parents every household gets, with starter
// subcategories so the app is usable on day one. Order here is the default
// sort_order. Slugs are stable keys: never change one.
var defaults = []defaultParent{
	{"housing", "Housing", store.CategoryKindExpense, monthly("Rent/Mortgage", "Home Maintenance", "Home Insurance")},
	{"food", "Food", store.CategoryKindExpense, monthly("Groceries", "Restaurants", "Coffee")},
	{"transportation", "Transportation", store.CategoryKindExpense, []defaultSub{
		{"Gas", store.PlanPeriodMonthly},
		{"Car Maintenance", store.PlanPeriodMonthly},
		{"Car Insurance", store.PlanPeriodYearly}, // the example of a yearly item
		{"Parking/Tolls", store.PlanPeriodMonthly},
	}},
	{"utilities", "Utilities", store.CategoryKindExpense, monthly("Electric", "Water", "Internet", "Phone")},
	{"health", "Health", store.CategoryKindExpense, monthly("Medical", "Pharmacy", "Fitness")},
	{"personal", "Personal", store.CategoryKindExpense, monthly("Clothing", "Haircut", "Subscriptions")},
	{"entertainment", "Entertainment", store.CategoryKindExpense, monthly("Going Out", "Hobbies", "Travel")},
	{"giving", "Giving", store.CategoryKindExpense, monthly("Gifts", "Charity")},
	{"savings", "Savings", store.CategoryKindExpense, monthly("Emergency Fund", "General Savings")},
	{"other", "Other", store.CategoryKindExpense, monthly("Miscellaneous")},
	{"income", "Income", store.CategoryKindIncome, monthly("Paycheck", "Other Income")},
}

// SeedDefaults gives a household its fixed parent categories and their
// starter subcategories. It does nothing when the household already has
// parents, so calling it twice is safe.
//
// It takes q rather than the Service so the caller runs it inside a
// transaction (household.CreateUser uses the one that creates the
// household): a failed seed then leaves no half seeded tree behind.
func SeedDefaults(ctx context.Context, q *store.Queries, householdID uuid.UUID) error {
	n, err := q.CountParentCategories(ctx, householdID)
	if err != nil {
		return fmt.Errorf("counting parent categories: %w", err)
	}
	if n > 0 {
		return nil
	}
	for i, d := range defaults {
		parent, err := q.CreateParentCategory(ctx, store.CreateParentCategoryParams{
			HouseholdID: householdID,
			Slug:        d.slug,
			Name:        d.name,
			Kind:        d.kind,
			SortOrder:   int32(i), //nolint:gosec // G115: len(defaults) is tiny
		})
		if err != nil {
			return fmt.Errorf("seeding category %s: %w", d.slug, err)
		}
		// CreateSubcategory appends, so starters keep the order above.
		for _, s := range d.subs {
			if _, err := q.CreateSubcategory(ctx, store.CreateSubcategoryParams{
				HouseholdID: householdID,
				ParentID:    parent.ID,
				Name:        s.name,
				Kind:        d.kind,
				PlanPeriod:  s.period,
			}); err != nil {
				return fmt.Errorf("seeding subcategory %s/%s: %w", d.slug, s.name, err)
			}
		}
	}
	return nil
}
