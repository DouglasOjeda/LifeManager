import type { ParentCategory } from "@/core/categories/api";
import type {
  MonthOverview,
  MonthParent,
  MonthState,
  YearlyItem,
} from "@/modules/budget/overview/api";
import type {
  Transaction,
  TransactionPage,
} from "@/modules/budget/transactions/api";
import { currentMonth } from "@/lib/dates";

/**
 * A plan for the stubbed API, for every year in `years`: monthly amounts
 * (the same each month) and yearly amounts, by subcategory id.
 */
export interface StubPlan {
  years: number[];
  monthly?: Record<string, number>;
  yearly?: Record<string, number>;
}

/** Spending is positive: expenses negated, refunds take away. */
const spent = (tx: Transaction) =>
  tx.kind === "income" ? tx.amount_cents : -tx.amount_cents;

/**
 * GET /budget/months/{month} the way 024 builds it, from in memory entries
 * and a plan. Close enough for the screens: no archived subcategories.
 */
export function buildMonthOverview(
  month: string,
  tree: ParentCategory[],
  transactions: Transaction[],
  plan: StubPlan | undefined,
): MonthOverview {
  const year = Number(month.slice(0, 4));
  const planned = plan?.years.includes(year) ? plan : undefined;
  const inMonth = transactions.filter((t) => t.occurred_on.startsWith(month));
  const inYearTo = transactions.filter(
    (t) =>
      t.occurred_on.startsWith(String(year)) &&
      t.occurred_on.slice(0, 7) <= month,
  );
  const now = currentMonth();
  const state: MonthState =
    month < now ? "past" : month > now ? "future" : "current";

  const out: MonthOverview = {
    month,
    state,
    spending: { actual_cents: 0, planned_cents: 0 },
    income: { actual_cents: 0, planned_cents: 0 },
    result: { direction: "under", amount_cents: 0 },
    discounts: { saved_cents: 0, count: 0 },
    plan_warning: null,
    pending_recurring_count: 0,
    parents: [],
    yearly_items: [],
  };
  for (const t of inMonth) {
    if (t.discount_cents !== null) {
      out.discounts.saved_cents += t.discount_cents;
      out.discounts.count++;
    }
  }

  let yearlyPlanned = 0;
  for (const p of tree) {
    if (p.kind === "income") {
      for (const c of p.children) {
        out.income.planned_cents += planned?.monthly?.[c.id] ?? 0;
        out.income.actual_cents += inMonth
          .filter((t) => t.category.id === c.id)
          .reduce((s, t) => s + spent(t), 0);
      }
      continue;
    }
    const parent: MonthParent = {
      id: p.id,
      slug: p.slug,
      name: p.name,
      actual_cents: 0,
      planned_cents: 0,
      over: false,
      empty: true,
      categories: [],
    };
    for (const c of p.children) {
      const entries = inMonth.filter((t) => t.category.id === c.id);
      const actual = entries.reduce((s, t) => s + spent(t), 0);
      if (c.plan_period === "yearly") {
        const yearPlan = planned?.yearly?.[c.id] ?? 0;
        yearlyPlanned += yearPlan;
        const ytdEntries = inYearTo.filter((t) => t.category.id === c.id);
        if (yearPlan === 0 && ytdEntries.length === 0) continue;
        const ytd = ytdEntries.reduce((s, t) => s + spent(t), 0);
        const item: YearlyItem = {
          id: c.id,
          name: c.name,
          parent_name: p.name,
          actual_this_month_cents: actual,
          actual_year_to_date_cents: ytd,
          planned_year_cents: yearPlan,
          over: ytd > yearPlan,
        };
        out.yearly_items.push(item);
        continue;
      }
      const plannedCents = planned?.monthly?.[c.id] ?? 0;
      const empty = plannedCents === 0 && entries.length === 0;
      parent.categories.push({
        id: c.id,
        name: c.name,
        archived: false,
        actual_cents: actual,
        planned_cents: plannedCents,
        over: actual > plannedCents,
        empty,
        count: entries.length,
      });
      parent.actual_cents += actual;
      parent.planned_cents += plannedCents;
      if (!empty) parent.empty = false;
    }
    parent.over = parent.actual_cents > parent.planned_cents;
    out.spending.actual_cents += parent.actual_cents;
    out.spending.planned_cents += parent.planned_cents;
    out.parents.push(parent);
  }

  const diff = out.spending.planned_cents - out.spending.actual_cents;
  out.result =
    diff < 0
      ? { direction: "over", amount_cents: -diff }
      : { direction: "under", amount_cents: diff };
  const over =
    out.spending.planned_cents +
    Math.floor(yearlyPlanned / 12) -
    out.income.planned_cents;
  if (over > 0) out.plan_warning = { spending_over_income_cents: over };
  return out;
}

/**
 * GET /budget/transactions with its filters (month, category_id,
 * parent_id, plan_period, discounted, kind), newest first, `pageSize` at a time. The cursor
 * is the offset.
 */
export function listTransactions(
  query: string,
  tree: ParentCategory[],
  transactions: Transaction[],
  pageSize: number,
): TransactionPage {
  const params = new URLSearchParams(query);
  const month = params.get("month");
  const categoryId = params.get("category_id");
  const parentId = params.get("parent_id");
  const discounted = params.get("discounted") === "true";
  const kind = params.get("kind");
  const planPeriod = params.get("plan_period");
  const offset = Number(params.get("cursor") ?? "0");
  const parentOf = new Map(
    tree.flatMap((p) => p.children.map((c) => [c.id, p.id] as const)),
  );
  const periodOf = new Map(
    tree.flatMap((p) => p.children.map((c) => [c.id, c.plan_period] as const)),
  );

  const matching = transactions
    .filter(
      (t) =>
        (!month || t.occurred_on.startsWith(month)) &&
        (!categoryId || t.category.id === categoryId) &&
        (!parentId || parentOf.get(t.category.id) === parentId) &&
        (!planPeriod || periodOf.get(t.category.id) === planPeriod) &&
        (!discounted || t.original_cents !== null) &&
        (!kind || t.kind === kind),
    )
    .sort(
      (a, b) =>
        b.occurred_on.localeCompare(a.occurred_on) ||
        b.created_at.localeCompare(a.created_at),
    );
  const items = matching.slice(offset, offset + pageSize);
  const next = offset + pageSize;
  return {
    items,
    next_cursor: next < matching.length ? String(next) : null,
    total_display_cents: matching.reduce((s, t) => s + spent(t), 0),
    total_discount_cents: matching.reduce(
      (s, t) => s + (t.discount_cents ?? 0),
      0,
    ),
  };
}
