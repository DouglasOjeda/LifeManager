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
