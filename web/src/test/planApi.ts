import type { Me } from "@/core/auth/api";
import type { Plan, PlanCategory, PlanParent } from "@/modules/budget/plan/api";
import { stubBudgetApi } from "./budgetApi";
import { seededTree } from "./fixtures";
import { jsonResponse, type Handler } from "./renderApp";

/** Stored amounts by subcategory id: 12 months, or one yearly amount. */
export type StoredPlan = Record<string, number[] | number>;

type Body = Record<string, unknown>;

export const PLAN_YEARS = [2025, 2026, 2027] as const;

const zeros = () => Array.from({ length: 12 }, () => 0);

/** Same amount in all 12 months. */
export const every = (cents: number) => Array.from({ length: 12 }, () => cents);

/**
 * Stubs the plan API (022) on top of stubBudgetApi, for the years in
 * PLAN_YEARS, over the seeded categories. It keeps plans in memory, adds
 * them up the way the server does, and records every write. `archived`
 * subcategories show (marked archived) only while they have amounts.
 * `putError` answers every PUT instead of saving, when set.
 */
export function stubPlanApi(
  options: {
    me?: Me;
    plans?: Record<number, StoredPlan>;
    archived?: string[];
    putError?: Handler;
  } = {},
) {
  const plans: Record<number, StoredPlan> = {};
  for (const [year, stored] of Object.entries(options.plans ?? {})) {
    plans[Number(year)] = { ...stored };
  }
  const archived = new Set(options.archived ?? []);
  const tree = seededTree();
  const writes: { key: string; body: Body | null }[] = [];

  const hasAmounts = (stored: StoredPlan) =>
    Object.values(stored).some((v) =>
      Array.isArray(v) ? v.some((m) => m > 0) : v > 0,
    );

  const category = (
    c: (typeof tree)[number]["children"][number],
    stored: StoredPlan,
  ): PlanCategory => {
    const value = stored[c.id];
    if (c.plan_period === "yearly") {
      return {
        id: c.id,
        name: c.name,
        plan_period: "yearly",
        archived: archived.has(c.id),
        months: zeros(),
        same_every_month: true,
        yearly_cents: typeof value === "number" ? value : 0,
      };
    }
    const months = Array.isArray(value) ? [...value] : zeros();
    return {
      id: c.id,
      name: c.name,
      plan_period: "monthly",
      archived: archived.has(c.id),
      months,
      same_every_month: months.every((m) => m === months[0]),
      yearly_cents: null,
    };
  };

  const buildPlan = (year: number): Plan => {
    const stored = plans[year] ?? {};
    const expense = zeros();
    const income = zeros();
    let yearlyItems = 0;
    let yearlyIncome = 0;
    const parents: PlanParent[] = tree.map((p) => {
      const monthly = zeros();
      const categories = p.children
        .filter((c) => !archived.has(c.id) || stored[c.id] !== undefined)
        .map((c) => category(c, stored));
      for (const c of categories) {
        if (c.yearly_cents !== null) {
          if (p.kind === "expense") yearlyItems += c.yearly_cents;
          else yearlyIncome += c.yearly_cents;
          continue;
        }
        c.months.forEach((m, i) => {
          monthly[i] = (monthly[i] ?? 0) + m;
        });
      }
      monthly.forEach((m, i) => {
        const totals = p.kind === "income" ? income : expense;
        totals[i] = (totals[i] ?? 0) + m;
      });
      return {
        id: p.id,
        slug: p.slug,
        name: p.name,
        kind: p.kind,
        monthly_cents: monthly,
        categories,
      };
    });
    return {
      year,
      totals: {
        expense_monthly_cents: expense,
        income_monthly_cents: income,
        yearly_items_cents: yearlyItems,
        yearly_income_cents: yearlyIncome,
      },
      parents,
    };
  };

  const handlers: Record<string, Handler> = {
    "GET /budget/plans/years": () =>
      jsonResponse(200, {
        items: Object.keys(plans)
          .map(Number)
          .filter((y) => hasAmounts(plans[y] ?? {}))
          .sort(),
      }),
  };

  for (const year of PLAN_YEARS) {
    handlers[`GET /budget/plans/${year}`] = () =>
      jsonResponse(200, buildPlan(year));

    for (const from of PLAN_YEARS) {
      const key = `POST /budget/plans/${year}/copy-from/${from}`;
      handlers[key] = () => {
        writes.push({ key, body: null });
        const source = plans[from] ?? {};
        plans[year] = { ...source };
        return jsonResponse(200, { copied: Object.keys(source).length });
      };
    }

    for (const parent of tree) {
      for (const c of parent.children) {
        const key = `PUT /budget/plans/${year}/categories/${c.id}`;
        handlers[key] = (init) => {
          const body = JSON.parse(String(init?.body)) as Body;
          writes.push({ key, body });
          if (options.putError) return options.putError(init);
          const stored = (plans[year] ??= {});
          let value: number[] | number;
          if (typeof body.yearly === "number") value = body.yearly;
          else if (typeof body.every_month === "number")
            value = every(body.every_month);
          else value = body.months as number[];
          const empty = Array.isArray(value)
            ? value.every((m) => m === 0)
            : value === 0;
          if (empty) delete stored[c.id];
          else stored[c.id] = value;
          return jsonResponse(200, category(c, { [c.id]: value }));
        };
      }
    }
  }

  const api = stubBudgetApi({ me: options.me, extra: handlers });
  return { ...api, writes, plans };
}
