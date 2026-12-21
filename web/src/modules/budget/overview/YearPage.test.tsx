import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubBudgetApi } from "@/test/budgetApi";
import { currentPath, jsonResponse, renderApp } from "@/test/renderApp";
import type { YearAmounts, YearOverview, YearParent } from "./api";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 2, 15, 18, 0));
});

afterEach(() => {
  vi.useRealTimers();
});

const months = Array.from(
  { length: 12 },
  (_, m) => `2026-${String(m + 1).padStart(2, "0")}`,
);

/** Amounts from the months that have them; the rest are 0. */
function amounts(
  actual: Record<number, number>,
  planned: Record<number, number> | number,
): YearAmounts {
  const a = Array.from({ length: 12 }, (_, m) => actual[m] ?? 0);
  const p = Array.from({ length: 12 }, (_, m) =>
    typeof planned === "number" ? planned : (planned[m] ?? 0),
  );
  const sum = (xs: number[]) => xs.reduce((s, x) => s + x, 0);
  return {
    actual_cents: a,
    planned_cents: p,
    total_actual_cents: sum(a),
    total_planned_cents: sum(p),
  };
}

function parent(
  slug: string,
  name: string,
  categories: YearParent["categories"],
): YearParent {
  const total = amounts({}, 0);
  for (const c of categories) {
    for (let m = 0; m < 12; m++) {
      total.actual_cents[m]! += c.actual_cents[m]!;
      total.planned_cents[m]! += c.planned_cents[m]!;
    }
    total.total_actual_cents += c.total_actual_cents;
    total.total_planned_cents += c.total_planned_cents;
  }
  return { id: slug, slug, name, ...total, categories };
}

// March 2026 is this month. Food went over in March; groceries had a
// refund in February. Rent is on plan.
const groceries = {
  id: "food-groceries",
  name: "Groceries",
  archived: false,
  ...amounts({ 0: 30000, 1: -3000, 2: 45000 }, 40000),
};
const rent = {
  id: "housing-rent-mortgage",
  name: "Rent/Mortgage",
  archived: false,
  ...amounts({ 0: 150000, 1: 150000, 2: 150000 }, 150000),
};
// March is under so far and April (still to come) already has an entry:
// neither is a result yet.
const spending = amounts({ 0: 180000, 1: 147000, 2: 150000, 3: 5000 }, 190000);

const year: YearOverview = {
  year: 2026,
  months,
  current_month_index: 2,
  parents: [
    parent("housing", "Housing", [rent]),
    parent("food", "Food", [groceries]),
    parent("utilities", "Utilities", []),
  ],
  spending,
  income: amounts({ 0: 420000, 2: 420000 }, 420000),
  result_cents: spending.planned_cents.map(
    (p, m) => p - spending.actual_cents[m]!,
  ),
  discounts_saved_cents: [2000, 0, 688, 0, 0, 0, 0, 0, 0, 0, 0, 0],
  total_discounts_saved_cents: 2688,
  yearly_items: [
    {
      id: "transportation-car-insurance",
      name: "Car Insurance",
      parent_id: "transportation",
      parent_name: "Transportation",
      actual_cents: [0, 0, 60000, 0, 0, 0, 0, 0, 0, 0, 0, 0],
      total_actual_cents: 60000,
      planned_year_cents: 120000,
      over: false,
    },
  ],
};

function setup(path: string, overview: YearOverview = year) {
  const api = stubBudgetApi({
    plan: { years: [2026], monthly: {}, yearly: {} },
    extra: {
      [`GET /budget/years/${overview.year}`]: () => jsonResponse(200, overview),
    },
  });
  const result = renderApp(path);
  return { ...result, api, user: userEvent.setup() };
}

const table = () => screen.getByRole("table");
const cell = (name: string | RegExp) =>
  within(table()).getByRole("link", { name });

