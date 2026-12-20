import { describe, expect, it } from "vitest";
import type { Plan, PlanCategory, PlanParent } from "./api";
import {
  applyBody,
  collapsedText,
  liveTotals,
  monthsOverIncome,
  overIncomeText,
  perMonthText,
  withCategory,
  type Entry,
} from "./planMath";

const every = (cents: number) => Array.from({ length: 12 }, () => cents);
const fill = (entry: Entry) => Array.from({ length: 12 }, () => entry);

function monthly(id: string, months: number[]): PlanCategory {
  return {
    id,
    name: id,
    plan_period: "monthly",
    archived: false,
    months,
    same_every_month: months.every((m) => m === months[0]),
    yearly_cents: null,
  };
}

function yearly(id: string, cents: number): PlanCategory {
  return {
    id,
    name: id,
    plan_period: "yearly",
    archived: false,
    months: every(0),
    same_every_month: true,
    yearly_cents: cents,
  };
}

function parent(
  id: string,
  kind: "expense" | "income",
  categories: PlanCategory[],
): PlanParent {
  return {
    id,
    slug: id,
    name: id,
    kind,
    monthly_cents: every(0),
    categories,
  };
}

// Dec groceries are higher; car insurance is a yearly item; a yearly bonus
// is yearly income.
const december = [...every(35000).slice(0, 11), 50000];
const plan: Plan = {
  year: 2027,
  totals: {
    expense_monthly_cents: every(0),
    income_monthly_cents: every(0),
    yearly_items_cents: 0,
    yearly_income_cents: 0,
  },
  parents: [
    parent("income", "income", [
      monthly("paycheck", every(420000)),
      yearly("bonus", 500000),
    ]),
    parent("food", "expense", [
      monthly("groceries", december),
      monthly("coffee", every(5000)),
    ]),
    parent("transportation", "expense", [
      monthly("gas", every(15000)),
      yearly("car-insurance", 120000),
    ]),
  ],
};

describe("collapsedText", () => {
  it("shows the one amount when every month is the same", () => {
    expect(collapsedText(every(35000))).toBe("$350");
    expect(collapsedText(every(4250))).toBe("$42.50");
    expect(collapsedText(every(0))).toBe("$0");
  });

  it("shows Varies with the average when months differ", () => {
    expect(collapsedText(december)).toBe("Varies · avg $362.50");
    // 1 cent spread over 12 months rounds to the nearest cent.
    expect(collapsedText([1, ...every(0).slice(1)])).toBe("Varies · avg $0");
  });
});

describe("perMonthText", () => {
  it("adds avg when the months differ", () => {
    expect(perMonthText(every(300000))).toBe("$3,000/mo");
    expect(perMonthText(december)).toBe("avg $362.50/mo");
  });
});

describe("liveTotals", () => {
  it("adds parents and totals like the API, yearly items apart", () => {
    const t = liveTotals(plan);
    expect(t.parents.food?.[0]).toBe(40000);
    expect(t.parents.food?.[11]).toBe(55000);
    // Car insurance is yearly: not in Transportation's months.
    expect(t.parents.transportation).toEqual(every(15000));
    expect(t.parents.income).toEqual(every(420000));
    expect(t.expenseMonthly[0]).toBe(55000);
    expect(t.expenseMonthly[11]).toBe(70000);
    expect(t.incomeMonthly).toEqual(every(420000));
    // The bonus is yearly income: apart from the monthly income.
    expect(t.yearlyItems).toBe(120000);
    expect(t.yearlyIncome).toBe(500000);
  });

  it("counts what is typed but not saved", () => {
    const t = liveTotals(plan, {
      coffee: { months: every(7500) },
      gas: { months: fill("invalid") },
      groceries: { months: fill(null) },
      "car-insurance": { yearly: 130000 },
      bonus: { yearly: 1 },
    });
    expect(t.parents.food).toEqual(every(7500));
    // Text that does not parse counts as $0, like an empty field.
    expect(t.parents.transportation).toEqual(every(0));
    expect(t.yearlyItems).toBe(130000);
    expect(t.yearlyIncome).toBe(1);
    expect(t.incomeMonthly).toEqual(every(420000));
  });
});

