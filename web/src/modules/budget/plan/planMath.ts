// The plan screen's math: what a row shows, live totals while typing, and
// the cached plan after a save. All amounts are integer cents.

import { formatCents } from "@/lib/money";
import type { Plan, PlanBody, PlanCategory } from "./api";

export const monthNames = [
  "Jan",
  "Feb",
  "Mar",
  "Apr",
  "May",
  "Jun",
  "Jul",
  "Aug",
  "Sep",
  "Oct",
  "Nov",
  "Dec",
] as const;

/**
 * What one amount field holds while it is edited: cents, null when it is
 * empty (which means $0), or "invalid" when the text does not parse.
 */
export type Entry = number | null | "invalid";

/** Typed but not yet saved values of one subcategory. */
export type Draft = { months: Entry[] } | { yearly: Entry };

/** Drafts by subcategory id. */
export type Drafts = Partial<Record<string, Draft>>;

export function entryCents(entry: Entry): number {
  return typeof entry === "number" ? entry : 0;
}

/** A saved amount as a field shows it: $0 is an empty field. */
export function toEntry(cents: number): Entry {
  return cents === 0 ? null : cents;
}

export function draftHasInvalid(draft: Draft): boolean {
  return "months" in draft
    ? draft.months.includes("invalid")
    : draft.yearly === "invalid";
}

export function sameEveryMonth(months: readonly number[]): boolean {
  return months.every((v) => v === months[0]);
}

function sum(values: readonly number[]): number {
  return values.reduce((a, b) => a + b, 0);
}

/** The average of 12 months, rounded to the cent. For display only. */
export function monthlyAverage(months: readonly number[]): number {
  return Math.round(sum(months) / months.length);
}

/** "$420" for whole dollars, "$420.50" otherwise. */
export function formatPlanAmount(cents: number): string {
  const text = formatCents(cents);
  return cents % 100 === 0 ? text.replace(/\.00$/, "") : text;
}

/** What a collapsed monthly row shows: one amount, or "Varies · avg $420". */
export function collapsedText(months: readonly number[]): string {
  return sameEveryMonth(months)
    ? formatPlanAmount(months[0] ?? 0)
    : `Varies · avg ${formatPlanAmount(monthlyAverage(months))}`;
}

/** "$500/mo", or "avg $500/mo" when the months differ. */
export function perMonthText(months: readonly number[]): string {
  return sameEveryMonth(months)
    ? `${formatPlanAmount(months[0] ?? 0)}/mo`
    : `avg ${formatPlanAmount(monthlyAverage(months))}/mo`;
}

/** A monthly subcategory's 12 amounts with its draft, if any, applied. */
export function liveMonths(category: PlanCategory, draft?: Draft): number[] {
  if (draft && "months" in draft) return draft.months.map(entryCents);
  return category.months;
}

/** A yearly subcategory's amount with its draft, if any, applied. */
export function liveYearly(category: PlanCategory, draft?: Draft): number {
  if (draft && "yearly" in draft) return entryCents(draft.yearly);
  return category.yearly_cents ?? 0;
}

export interface LiveTotals {
  /** Monthly expense subcategories, per month. */
  expenseMonthly: number[];
  /** Monthly income subcategories, per month. */
  incomeMonthly: number[];
  /** Yearly expense subcategories. Yearly income ones count nowhere. */
  yearlyItems: number;
  /** Each parent's monthly subcategories, per month, by parent id. */
  parents: Record<string, number[]>;
}

const zeros = () => Array.from({ length: 12 }, () => 0);

function addInto(target: number[], values: readonly number[]) {
  values.forEach((v, i) => {
    target[i] = (target[i] ?? 0) + v;
  });
}

/**
 * Adds up the plan the way the API does (022), with what is typed but not
 * saved yet counted in, so totals move as you type.
 */
export function liveTotals(plan: Plan, drafts: Drafts = {}): LiveTotals {
  const totals: LiveTotals = {
    expenseMonthly: zeros(),
    incomeMonthly: zeros(),
    yearlyItems: 0,
    parents: {},
  };
  for (const parent of plan.parents) {
    const parentMonths = zeros();
    for (const category of parent.categories) {
      const draft = drafts[category.id];
      if (category.plan_period === "yearly") {
        if (parent.kind === "expense") {
          totals.yearlyItems += liveYearly(category, draft);
        }
        continue;
      }
      addInto(parentMonths, liveMonths(category, draft));
    }
    totals.parents[parent.id] = parentMonths;
    addInto(
      parent.kind === "income" ? totals.incomeMonthly : totals.expenseMonthly,
      parentMonths,
    );
  }
  return totals;
}

/**
 * How many months plan to spend more than the planned income. Spending
 * counts a twelfth of the yearly items (rounded down), the same test as
 * the month screen's warning (024).
 */
export function monthsOverIncome(totals: LiveTotals): number {
  const yearlyShare = Math.floor(totals.yearlyItems / 12);
  return totals.expenseMonthly.filter(
    (spend, i) => spend + yearlyShare > (totals.incomeMonthly[i] ?? 0),
  ).length;
}

/** "Spending is above income in 3 months". */
export function overIncomeText(months: number): string {
  if (months >= 12) return "Spending is above income in every month";
  return `Spending is above income in ${months} ${months === 1 ? "month" : "months"}`;
}

export function findCategory(
  plan: Plan,
  categoryId: string,
): PlanCategory | undefined {
  for (const parent of plan.parents) {
    const found = parent.categories.find((c) => c.id === categoryId);
    if (found) return found;
  }
  return undefined;
}

/** The subcategory as the API will return it after saving `body`. */
export function applyBody(
  category: PlanCategory,
  body: PlanBody,
): PlanCategory {
  if ("yearly" in body) {
    return {
      ...category,
      months: zeros(),
      same_every_month: true,
      yearly_cents: body.yearly,
    };
  }
  const months =
    "every_month" in body
      ? Array.from({ length: 12 }, () => body.every_month)
      : [...body.months];
  return {
    ...category,
    months,
    same_every_month: sameEveryMonth(months),
    yearly_cents: null,
  };
}

/** The plan with one subcategory replaced and every total redone. */
export function withCategory(plan: Plan, category: PlanCategory): Plan {
  const next: Plan = {
    ...plan,
    parents: plan.parents.map((parent) => ({
      ...parent,
      categories: parent.categories.map((c) =>
        c.id === category.id ? category : c,
      ),
    })),
  };
  const totals = liveTotals(next);
  return {
    ...next,
    totals: {
      expense_monthly_cents: totals.expenseMonthly,
      income_monthly_cents: totals.incomeMonthly,
      yearly_items_cents: totals.yearlyItems,
    },
    parents: next.parents.map((parent) => ({
      ...parent,
      monthly_cents: totals.parents[parent.id] ?? zeros(),
    })),
  };
}
