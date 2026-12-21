import { formatShortDate } from "@/lib/dates";
import type { RecurringCadence } from "./api";

// When a rule is due, worked out the way the API does (schedule.go): a day
// past the month's end falls on its last day. Dates are "YYYY-MM-DD"
// strings, which compare in calendar order.

export interface ScheduleFields {
  cadence: RecurringCadence;
  day_of_month: number;
  month_of_year: number | null;
}

export interface Schedule extends ScheduleFields {
  starts_on: string;
  ends_on: string | null;
}

/** "Day 31" is how the form and the API say "the last day of the month". */
export const LAST_DAY = 31;

export const monthNames = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
] as const;

// The most days each month can have (February in a leap year).
const maxDays = [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];

/** 1 -> "1st", 2 -> "2nd", 11 -> "11th", 22 -> "22nd". */
export function ordinal(n: number): string {
  const lastTwo = n % 100;
  if (lastTwo >= 11 && lastTwo <= 13) return `${n}th`;
  switch (n % 10) {
    case 1:
      return `${n}st`;
    case 2:
      return `${n}nd`;
    case 3:
      return `${n}rd`;
    default:
      return `${n}th`;
  }
}

/**
 * The schedule in words: "Monthly on the 1st", "Monthly on the last day"
 * (day 31), "Yearly on Mar 15". A yearly day past its month's end reads as
 * that month's last day: "Yearly on Apr 30", "Yearly on the last day of
 * Feb".
 */
export function scheduleText(s: ScheduleFields): string {
  if (s.cadence === "monthly") {
    return s.day_of_month >= LAST_DAY
      ? "Monthly on the last day"
      : `Monthly on the ${ordinal(s.day_of_month)}`;
  }
  const month = s.month_of_year;
  if (month === null || month < 1 || month > 12) return "Yearly";
  const short = monthNames[month - 1]?.slice(0, 3) ?? "";
  if (month === 2 && s.day_of_month >= 29) {
    return "Yearly on the last day of Feb";
  }
  const day = Math.min(s.day_of_month, maxDays[month - 1] ?? 31);
  return `Yearly on ${short} ${day}`;
}

/** The options of the day picker: "1st" to "30th", then "Last day". */
export const dayOptions = Array.from({ length: LAST_DAY }, (_, i) => {
  const day = i + 1;
  return {
    value: String(day),
    label: day === LAST_DAY ? "Last day" : ordinal(day),
  };
});

export const monthOptions = monthNames.map((name, i) => ({
  value: String(i + 1),
  label: name,
}));

const pad = (n: number) => String(n).padStart(2, "0");

/** The due date in year and month (1 to 12), day clamped to the month. */
export function dueIn(year: number, month: number, day: number): string {
  // Day 0 of the next month is the last day of this one.
  const last = new Date(year, month, 0).getDate();
  return `${year}-${pad(month)}-${pad(Math.min(day, last))}`;
}

/**
 * The due dates from `from` through `through`, both inclusive, inside the
 * rule's start and end, oldest first, at most `limit` of them.
 */
export function dueDates(
  s: Schedule,
  from: string,
  through: string,
  limit = 1000,
): string[] {
  const start = from < s.starts_on ? s.starts_on : from;
  const end = s.ends_on !== null && s.ends_on < through ? s.ends_on : through;
  const out: string[] = [];
  if (end < start) return out;

  let year = Number(start.slice(0, 4));
  let month = Number(start.slice(5, 7));
  if (s.cadence === "yearly") {
    if (s.month_of_year === null) return out;
    month = s.month_of_year;
  }
  while (out.length < limit) {
    const d = dueIn(year, month, s.day_of_month);
    if (d > end) break;
    if (d >= start) out.push(d);
    if (s.cadence === "yearly") {
      year++;
    } else if (month === 12) {
      year++;
      month = 1;
    } else {
      month++;
    }
  }
  return out;
}

/** The first day of the month after the date's month. */
export function firstOfNextMonth(iso: string): string {
  const year = Number(iso.slice(0, 4));
  const month = Number(iso.slice(5, 7));
  return month === 12 ? `${year + 1}-01-01` : `${year}-${pad(month + 1)}-01`;
}

/**
 * What saving a new rule adds at once, said next to the start date: every
 * due date from the start through today. Null when there are none.
 */
export function catchUpText(
  s: Schedule,
  mode: "auto" | "confirm",
  noun: { one: string; many: string },
  today: string,
): string | null {
  const dates = dueDates(s, s.starts_on, today);
  const first = dates[0];
  const last = dates[dates.length - 1];
  if (first === undefined || last === undefined) return null;
  const count = `${dates.length} ${dates.length === 1 ? noun.one : noun.many}`;
  const span =
    first === last
      ? formatShortDate(first)
      : `${formatShortDate(first)} to ${formatShortDate(last)}`;
  return mode === "auto"
    ? `Saving adds ${count} now (${span}).`
    : `${count} (${span}) will wait for you to confirm.`;
}