describe("monthsOverIncome", () => {
  const totals = (
    spend: number[],
    income: number[],
    yearlyItems = 0,
    yearlyIncome = 0,
  ) => ({
    expenseMonthly: spend,
    incomeMonthly: income,
    yearlyItems,
    yearlyIncome,
    parents: {},
  });

  it("counts months where spending is above income", () => {
    const spend = [...every(100000).slice(0, 9), 150000, 150000, 150000];
    expect(monthsOverIncome(totals(spend, every(120000)))).toBe(3);
    // Equal is not over.
    expect(monthsOverIncome(totals(every(100000), every(100000)))).toBe(0);
  });

  it("adds a twelfth of the yearly items, rounded down", () => {
    // 1,200.11 / 12 = 100.0091… -> 10000 cents: exactly at income, not over.
    expect(monthsOverIncome(totals(every(90000), every(100000), 120011))).toBe(
      0,
    );
    expect(monthsOverIncome(totals(every(90000), every(100000), 120012))).toBe(
      12,
    );
  });

  it("adds a twelfth of the yearly income, rounded down, to income", () => {
    // One cent over from the yearly items; 23 / 12 rounds down to 1 cent
    // of income and cancels it, 11 / 12 rounds down to 0 and does not.
    expect(
      monthsOverIncome(totals(every(90000), every(100000), 120012, 23)),
    ).toBe(0);
    expect(
      monthsOverIncome(totals(every(90000), every(100000), 120012, 11)),
    ).toBe(12);
    // Yearly income alone pulls a plan back under.
    expect(
      monthsOverIncome(totals(every(110000), every(100000), 0, 120000)),
    ).toBe(0);
  });

  it("lets the same yearly amount in and out cancel (Douglas's FSA and 401k)", () => {
    // $7,200 a year in as gross pay and out as Health and Savings: $600/mo
    // on both sides, so $6,050 against $6,488.33 is $438.33 under.
    const yearly = 350000 + 370000;
    expect(
      monthsOverIncome(totals(every(545000), every(588833), yearly, yearly)),
    ).toBe(0);
    // Without the income side it would warn in every month.
    expect(
      monthsOverIncome(totals(every(545000), every(588833), yearly, 0)),
    ).toBe(12);
  });

  it("words the warning", () => {
    expect(overIncomeText(1)).toBe("Spending is above income in 1 month");
    expect(overIncomeText(3)).toBe("Spending is above income in 3 months");
    expect(overIncomeText(12)).toBe("Spending is above income in every month");
  });
});

describe("applyBody and withCategory", () => {
  it("applies each body shape the way the API answers", () => {
    const coffee = monthly("coffee", every(5000));
    expect(applyBody(coffee, { every_month: 6000 })).toMatchObject({
      months: every(6000),
      same_every_month: true,
      yearly_cents: null,
    });
    expect(applyBody(coffee, { months: december })).toMatchObject({
      months: december,
      same_every_month: false,
    });
    expect(
      applyBody(yearly("car-insurance", 0), { yearly: 90000 }),
    ).toMatchObject({ months: every(0), yearly_cents: 90000 });
  });

  it("redoes parent and plan totals after a change", () => {
    const coffee = findIn(plan, "coffee");
    const next = withCategory(plan, applyBody(coffee, { every_month: 0 }));
    expect(next.parents[1]?.monthly_cents[0]).toBe(35000);
    expect(next.totals.expense_monthly_cents[0]).toBe(50000);
    expect(next.totals.income_monthly_cents[0]).toBe(420000);
    expect(next.totals.yearly_items_cents).toBe(120000);
    expect(next.totals.yearly_income_cents).toBe(500000);
    // The original is not changed.
    expect(findIn(plan, "coffee").months).toEqual(every(5000));
  });
});

function findIn(p: Plan, id: string): PlanCategory {
  const found = p.parents.flatMap((x) => x.categories).find((c) => c.id === id);
  if (!found) throw new Error(`no ${id}`);
  return found;
}
