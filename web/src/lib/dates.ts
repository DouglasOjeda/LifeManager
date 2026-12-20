// Calendar dates (no time) travel as "YYYY-MM-DD" strings, which is what the
// API takes for DATE columns. They are always read from the phone's local
// calendar: toISOString() is UTC and turns into tomorrow in the evening.

const pad = (n: number) => String(n).padStart(2, "0");

/** The local calendar date of `date` as "YYYY-MM-DD". */
export function localISODate(date: Date): string {
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

/** Today on the phone's calendar, "YYYY-MM-DD". */
export function todayISO(now: Date = new Date()): string {
  return localISODate(now);
}

/** Yesterday on the phone's calendar, "YYYY-MM-DD". */
export function yesterdayISO(now: Date = new Date()): string {
  const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  return localISODate(d);
}

/** This month on the phone's calendar, "YYYY-MM". */
export function currentMonth(now: Date = new Date()): string {
  return localISODate(now).slice(0, 7);
}

/** "2026-12-03" as a local Date at midnight, or null if it is not a date. */
export function parseISODate(iso: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  if (!m) return null;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const date = new Date(y, mo - 1, d);
  // new Date rolls Feb 30 over into March; that is not a real date.
  if (date.getMonth() !== mo - 1 || date.getDate() !== d) return null;
  return date;
}

const longDate = new Intl.DateTimeFormat("en-US", {
  weekday: "short",
  month: "short",
  day: "numeric",
  year: "numeric",
});

const shortDate = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
});

/** "2026-12-03" -> "Wed, Dec 3, 2026". Anything else is returned as is. */
export function formatLongDate(iso: string): string {
  const date = parseISODate(iso);
  return date ? longDate.format(date) : iso;
}

/** "2026-12-03" -> "Dec 3". Anything else is returned as is. */
export function formatShortDate(iso: string): string {
  const date = parseISODate(iso);
  return date ? shortDate.format(date) : iso;
}

/** "2026-12" as its year and month (1 to 12), or null if it is not a month. */
export function parseMonth(
  month: string,
): { year: number; month: number } | null {
  const m = /^(\d{4})-(0[1-9]|1[0-2])$/.exec(month);
  if (!m) return null;
  return { year: Number(m[1]), month: Number(m[2]) };
}

/** "2026-12" moved by n months: addMonths("2026-12", 1) is "2027-01". */
export function addMonths(month: string, n: number): string {
  const parsed = parseMonth(month);
  if (!parsed) return month;
  const d = new Date(parsed.year, parsed.month - 1 + n, 1);
  return localISODate(d).slice(0, 7);
}

const monthYear = new Intl.DateTimeFormat("en-US", {
  month: "long",
  year: "numeric",
});

/** "2026-12" -> "December 2026". Anything else is returned as is. */
export function formatMonth(month: string): string {
  const parsed = parseMonth(month);
  return parsed
    ? monthYear.format(new Date(parsed.year, parsed.month - 1, 1))
    : month;
}

const dayHeading = new Intl.DateTimeFormat("en-US", {
  weekday: "short",
  month: "short",
  day: "numeric",
});

/**
 * The heading of a day in an expense list: "Today", "Yesterday", or
 * "Thu, Dec 3" for any other day, on the phone's calendar.
 */
export function dayLabel(iso: string, now: Date = new Date()): string {
  if (iso === todayISO(now)) return "Today";
  if (iso === yesterdayISO(now)) return "Yesterday";
  const date = parseISODate(iso);
  return date ? dayHeading.format(date) : iso;
}
