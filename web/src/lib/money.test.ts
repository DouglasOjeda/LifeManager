import { describe, expect, it } from "vitest";
import { formatCents, formatDollars, parseDollarsToCents } from "./money";

describe("formatCents", () => {
  it.each([
    [0, "$0.00"],
    [1, "$0.01"],
    [99, "$0.99"],
    [100, "$1.00"],
    [1999, "$19.99"],
    [123456, "$1,234.56"],
    [100000000, "$1,000,000.00"],
    [-1200, "-$12.00"],
    [-1, "-$0.01"],
    [-123456, "-$1,234.56"],
  ])("formats %i as %s", (cents, expected) => {
    expect(formatCents(cents)).toBe(expected);
  });
});

describe("formatDollars", () => {
  it("drops .00 for whole dollars only", () => {
    expect(formatDollars(300000)).toBe("$3,000");
    expect(formatDollars(300050)).toBe("$3,000.50");
    expect(formatDollars(5)).toBe("$0.05");
    expect(formatDollars(0)).toBe("$0");
  });

  it("keeps the minus sign", () => {
    expect(formatDollars(-120000)).toBe("-$1,200");
    expect(formatDollars(-120001)).toBe("-$1,200.01");
  });
});

describe("parseDollarsToCents", () => {
  it.each([
    // Plain amounts
    ["12", 1200],
    ["12.5", 1250],
    ["12.50", 1250],
    ["12.", 1200],
    [".5", 50],
    ["0", 0],
    ["0.00", 0],
    ["0.01", 1],
    ["007", 700],
    // Classic float traps
    ["0.1", 10],
    ["0.2", 20],
    ["1.15", 115],
    ["19.99", 1999],
    ["4.35", 435],
    ["1.10", 110],
    ["2.67", 267],
    // Large amounts and grouping
    ["1000000", 100000000],
    ["1,000,000", 100000000],
    ["$1,234.56", 123456],
    ["1,234", 123400],
    ["90071992547409.91", 9007199254740991],
    // Dollar sign and whitespace
    ["$12", 1200],
    ["  $12.34  ", 1234],
    // Negatives
    ["-4.20", -420],
    ["-$4.20", -420],
    ["(4.20)", -420],
    ["($1,234.56)", -123456],
    ["( 4.20 )", -420],
    ["-0", 0],
    ["(0.00)", 0],
  ])("parses %j as %i", (input, expected) => {
    expect(parseDollarsToCents(input)).toBe(expected);
  });

  it("never returns negative zero", () => {
    expect(Object.is(parseDollarsToCents("-0"), 0)).toBe(true);
    expect(Object.is(parseDollarsToCents("(0)"), 0)).toBe(true);
  });

  it.each([
    // Empty and lone symbols
    "",
    "   ",
    ".",
    "$",
    "-",
    "-$",
    "()",
    // More than two decimals
    "1.155",
    "0.001",
    "12.345",
    // Letters and junk
    "abc",
    "12a",
    "a12",
    "1e3",
    "12 34",
    "1.2.3",
    "12..5",
    "NaN",
    "Infinity",
    // Badly placed commas
    "1,23",
    "12,34.56",
    ",123",
    "1,,234",
    "1234,567",
    // Signs in odd places or doubled
    "--4",
    "(-4.20)",
    "4.20-",
    "+4.20",
    "$-4.20",
    "(4.20",
    "4.20)",
    // Too large to hold exactly
    "90071992547409.92",
    "99999999999999999999",
  ])("rejects %j", (input) => {
    expect(parseDollarsToCents(input)).toBeNull();
  });
});
