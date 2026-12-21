import { describe, expect, it } from "vitest";
import {
  catchUpText,
  dayOptions,
  dueDates,
  dueIn,
  firstOfNextMonth,
  ordinal,
  scheduleText,
  type Schedule,
} from "./schedule";

describe("ordinal", () => {
  it.each([
    [1, "1st"],
    [2, "2nd"],
    [3, "3rd"],
    [4, "4th"],
    [11, "11th"],
    [12, "12th"],
    [13, "13th"],
    [21, "21st"],
    [22, "22nd"],
    [23, "23rd"],
    [30, "30th"],
  ])("%i -> %s", (n, text) => {
    expect(ordinal(n)).toBe(text);
  });
});

describe("scheduleText", () => {
  const monthly = (day: number) =>
    scheduleText({
      cadence: "monthly",
      day_of_month: day,
      month_of_year: null,
    });
  const yearly = (month: number | null, day: number) =>
    scheduleText({
      cadence: "yearly",
      day_of_month: day,
      month_of_year: month,
    });

  it("says monthly rules by their day", () => {
    expect(monthly(1)).toBe("Monthly on the 1st");
    expect(monthly(15)).toBe("Monthly on the 15th");
    expect(monthly(22)).toBe("Monthly on the 22nd");
    expect(monthly(30)).toBe("Monthly on the 30th");
  });

  it("says day 31 is the last day", () => {
    expect(monthly(31)).toBe("Monthly on the last day");
  });

  it("says yearly rules by their date", () => {
    expect(yearly(3, 15)).toBe("Yearly on Mar 15");
    expect(yearly(12, 31)).toBe("Yearly on Dec 31");
    expect(yearly(2, 28)).toBe("Yearly on Feb 28");
  });

  it("clamps a yearly day past its month's end", () => {
    expect(yearly(4, 31)).toBe("Yearly on Apr 30");
    expect(yearly(2, 29)).toBe("Yearly on the last day of Feb");
    expect(yearly(2, 31)).toBe("Yearly on the last day of Feb");
  });

  it("falls back to Yearly without a month", () => {
    expect(yearly(null, 5)).toBe("Yearly");
  });
});

describe("dayOptions", () => {
  it("goes 1st to 30th, then Last day for 31", () => {
    expect(dayOptions).toHaveLength(31);
    expect(dayOptions[0]).toEqual({ value: "1", label: "1st" });
    expect(dayOptions[29]).toEqual({ value: "30", label: "30th" });
    expect(dayOptions[30]).toEqual({ value: "31", label: "Last day" });
  });
});

describe("due dates", () => {
  const rent: Schedule = {
    cadence: "monthly",
    day_of_month: 31,
    month_of_year: null,
    starts_on: "2026-01-15",
    ends_on: null,
  };

  it("clamps the day to the month like the API", () => {
    expect(dueIn(2026, 2, 31)).toBe("2026-02-28");
    expect(dueIn(2028, 2, 31)).toBe("2028-02-29");
    expect(dueIn(2026, 4, 31)).toBe("2026-04-30");
  });

  it("lists monthly dates inside the start and end", () => {
    expect(dueDates(rent, "2026-01-01", "2026-04-30")).toEqual([
      "2026-01-31",
      "2026-02-28",
      "2026-03-31",
      "2026-04-30",
    ]);
    expect(
      dueDates({ ...rent, ends_on: "2026-03-01" }, "2026-01-01", "2026-12-31"),
    ).toEqual(["2026-01-31", "2026-02-28"]);
  });

  it("lists yearly dates", () => {
    const insurance: Schedule = {
      cadence: "yearly",
      day_of_month: 15,
      month_of_year: 3,
      starts_on: "2025-06-01",
      ends_on: null,
    };
    expect(dueDates(insurance, "2025-01-01", "2027-12-31")).toEqual([
      "2026-03-15",
      "2027-03-15",
    ]);
  });

  it("gives the first of the next month", () => {
    expect(firstOfNextMonth("2026-12-03")).toBe("2027-01-01");
    expect(firstOfNextMonth("2026-01-31")).toBe("2026-02-01");
  });
});

describe("catchUpText", () => {
  const noun = { one: "expense", many: "expenses" };
  const rule: Schedule = {
    cadence: "monthly",
    day_of_month: 1,
    month_of_year: null,
    starts_on: "2026-10-01",
    ends_on: null,
  };

  it("says what an Auto rule adds at once", () => {
    expect(catchUpText(rule, "auto", noun, "2026-12-03")).toBe(
      "Saving adds 3 expenses now (Oct 1 to Dec 1).",
    );
  });

  it("says what a Confirm rule leaves to confirm", () => {
    expect(
      catchUpText(
        { ...rule, starts_on: "2026-12-01" },
        "confirm",
        noun,
        "2026-12-03",
      ),
    ).toBe("1 expense (Dec 1) will wait for you to confirm.");
  });

  it("says nothing when nothing is due yet", () => {
    expect(
      catchUpText(
        { ...rule, starts_on: "2026-12-02" },
        "auto",
        noun,
        "2026-12-03",
      ),
    ).toBeNull();
  });
});