describe("YearPage", () => {
  it("shows each month's actual over planned, red when over", async () => {
    setup("/budget/year/2026");
    await screen.findByRole("table");

    expect(
      screen.getByRole("heading", { name: "2026", level: 2 }),
    ).toBeTruthy();
    expect(
      within(table())
        .getByRole("columnheader", { name: "Mar" })
        .getAttribute("aria-current"),
    ).toBe("date");

    const march = cell("Food, Mar: $450 of $400, over plan");
    expect(march.getAttribute("href")).toBe("/budget/c/food?month=2026-03");
    expect(march.textContent).toBe("$450$400");
    expect(march.querySelector(".text-red-700")).not.toBeNull();

    const january = cell("Food, Jan: $300 of $400");
    expect(january.querySelector(".text-red-700")).toBeNull();
    cell("Food, Feb: -$30 of $400");

    // Future months show the plan only.
    const april = cell("Food, Apr: $400 planned");
    expect(april.textContent).toBe("$400");
    expect(april.getAttribute("href")).toBe("/budget/c/food?month=2026-04");

    // A parent with nothing all year is dashes, not links.
    expect(within(table()).getByText("Utilities, Jan: nothing")).toBeTruthy();
    expect(
      within(table()).queryByRole("link", { name: /^Utilities/ }),
    ).toBeNull();
  });

  it("expands a parent to its subcategories", async () => {
    const { user } = setup("/budget/year/2026");
    await screen.findByRole("table");
    expect(
      within(table()).queryByRole("rowheader", { name: "Groceries" }),
    ).toBeNull();

    const food = within(table()).getByRole("button", { name: "Food" });
    expect(food.getAttribute("aria-expanded")).toBe("false");
    await user.click(food);
    expect(food.getAttribute("aria-expanded")).toBe("true");

    expect(
      cell("Groceries, Mar: $450 of $400, over plan").getAttribute("href"),
    ).toBe("/budget/c/food/food-groceries?month=2026-03");
    // Utilities has no subcategories to show: no button.
    expect(
      within(table()).queryByRole("button", { name: "Utilities" }),
    ).toBeNull();
  });

  it("shows spending, income, the result and discounts under the table", async () => {
    setup("/budget/year/2026");
    await screen.findByRole("table");

    expect(cell("Spending, Mar: $1,500 of $1,900").getAttribute("href")).toBe(
      "/budget?month=2026-03",
    );
    // More income than planned is not "over".
    expect(cell("Income, Jan: $4,200 of $4,200").getAttribute("href")).toBe(
      "/budget/income?month=2026-01",
    );

    const t = within(table());
    expect(t.getByText("Result, Jan: $100 under")).toBeTruthy();
    expect(t.getByText("Result, Feb: $430 under")).toBeTruthy();
    // This month is money left, neutral, not saved yet.
    const march = t.getByText("Result, Mar: $400 left").parentElement;
    expect(march?.className).toContain("text-slate-800");
    expect(t.getByText("Result, Apr: not yet")).toBeTruthy();
    // Finished months only: 100 + 430, not March's 400 left or April.
    expect(t.getByText("Result, finished months: $530 under")).toBeTruthy();
  });

  it("shows this month over plan in red, and no total before a month ends", async () => {
    const over = { ...year, current_month_index: 0 };
    over.result_cents = [-5000, ...year.result_cents.slice(1)];
    setup("/budget/year/2026", over);
    await screen.findByRole("table");

    const t = within(table());
    const january = t.getByText("Result, Jan: $50 over").parentElement;
    expect(january?.className).toContain("text-red-700");
    expect(t.getByText("Result, Feb: not yet")).toBeTruthy();
    expect(t.getByText("Result, finished months: not yet")).toBeTruthy();

    expect(cell("Discounts saved, Mar: $6.88").getAttribute("href")).toBe(
      "/budget/discounts?month=2026-03",
    );
    expect(t.getByText("$26.88")).toBeTruthy();
  });

  it("lists yearly items with the months they were paid", async () => {
    setup("/budget/year/2026");
    const items = await screen.findByRole("region", { name: "Yearly items" });
    expect(items.textContent).toContain("$600 of $1,200");
    expect(
      within(items)
        .getByRole("link", { name: "Mar $600" })
        .getAttribute("href"),
    ).toBe(
      "/budget/c/transportation/transportation-car-insurance?month=2026-03",
    );
  });

  it("switches years", async () => {
    const { user, router } = setup("/budget/year/2026");
    await screen.findByRole("table");
    await user.click(screen.getByRole("link", { name: "Next year" }));
    expect(currentPath(router)).toBe("/budget/year/2027");
  });

  it("opens on this year and says when a year is out of range", async () => {
    setup("/budget/year");
    await screen.findByRole("table");
    expect(
      screen.getByRole("heading", { name: "2026", level: 2 }),
    ).toBeTruthy();

    renderApp("/budget/year/1999");
    expect(
      await screen.findByText("That is not a year we can show"),
    ).toBeTruthy();
  });
});
