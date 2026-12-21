import type { Account } from "@/core/accounts/api";
import type { ParentCategory, PlanPeriod } from "@/core/categories/api";
import type { Me } from "@/core/auth/api";
import type {
  PendingOccurrence,
  RecurringRule,
} from "@/modules/budget/recurring/api";
import type { Transaction } from "@/modules/budget/transactions/api";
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

/** A discounted grocery run on the Amex, as GET /budget/transactions/{id} returns it. */
export const groceriesTx: Transaction = {
  id: "tx-1",
  occurred_on: "2026-12-03",
  amount_cents: -4512,
  display_cents: 4512,
  is_refund: false,
  kind: "expense",
  description: "HEB weekly shop",
  notes: "",
  original_cents: 5200,
  discount_cents: 688,
  category: {
    id: "food-groceries",
    name: "Groceries",
    parent_id: "food",
    parent_name: "Food",
  },
  account: { id: "acc-amex", name: "Amex", type: "credit_card" },
  recurring: null,
  created_at: "2026-12-03T15:00:00Z",
};

/** Rent on the 1st, Auto, from Chase. */
export const rentRule: RecurringRule = {
  id: "rule-rent",
  name: "Rent",
  amount_cents: 150000,
  kind: "expense",
  category: {
    id: "housing-rent-mortgage",
    name: "Rent/Mortgage",
    parent_id: "housing",
    parent_name: "Housing",
  },
  account: { id: "acc-chase", name: "Chase Checking", type: "checking" },
  cadence: "monthly",
  day_of_month: 1,
  month_of_year: null,
  mode: "auto",
  starts_on: "2026-01-01",
  ends_on: null,
  paused: false,
  paused_at: null,
  next_due_on: "2027-01-01",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

/** A Netflix charge on the Amex waiting for a confirm. */
export const netflixPending: PendingOccurrence = {
  id: "occ-netflix",
  due_on: "2026-12-02",
  rule: { id: "rule-netflix", name: "Netflix" },
  amount_cents: 1549,
  kind: "expense",
  category: {
    id: "personal-subscriptions",
    name: "Subscriptions",
    parent_id: "personal",
    parent_name: "Personal",
  },
  account: { id: "acc-amex", name: "Amex", type: "credit_card" },
};
