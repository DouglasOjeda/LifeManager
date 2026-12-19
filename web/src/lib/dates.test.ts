import { describe, expect, it } from "vitest";
import {
  currentMonth,
  formatLongDate,
  formatShortDate,
  localISODate,
  parseISODate,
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
});
