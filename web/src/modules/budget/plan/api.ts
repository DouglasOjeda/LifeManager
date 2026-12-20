import {
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
  type QueryKey,
} from "@tanstack/react-query";
import { apiFetch } from "@/core/api/client";
import type { CategoryKind, PlanPeriod } from "@/core/categories/api";
import { applyBody, findCategory, withCategory } from "./planMath";

/**
 * One subcategory's plan for the year (022). A monthly one has its 12
 * months and yearly_cents null. A yearly one has 12 zero months and its
 * amount in yearly_cents.
 */
export interface PlanCategory {
  id: string;
  name: string;
  plan_period: PlanPeriod;
  archived: boolean;
  /** January to December, always 12. */
  months: number[];
  same_every_month: boolean;
  yearly_cents: number | null;
}

/** A fixed parent. monthly_cents sums only its monthly subcategories. */
export interface PlanParent {
  id: string;
  slug: string;
  name: string;
  kind: CategoryKind;
  monthly_cents: number[];
  categories: PlanCategory[];
}

/**
 * Monthly sums count only monthly subcategories. yearly_items_cents is
 * the yearly expense subcategories and yearly_income_cents the yearly
 * income ones; the plan warning adds a twelfth of each to its side.
 */
export interface PlanTotals {
  expense_monthly_cents: number[];
  income_monthly_cents: number[];
  yearly_items_cents: number;
  yearly_income_cents: number;
}

export interface Plan {
  year: number;
  totals: PlanTotals;
  parents: PlanParent[];
}

/**
 * A PUT body: exactly one field. It must match the subcategory's period:
 * every_month or months for monthly, yearly for yearly.
 */
export type PlanBody =
  { every_month: number } | { months: number[] } | { yearly: number };

export interface SetPlanAmountInput {
  categoryId: string;
  body: PlanBody;
}

export const planKeys = {
  all: ["budget", "plan"] as const,
  year: (year: number) => [...planKeys.all, "year", year] as const,
  years: () => [...planKeys.all, "years"] as const,
};

const setMutationKey = [...planKeys.all, "set"] as const;

const basePath = "/budget/plans";

/**
 * Keys a plan change makes stale, besides the year itself. The month and
 * year keys are made in 025 and 028; invalidating a key nobody uses yet
 * does nothing.
 */
const affectedKeys: QueryKey[] = [
  planKeys.years(),
  ["budget", "month"],
  ["budget", "year"],
];

function invalidatePlan(queryClient: QueryClient, year: number) {
  return Promise.all(
    [planKeys.year(year), ...affectedKeys].map((queryKey) =>
      queryClient.invalidateQueries({ queryKey }),
    ),
  );
}

export function usePlan(year: number) {
  return useQuery({
    queryKey: planKeys.year(year),
    queryFn: () => apiFetch<Plan>(`${basePath}/${year}`),
  });
}

/** The years that have a plan, oldest first. */
export function usePlanYears() {
  return useQuery({
    queryKey: planKeys.years(),
    queryFn: async () => {
      const body = await apiFetch<{ items: number[] | null }>(
        `${basePath}/years`,
      );
      // Go writes an empty list as null.
      return body.items ?? [];
    },
  });
}

/**
 * Saves one subcategory's plan. The cached plan changes at once (with its
 * totals); a failed save puts that subcategory back the way it was.
 */
export function useSetPlanAmount(year: number) {
  const queryClient = useQueryClient();
  const key = planKeys.year(year);

  const replace = (category: PlanCategory) =>
    queryClient.setQueryData<Plan>(key, (plan) =>
      plan ? withCategory(plan, category) : plan,
    );

  return useMutation({
    mutationKey: setMutationKey,
    // One save at a time: two saves of a row could otherwise reach the
    // server out of order and the older one would win. Each one's cache
    // update still shows at once; only the requests wait their turn.
    scope: { id: `plan-${year}` },
    mutationFn: ({ categoryId, body }: SetPlanAmountInput) =>
      apiFetch<PlanCategory>(
        `${basePath}/${year}/categories/${encodeURIComponent(categoryId)}`,
        { method: "PUT", body },
      ),
    onMutate: async ({ categoryId, body }) => {
      await queryClient.cancelQueries({ queryKey: key });
      const plan = queryClient.getQueryData<Plan>(key);
      const previous = plan ? findCategory(plan, categoryId) : undefined;
      if (previous) replace(applyBody(previous, body));
      return { previous };
    },
    onError: (_err, _input, context) => {
      // Only this subcategory goes back, so another row's save that is
      // still on its way keeps its new value.
      if (context?.previous) replace(context.previous);
    },
    onSuccess: (category) => replace(category),
    onSettled: () => {
      // Refetch once the last save is done. Refetching sooner could bring
      // back an old value over a save that is still on its way.
      if (queryClient.isMutating({ mutationKey: setMutationKey }) === 1) {
        return invalidatePlan(queryClient, year);
      }
    },
  });
}

/** Copies another year's plan into an empty `year`. */
export function useCopyPlan(year: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (fromYear: number) =>
      apiFetch<{ copied: number }>(
        `${basePath}/${year}/copy-from/${fromYear}`,
        { method: "POST" },
      ),
    onSettled: () => invalidatePlan(queryClient, year),
  });
}
