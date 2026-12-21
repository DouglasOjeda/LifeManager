import { useSearchParams } from "react-router";
import { currentMonth, parseMonth } from "@/lib/dates";

// The months the API serves (024): 2000-01 to 2100-12, the plan years.
export const FIRST_MONTH = "2000-01";
export const LAST_MONTH = "2100-12";
export const FIRST_YEAR = 2000;
export const LAST_YEAR = 2100;

/** A "YYYY-MM" the month endpoint accepts. */
export function isBudgetMonth(month: string): boolean {
  return (
    parseMonth(month) !== null && month >= FIRST_MONTH && month <= LAST_MONTH
  );
}

/**
 * The ?month= of the URL, or this month on the phone's calendar when it
 * is missing. null when it is there but not a month the API serves.
 */
export function useMonthParam(): string | null {
  const [params] = useSearchParams();
  const month = params.get("month");
  if (month === null || month === "") return currentMonth();
  return isBudgetMonth(month) ? month : null;
}

/** A year the year endpoint accepts, from "2026"; null for anything else. */
export function parseBudgetYear(year: string): number | null {
  if (!/^\d{4}$/.test(year)) return null;
  const n = Number(year);
  return n >= FIRST_YEAR && n <= LAST_YEAR ? n : null;
}

const q = (month: string) => `?month=${month}`;

/** The search param that opens the recurring items to confirm. */
export const PENDING_PARAM = "confirm";

/** Links between the drill down screens, always for one month. */
export const budgetPaths = {
  month: (month: string) => `/budget${q(month)}`,
  parent: (parentId: string, month: string) =>
    `/budget/c/${encodeURIComponent(parentId)}${q(month)}`,
  category: (parentId: string, categoryId: string, month: string) =>
    `/budget/c/${encodeURIComponent(parentId)}/${encodeURIComponent(categoryId)}${q(month)}`,
  allInParent: (parentId: string, month: string) =>
    `/budget/c/${encodeURIComponent(parentId)}/all${q(month)}`,
  discounts: (month: string) => `/budget/discounts${q(month)}`,
  income: (month: string) => `/budget/income${q(month)}`,
  expense: (id: string) => `/budget/expenses/${encodeURIComponent(id)}`,
  plan: (year: number) => `/budget/plan/${year}`,
  year: (year: number) => `/budget/year/${year}`,
  /** The month screen with the recurring items to confirm open over it. */
  pendingRecurring: (month: string) =>
    `/budget${q(month)}&${PENDING_PARAM}=recurring`,
};
