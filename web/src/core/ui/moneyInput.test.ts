import { describe, expect, it } from "vitest";
import { formatMoneyInput, parseMoneyInput } from "./moneyInput";

describe("parseMoneyInput", () => {
  it.each([
    ["12", 1200],
    ["12.5", 1250],
    ["12.", 1200],
    [".5", 50],
    ["$1,234.56", 123456],
    [" 45.12 ", 4512],
    ["0", 0],
  ])("reads %j as %d cents", (text, cents) => {
    expect(parseMoneyInput(text)).toEqual({ cents, error: null });
  });

  it.each(["", "   "])("treats %j as empty, not an error", (text) => {
    expect(parseMoneyInput(text)).toEqual({ cents: null, error: null });
  });

  it.each(["abc", "1.234", "1,23", "12..5", "$"])(
    "rejects %j as not an amount",
    (text) => {
      expect(parseMoneyInput(text)).toEqual({
        cents: null,
        error: "Enter an amount like 12.34",
      });
    },
  );

  it("rejects negatives unless allowed", () => {
    expect(parseMoneyInput("-4.20").error).toBe(
      "Enter the amount without a minus sign",
    );
    expect(parseMoneyInput("(4.20)").cents).toBeNull();
    expect(parseMoneyInput("-4.20", { allowNegative: true })).toEqual({
      cents: -420,
      error: null,
    });
  });

  it("rejects zero when not allowed", () => {
    expect(parseMoneyInput("0.00", { allowZero: false })).toEqual({
      cents: null,
      error: "Enter an amount more than $0",
    });
  });
});

describe("formatMoneyInput", () => {
  it.each([
    [123450, "1,234.50"],
    [5, "0.05"],
    [0, "0.00"],
    [-420, "-4.20"],
  ])("shows %d cents as %j", (cents, text) => {
    expect(formatMoneyInput(cents)).toBe(text);
  });
});
