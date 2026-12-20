// What the month screens show, worded from the overview (DESIGN.md "1.
// Month"). All amounts are integer cents.

import { dayLabel } from "@/lib/dates";
import { formatDollars } from "@/lib/money";
import type { Transaction } from "../transactions/api";
import type { MonthOverview } from "./api";

/**
 * How the result line is drawn: neutral, green for a month that finished
 * under plan, red only for over plan.
 */
export type Tone = "neutral" | "good" | "bad";

export interface ResultLine {
  text: string;
  tone: Tone;
  /** The savings hint under a finished month. */
  hint: string | null;
}

/** The result line, worded by the month's state as DESIGN.md says. */
export function resultLine(
  m: Pick<MonthOverview, "state" | "result" | "spending" | "income">,
): ResultLine {
  const amount = formatDollars(m.result.amount_cents);
  const over = m.result.direction === "over";
  switch (m.state) {
    case "current":
      return over
        ? { text: `${amount} over plan so far`, tone: "bad", hint: null }
        : { text: `${amount} left this month`, tone: "neutral", hint: null };
    case "past":
      if (over) {
        return {
          text: `Finished ${amount} over plan`,
          tone: "bad",
          hint: "Consider covering it from savings",
        };
      }
      return {
        text: `Finished ${amount} under plan`,
        tone: m.result.amount_cents > 0 ? "good" : "neutral",
        // Nothing to move when it finished right on plan.
        hint:
          m.result.amount_cents > 0 ? "Consider moving it to savings" : null,
      };
    case "future":
      return {
        text: `Planned: ${formatDollars(m.spending.planned_cents)} spending, ${formatDollars(m.income.planned_cents)} income`,
        tone: "neutral",
        hint: null,
      };
  }
}

/** "Plan spends $200 more than planned income." */
export function planWarningText(overCents: number): string {
  return `Plan spends ${formatDollars(overCents)} more than planned income.`;
}

/**
 * How full a bar is, 0 to 100. Over plan is a full bar; spending with no
 * plan at all is full too (it is over). Refunds can make actual negative:
 * an empty bar.
 */
export function barPercent(actual: number, planned: number): number {
  if (actual <= 0) return 0;
  if (planned <= 0) return 100;
  return Math.min(100, (actual / planned) * 100);
}

/** "71%" of the plan used, or null with no plan to compare against. */
export function percentText(actual: number, planned: number): string | null {
  if (planned <= 0) return null;
  return `${Math.round((Math.max(actual, 0) / planned) * 100)}%`;
}

/** "Car Insurance" when there is no description. */
export function entryTitle(tx: Transaction): string {
  return tx.description || tx.category.name;
}

export interface DayGroup {
  /** "YYYY-MM-DD" */
  date: string;
  /** "Today", "Yesterday" or "Thu, Dec 3". */
  label: string;
  items: Transaction[];
}

/**
 * Splits a newest first list into one group per day, in the same order.
 * Entries of one day are kept together even if the list repeats a day.
 */
export function groupByDay(
  items: readonly Transaction[],
  now: Date = new Date(),
): DayGroup[] {
  const groups: DayGroup[] = [];
  const byDate = new Map<string, DayGroup>();
  for (const tx of items) {
    let group = byDate.get(tx.occurred_on);
    if (!group) {
      group = {
        date: tx.occurred_on,
        label: dayLabel(tx.occurred_on, now),
        items: [],
      };
      byDate.set(tx.occurred_on, group);
      groups.push(group);
    }
    group.items.push(tx);
  }
  return groups;
}

/** Subcategory entry counts added up, for "All Food expenses (14)". */
export function parentCount(
  parent: Pick<MonthOverview["parents"][number], "categories">,
): number {
  return parent.categories.reduce((n, c) => n + c.count, 0);
}
