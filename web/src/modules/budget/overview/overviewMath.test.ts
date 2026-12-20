import { describe, expect, it } from "vitest";
import { groceriesTx } from "@/test/fixtures";
import type { Transaction } from "../transactions/api";
import type { MonthOverview } from "./api";
import {
  barPercent,
  entryTitle,
  groupByDay,
  parentCount,
  percentText,
  planWarningText,
  resultLine,
} from "./overviewMath";

type ResultInput = Parameters<typeof resultLine>[0];

function month(
  state: MonthOverview["state"],
  direction: "under" | "over",
  amount: number,
): ResultInput {
  return {
    state,
    result: { direction, amount_cents: amount },
    spending: { actual_cents: 214000, planned_cents: 300000 },
    income: { actual_cents: 420000, planned_cents: 420000 },
  };
}

describe("resultLine", () => {
  it("words the current month", () => {
    expect(resultLine(month("current", "under", 86000))).toEqual({
      text: "$860 left this month",
      tone: "neutral",
      hint: null,
    });
    expect(resultLine(month("current", "over", 8000))).toEqual({
      text: "$80 over plan so far",
      tone: "bad",
      hint: null,
    });
  });

  it("words a past month with a savings hint", () => {
    expect(resultLine(month("past", "under", 12000))).toEqual({
      text: "Finished $120 under plan",
      tone: "good",
      hint: "Consider moving it to savings",
    });
    expect(resultLine(month("past", "over", 8050))).toEqual({
      text: "Finished $80.50 over plan",
      tone: "bad",
      hint: "Consider covering it from savings",
    });
  });

  it("gives no hint for a past month right on plan", () => {
    expect(resultLine(month("past", "under", 0))).toEqual({
      text: "Finished $0 under plan",
      tone: "neutral",
      hint: null,
    });
  });

  it("words a future month as its plan", () => {
    expect(resultLine(month("future", "under", 300000))).toEqual({
      text: "Planned: $3,000 spending, $4,200 income",
      tone: "neutral",
      hint: null,
    });
  });

  it("words the plan warning", () => {
    expect(planWarningText(20000)).toBe(
      "Plan spends $200 more than planned income.",
    );
  });
});

describe("barPercent and percentText", () => {
  it("fills up to the plan and stops at full", () => {
    expect(barPercent(30000, 50000)).toBe(60);
    expect(barPercent(50000, 50000)).toBe(100);
    expect(barPercent(90000, 50000)).toBe(100);
  });

  it("is full for spending with no plan and empty for none or refunds", () => {
    expect(barPercent(100, 0)).toBe(100);
    expect(barPercent(0, 0)).toBe(0);
    expect(barPercent(-500, 50000)).toBe(0);
  });

  it("rounds the percent and has none without a plan", () => {
    expect(percentText(214000, 300000)).toBe("71%");
    expect(percentText(330000, 300000)).toBe("110%");
    expect(percentText(-100, 300000)).toBe("0%");
    expect(percentText(5000, 0)).toBeNull();
  });
});

const tx = (id: string, occurred_on: string): Transaction => ({
  ...groceriesTx,
  id,
  occurred_on,
});

describe("groupByDay", () => {
  const now = new Date(2026, 11, 3, 18, 0);

  it("labels Today, Yesterday, then the date, newest first", () => {
    const groups = groupByDay(
      [
        tx("a", "2026-12-03"),
        tx("b", "2026-12-03"),
        tx("c", "2026-12-02"),
        tx("d", "2026-12-01"),
      ],
      now,
    );
    expect(groups.map((g) => [g.label, g.items.map((t) => t.id)])).toEqual([
      ["Today", ["a", "b"]],
      ["Yesterday", ["c"]],
      ["Tue, Dec 1", ["d"]],
    ]);
  });

  it("keeps a day together and in first seen order", () => {
    const groups = groupByDay(
      [tx("a", "2026-11-20"), tx("b", "2026-11-19"), tx("c", "2026-11-20")],
      now,
    );
    expect(groups.map((g) => [g.label, g.items.map((t) => t.id)])).toEqual([
      ["Fri, Nov 20", ["a", "c"]],
      ["Thu, Nov 19", ["b"]],
    ]);
  });

  it("returns nothing for no entries", () => {
    expect(groupByDay([], now)).toEqual([]);
  });
});

describe("entryTitle and parentCount", () => {
  it("falls back to the subcategory name", () => {
    expect(entryTitle(groceriesTx)).toBe("HEB weekly shop");
    expect(entryTitle({ ...groceriesTx, description: "" })).toBe("Groceries");
  });

  it("adds up the subcategory counts", () => {
    const c = { count: 0 };
    expect(
      parentCount({
        categories: [
          { ...c, count: 9 },
          { ...c, count: 3 },
          { ...c, count: 2 },
        ] as MonthOverview["parents"][number]["categories"],
      }),
    ).toBe(14);
  });
});
