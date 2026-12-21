import { describe, expect, it } from "vitest";
import {
  cellState,
  futureMonths,
  resultSoFar,
  resultTone,
  shortMonth,
} from "./yearMath";

describe("cellState", () => {
  it("is over when actual is more than planned", () => {
    expect(cellState(45001, 45000, false)).toBe("over");
    // Spending with no plan at all is over, as on the month screen.
    expect(cellState(500, 0, false)).toBe("over");
  });

  it("is normal at or under plan, and for refunds below zero", () => {
    expect(cellState(45000, 45000, false)).toBe("normal");
    expect(cellState(12000, 45000, false)).toBe("normal");
    expect(cellState(-3000, 35000, false)).toBe("normal");
    // A plan with nothing spent yet is still a normal past month.
    expect(cellState(0, 35000, false)).toBe("normal");
  });

  it("is future for a month still to come with nothing in it", () => {
    expect(cellState(0, 35000, true)).toBe("future");
    expect(cellState(0, 0, true)).toBe("future");
  });

  it("shows entries already in a future month like any month", () => {
    expect(cellState(2000, 35000, true)).toBe("normal");
    expect(cellState(40000, 35000, true)).toBe("over");
  });

  it("is empty with nothing planned and nothing spent", () => {
    expect(cellState(0, 0, false)).toBe("empty");
  });

  it("is never over without a plan for the year", () => {
    expect(cellState(500, 0, false, false)).toBe("normal");
  });
});

describe("futureMonths", () => {
  it("marks the months after this one in this year", () => {
    const f = futureMonths(2026, 2, 2026);
    expect(f.slice(0, 3)).toEqual([false, false, false]);
    expect(f.slice(3)).toEqual(Array(9).fill(true));
  });

  it("marks every month of a later year and none of an earlier one", () => {
    expect(futureMonths(2027, null, 2026)).toEqual(Array(12).fill(true));
    expect(futureMonths(2025, null, 2026)).toEqual(Array(12).fill(false));
  });
});

describe("resultTone and resultSoFar", () => {
  it("words each month's result", () => {
    expect(resultTone(5000, 30000, false)).toBe("under");
    expect(resultTone(-5000, 30000, false)).toBe("over");
    expect(resultTone(0, 30000, false)).toBe("even");
    expect(resultTone(35000, 0, true)).toBe("future");
    expect(resultTone(30000, 5000, true)).toBe("under");
  });

  it("adds up only the months that are not still to come", () => {
    const future = [false, false, true, true];
    expect(
      resultSoFar([10000, -4000, 35000, 30000], [0, 9000, 0, 5000], future),
    ).toBe(10000 - 4000 + 30000);
  });
});

it("shortMonth names the month at an index", () => {
  expect(shortMonth(0)).toBe("Jan");
  expect(shortMonth(11)).toBe("Dec");
});
