// Money is always integer cents. Negative = money out, positive = money in.
// Convert to dollars only for display, and parse user input as a string so
// float rounding (1.15 * 100 = 114.99999...) can never sneak in.

const usd = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
});

/** Formats cents for display: 123456 -> "$1,234.56", -1200 -> "-$12.00". */
export function formatCents(cents: number): string {
  // Division is fine here because the result is only displayed.
  return usd.format(cents / 100);
}

/**
 * Like formatCents, without the cents when they are zero: 300000 ->
 * "$3,000", 300050 -> "$3,000.50". For plans and totals, where most
 * amounts are whole dollars.
 */
export function formatDollars(cents: number): string {
  const text = formatCents(cents);
  return cents % 100 === 0 ? text.replace(/\.00$/, "") : text;
}

// Whole dollars (plain digits or correctly grouped with commas), then an
// optional fraction of at most two digits.
const amountPattern = /^(\d{1,3}(?:,\d{3})+|\d*)(?:\.(\d{0,2}))?$/;

/**
 * Parses a dollar amount typed by a person into integer cents.
 * Accepts "12", "12.5", "12.50", "$1,234.56", "-4.20" and "(4.20)" (negative).
 * Returns null for anything else: empty input, letters, more than two
 * decimals, badly placed commas, or amounts too large to hold exactly.
 */
export function parseDollarsToCents(input: string): number | null {
  let s = input.trim();
  let negative = false;

  if (s.startsWith("(") && s.endsWith(")")) {
    negative = true;
    s = s.slice(1, -1).trim();
  }
  if (s.startsWith("-")) {
    if (negative) return null; // "(-4.20)" is ambiguous, reject it.
    negative = true;
    s = s.slice(1);
  }
  if (s.startsWith("$")) {
    s = s.slice(1);
  }

  const match = amountPattern.exec(s);
  if (!match) return null;

  const whole = (match[1] ?? "").replaceAll(",", "");
  const fraction = match[2] ?? "";
  if (whole === "" && fraction === "") return null; // "", ".", "$", "-"

  const cents = Number(whole || "0") * 100 + Number(fraction.padEnd(2, "0"));
  if (!Number.isSafeInteger(cents)) return null;

  return negative && cents !== 0 ? -cents : cents;
}
