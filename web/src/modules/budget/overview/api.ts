import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { apiFetch } from "@/core/api/client";
import { addMonths } from "@/lib/dates";
import { isBudgetMonth } from "./month";

// GET /budget/months/{yyyy-mm} (024). Every definition is in the package
// comment of api/internal/modules/budget/overview/service.go.

export type MonthState = "past" | "current" | "future";

export interface Amounts {
  actual_cents: number;
  planned_cents: number;
}

/** One monthly expense subcategory for the month. */
export interface MonthCategory {
  id: string;
  name: string;
  archived: boolean;
  actual_cents: number;
  planned_cents: number;
  over: boolean;
  /** No plan and no entries this month. */
  empty: boolean;
  /** Entries this month. */
  count: number;
}

/** A fixed expense parent: the sum of its monthly subcategories. */
export interface MonthParent {
  id: string;
  slug: string;
  name: string;
  actual_cents: number;
  planned_cents: number;
  over: boolean;
  empty: boolean;
  categories: MonthCategory[];
}

/** A yearly expense subcategory: used of its yearly total. */
export interface YearlyItem {
  id: string;
  name: string;
  parent_name: string;
  actual_this_month_cents: number;
  actual_year_to_date_cents: number;
  planned_year_cents: number;
  over: boolean;
}

export interface MonthOverview {
  /** "YYYY-MM" */
  month: string;
  state: MonthState;
  /** Monthly expense subcategories only; yearly items are apart. */
  spending: Amounts;
  /** Monthly income subcategories only. */
  income: Amounts;
  /** Spending planned minus actual; amount_cents is never negative. */
  result: { direction: "under" | "over"; amount_cents: number };
  discounts: { saved_cents: number; count: number };
  plan_warning: { spending_over_income_cents: number } | null;
  pending_recurring_count: number;
  /** All 10 expense parents in fixed order, empty ones flagged. */
  parents: MonthParent[];
  yearly_items: YearlyItem[];
}

export const monthKeys = {
  all: ["budget", "month"] as const,
  month: (month: string) => [...monthKeys.all, month] as const,
};

/** The query behind useMonthOverview, also for prefetching. */
export function monthOverviewQuery(month: string) {
  return {
    queryKey: monthKeys.month(month),
    queryFn: () =>
      apiFetch<MonthOverview>(`/budget/months/${encodeURIComponent(month)}`),
  };
}

export function useMonthOverview(month: string) {
  return useQuery(monthOverviewQuery(month));
}

/**
 * Once `ready`, loads the months before and after `month` when the phone
 * is idle, so swiping to them shows numbers at once.
 */
export function usePrefetchNeighbours(month: string, ready: boolean) {
  const queryClient = useQueryClient();
  useEffect(() => {
    if (!ready) return;
    const prefetch = () => {
      for (const m of [addMonths(month, -1), addMonths(month, 1)]) {
        if (isBudgetMonth(m))
          void queryClient.prefetchQuery(monthOverviewQuery(m));
      }
    };
    // iOS Safari has no requestIdleCallback; a short timeout is close enough.
    if (typeof window.requestIdleCallback === "function") {
      const id = window.requestIdleCallback(prefetch, { timeout: 2000 });
      return () => window.cancelIdleCallback(id);
    }
    const id = window.setTimeout(prefetch, 300);
    return () => window.clearTimeout(id);
  }, [month, ready, queryClient]);
}

// GET /budget/years/{yyyy} (028): the month numbers above, for all 12
// months side by side. Every array holds 12 months, January first.

/** Actual against planned for each month, and for the year. */
export interface YearAmounts {
  actual_cents: number[];
  planned_cents: number[];
  total_actual_cents: number;
  total_planned_cents: number;
}

/** One monthly expense subcategory over the year. */
export interface YearCategory extends YearAmounts {
  id: string;
  name: string;
  archived: boolean;
}

/** A fixed expense parent: the sum of its monthly subcategories. */
export interface YearParent extends YearAmounts {
  id: string;
  slug: string;
  name: string;
  categories: YearCategory[];
}

/** A yearly expense subcategory: what was paid each month. */
export interface YearYearlyItem {
  id: string;
  name: string;
  parent_id: string;
  parent_name: string;
  actual_cents: number[];
  total_actual_cents: number;
  planned_year_cents: number;
  over: boolean;
}

export interface YearOverview {
  year: number;
  /** "YYYY-MM", January to December. */
  months: string[];
  /** This month's index in months, or null when it is not this year. */
  current_month_index: number | null;
  /** All 10 expense parents in fixed order. */
  parents: YearParent[];
  spending: YearAmounts;
  income: YearAmounts;
  /** Spending planned minus actual per month; negative is over. */
  result_cents: number[];
  discounts_saved_cents: number[];
  total_discounts_saved_cents: number;
  yearly_items: YearYearlyItem[];
}

// Entry and recurring writes invalidate ["budget", "year"].
export const yearKeys = {
  all: ["budget", "year"] as const,
  year: (year: number) => [...yearKeys.all, year] as const,
};

export function useYearOverview(year: number) {
  return useQuery({
    queryKey: yearKeys.year(year),
    queryFn: () => apiFetch<YearOverview>(`/budget/years/${year}`),
  });
}
