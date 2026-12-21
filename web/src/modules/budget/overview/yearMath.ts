// What the year view shows in each cell (DESIGN.md "7. Year view"). All
// amounts are integer cents.

import type { MonthState } from "./api";

/**
 * How a month's cell is drawn:
 * - future: the month has not started and has no entries; planned only,
 *   greyed.
 * - empty: nothing planned and nothing spent; a dash.
 * - over: actual more than planned; red.
 * - normal: actual, with planned below.
 */
export type CellState = "future" | "empty" | "over" | "normal";

/**
 * The state of one cell. A future month with entries already in (a date
 * typed ahead) shows them like any other month. With no plan for the year
 * nothing is over: there is nothing to be over.
 */
export function cellState(
  actual: number,
  planned: number,
  future: boolean,
  hasPlan = true,
): CellState {
  if (future && actual === 0) return "future";
  if (actual === 0 && planned === 0) return "empty";
  if (hasPlan && actual > planned) return "over";
  return "normal";
}

/**
 * Where each of the year's 12 months is against today, as the month
 * screen's state. `currentIndex` is the API's current_month_index; when it
 * is null the year is not this year, and `thisYear` (the phone's) says
 * whether it is ahead or behind.
 */
export function monthStates(
  year: number,
  currentIndex: number | null,
  thisYear: number,
): MonthState[] {
  return Array.from({ length: 12 }, (_, m) => {
    if (currentIndex === null) return year > thisYear ? "future" : "past";
    if (m < currentIndex) return "past";
    return m === currentIndex ? "current" : "future";
  });
}

/**
 * How a month's result (planned minus actual spending) reads, the way the
 * month screen words it (resultLine):
 * - a finished month is under plan in green, over in red, or on plan;
 * - this month is what is left, neutral, since it is not saved until the
 *   month ends; red only once it is already over;
 * - a month still to come has no result yet, even with entries in it.
 */
export type ResultTone = "future" | "left" | "under" | "over" | "even";

export function resultTone(resultCents: number, state: MonthState): ResultTone {
  if (state === "future") return "future";
  if (resultCents < 0) return "over";
  if (state === "current") return "left";
  return resultCents > 0 ? "under" : "even";
}

/**
 * The year's result over its finished months only, or null while none has
 * finished. The current month's money left and planned months ahead are
 * not saved yet.
 */
export function resultFinished(
  resultCents: readonly number[],
  states: readonly MonthState[],
): number | null {
  let sum: number | null = null;
  states.forEach((state, m) => {
    if (state === "past") sum = (sum ?? 0) + (resultCents[m] ?? 0);
  });
  return sum;
}

const shortMonths = [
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
];

/** "Mar" for index 2. */
export function shortMonth(m: number): string {
  return shortMonths[m] ?? "";
}
