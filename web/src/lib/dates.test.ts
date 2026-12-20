import { describe, expect, it } from "vitest";
import {
  addMonths,
  currentMonth,
  dayLabel,
  formatLongDate,
  formatMonth,
  formatShortDate,
  localISODate,
  parseISODate,
  parseMonth,
  todayISO,
  yesterdayISO,
} from "./dates";

describe("dates", () => {
  it("uses the local calendar, not UTC, late in the evening", () => {
    // 11:30pm local on Dec 3. In any timezone west of UTC, toISOString()
    // would already say Dec 4.
    const lateEvening = new Date(2026, 11, 3, 23, 30);
    expect(localISODate(lateEvening)).toBe("2026-12-03");
    expect(todayISO(lateEvening)).toBe("2026-12-03");
  });

  it("pads months and days", () => {
    expect(localISODate(new Date(2027, 0, 5))).toBe("2027-01-05");
  });

  it("finds yesterday across month and year ends", () => {
    expect(yesterdayISO(new Date(2026, 11, 3, 8))).toBe("2026-12-02");
    expect(yesterdayISO(new Date(2027, 2, 1, 8))).toBe("2027-02-28");
    expect(yesterdayISO(new Date(2027, 0, 1, 0, 5))).toBe("2026-12-31");
  });

  it("gives the current month", () => {
    expect(currentMonth(new Date(2026, 11, 31, 23, 59))).toBe("2026-12");
  });

  it("parses real dates only", () => {
    expect(parseISODate("2026-12-03")?.getDate()).toBe(3);
    expect(parseISODate("2027-02-30")).toBeNull();
    expect(parseISODate("2026-12-3")).toBeNull();
    expect(parseISODate("")).toBeNull();
  });

  it("formats dates for display", () => {
    expect(formatLongDate("2026-12-03")).toBe("Thu, Dec 3, 2026");
    expect(formatShortDate("2026-12-03")).toBe("Dec 3");
    expect(formatLongDate("nope")).toBe("nope");
  });

  it("reads months written yyyy-mm only", () => {
    expect(parseMonth("2026-12")).toEqual({ year: 2026, month: 12 });
    expect(parseMonth("2026-13")).toBeNull();
    expect(parseMonth("2026-00")).toBeNull();
    expect(parseMonth("2026-1")).toBeNull();
    expect(parseMonth("")).toBeNull();
  });

  it("moves months across year ends", () => {
    expect(addMonths("2026-12", 1)).toBe("2027-01");
    expect(addMonths("2027-01", -1)).toBe("2026-12");
    expect(addMonths("2026-06", 0)).toBe("2026-06");
    expect(addMonths("2026-03", -15)).toBe("2024-12");
    expect(addMonths("nope", 1)).toBe("nope");
  });

  it("names a month", () => {
    expect(formatMonth("2026-12")).toBe("December 2026");
    expect(formatMonth("2027-01")).toBe("January 2027");
    expect(formatMonth("nope")).toBe("nope");
  });

  it("labels days as Today, Yesterday, or the date", () => {
    const now = new Date(2026, 11, 3, 0, 30);
    expect(dayLabel("2026-12-03", now)).toBe("Today");
    expect(dayLabel("2026-12-02", now)).toBe("Yesterday");
    expect(dayLabel("2026-12-01", now)).toBe("Tue, Dec 1");
    // A future date is never Today or Yesterday.
    expect(dayLabel("2026-12-04", now)).toBe("Fri, Dec 4");
    // Yesterday across a month end.
    expect(dayLabel("2026-11-30", new Date(2026, 11, 1, 9))).toBe("Yesterday");
  });
});
