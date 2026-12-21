// What the year view shows in each cell (DESIGN.md "7. Year view"). All
// amounts are integer cents.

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
 * Which of the year's 12 months have not started. `currentIndex` is the
 * API's current_month_index; when it is null the year is not this year,
 * and `thisYear` (the phone's) says whether it is ahead or behind.
 */
export function futureMonths(
  year: number,
  currentIndex: number | null,
  thisYear: number,
): boolean[] {
  return Array.from({ length: 12 }, (_, m) =>
    currentIndex === null ? year > thisYear : m > currentIndex,
  );
}

/**
 * How a month's result (planned minus actual spending) reads: under plan
 * in green, over in red, and nothing for a month still to come.
 */
export type ResultTone = "future" | "under" | "over" | "even";

export function resultTone(
  resultCents: number,
  spendingActual: number,
  future: boolean,
): ResultTone {
  if (future && spendingActual === 0) return "future";
  if (resultCents > 0) return "under";
  if (resultCents < 0) return "over";
  return "even";
}

/**
 * The year's result so far: the months that are not still to come. Planned
 * months ahead would read as money left, which is not a result.
 */
export function resultSoFar(
  resultCents: readonly number[],
  spendingActual: readonly number[],
  future: readonly boolean[],
): number {
  let sum = 0;
  resultCents.forEach((r, m) => {
    if (resultTone(r, spendingActual[m] ?? 0, future[m] ?? false) !== "future")
      sum += r;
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
