import type { Account } from "@/core/accounts/api";
import type { ParentCategory, PlanPeriod } from "@/core/categories/api";
import type { Me } from "@/core/auth/api";
import { testMe } from "./renderApp";

export const viewerMe: Me = {
  ...testMe,
  household: { ...testMe.household, role: "viewer" },
};

/** The Cash account every new household gets (010). */
export const cashAccount: Account = {
  id: "acc-cash",
  name: "Cash",
  type: "cash",
  last4: null,
  sort_order: 0,
  archived: false,
};

// The seeded parents and starters, as in api/internal/core/categories/defaults.go.
const seed: [
  string,
  string,
  "expense" | "income",
  (string | [string, PlanPeriod])[],
][] = [
  [
    "housing",
    "Housing",
    "expense",
    ["Rent/Mortgage", "Home Maintenance", "Home Insurance"],
  ],
  ["food", "Food", "expense", ["Groceries", "Restaurants", "Coffee"]],
  [
    "transportation",
    "Transportation",
    "expense",
    ["Gas", "Car Maintenance", ["Car Insurance", "yearly"], "Parking/Tolls"],
  ],
  [
    "utilities",
    "Utilities",
    "expense",
    ["Electric", "Water", "Internet", "Phone"],
  ],
  ["health", "Health", "expense", ["Medical", "Pharmacy", "Fitness"]],
  ["personal", "Personal", "expense", ["Clothing", "Haircut", "Subscriptions"]],
  [
    "entertainment",
    "Entertainment",
    "expense",
    ["Going Out", "Hobbies", "Travel"],
  ],
  ["giving", "Giving", "expense", ["Gifts", "Charity"]],
  ["savings", "Savings", "expense", ["Emergency Fund", "General Savings"]],
  ["other", "Other", "expense", ["Miscellaneous"]],
  ["income", "Income", "income", ["Paycheck", "Other Income"]],
];

/**
 * The tree GET /categories returns for a freshly seeded household. Ids are
 * the slug ("food") for parents and slug-name ("food-coffee") for children.
 */
export function seededTree(): ParentCategory[] {
  return seed.map(([slug, name, kind, subs], i) => ({
    id: slug,
    slug,
    name,
    kind,
    sort_order: i,
    children: subs.map((s, j) => {
      const [subName, period] =
        typeof s === "string" ? [s, "monthly" as const] : s;
      return {
        id: `${slug}-${subName.toLowerCase().replaceAll(/[^a-z]+/g, "-")}`,
        name: subName,
        kind,
        plan_period: period,
        sort_order: j,
        archived: false,
      };
    }),
  }));
}
