import { describe, expect, it } from "vitest";
import {
  cellState,
  monthStates,
  resultFinished,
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

describe("monthStates", () => {
  it("splits this year into past, current and future", () => {
    const s = monthStates(2026, 2, 2026);
    expect(s.slice(0, 4)).toEqual(["past", "past", "current", "future"]);
    expect(s.filter((x) => x === "future")).toHaveLength(9);
  });

  it("makes a later year all future and an earlier one all past", () => {
    expect(monthStates(2027, null, 2026)).toEqual(Array(12).fill("future"));
    expect(monthStates(2025, null, 2026)).toEqual(Array(12).fill("past"));
  });
});

describe("resultTone", () => {
  it("words a finished month under, over or on plan", () => {
    expect(resultTone(5000, "past")).toBe("under");
    expect(resultTone(-5000, "past")).toBe("over");
    expect(resultTone(0, "past")).toBe("even");
  });

  it("calls this month's unspent money left, not under", () => {
    expect(resultTone(5000, "current")).toBe("left");
    expect(resultTone(0, "current")).toBe("left");
    // Already over is over, as the month screen says.
    expect(resultTone(-5000, "current")).toBe("over");
  });

  it("gives a month still to come no result, even with entries", () => {
    expect(resultTone(35000, "future")).toBe("future");
    expect(resultTone(30000, "future")).toBe("future");
    expect(resultTone(-2000, "future")).toBe("future");
  });
});

describe("resultFinished", () => {
  it("adds up finished months only", () => {
    expect(
      resultFinished(
        [10000, -4000, 35000, 30000],
        ["past", "past", "current", "future"],
      ),
    ).toBe(6000);
  });

  it("is null while no month has finished", () => {
    expect(resultFinished([35000, 30000], ["current", "future"])).toBeNull();
    expect(
      resultFinished(Array(12).fill(0), monthStates(2027, null, 2026)),
    ).toBeNull();
  });
});

it("shortMonth names the month at an index", () => {
  expect(shortMonth(0)).toBe("Jan");
  expect(shortMonth(11)).toBe("Dec");
});
