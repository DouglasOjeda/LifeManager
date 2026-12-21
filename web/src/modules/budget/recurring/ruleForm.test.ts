import { describe, expect, it } from "vitest";
import { groceriesTx, rentRule } from "@/test/fixtures";
import type { RecurringRule } from "./api";
import {
  blankRule,
  changesSchedule,
  createBody,
  ruleSchema,
  updateBody,
  valuesFromRule,
  valuesFromTransaction,
  type RuleFormValues,
} from "./ruleForm";

const valid: RuleFormValues = {
  ...blankRule("2026-12-03"),
  name: "Rent",
  amount_cents: 150000,
  category_id: "housing-rent-mortgage",
  account_id: "acc-chase",
  day_of_month: 1,
};

/** The field messages the schema gives, by field. */
function errorsOf(values: RuleFormValues): Record<string, string> {
  const result = ruleSchema.safeParse(values);
  if (result.success) return {};
  return Object.fromEntries(
    result.error.issues.map((i) => [i.path.join("."), i.message]),
  );
}

describe("ruleSchema", () => {
  it("accepts a whole rule", () => {
    expect(errorsOf(valid)).toEqual({});
  });

  it("needs a month for a yearly rule", () => {
    expect(
      errorsOf({ ...valid, cadence: "yearly", month_of_year: null }),
    ).toEqual({
      month_of_year: "Pick a month",
    });
    expect(errorsOf({ ...valid, cadence: "yearly", month_of_year: 3 })).toEqual(
      {},
    );
  });

  it("does not need a month for a monthly rule", () => {
    expect(
      errorsOf({ ...valid, cadence: "monthly", month_of_year: null }),
    ).toEqual({});
  });

  it("needs a name, an amount, a category and an account", () => {
    expect(
      errorsOf({
        ...valid,
        name: "  ",
        amount_cents: null,
        category_id: null,
        account_id: "",
      }),
    ).toEqual({
      name: "Enter a name",
      amount_cents: "Enter an amount",
      category_id: "Pick a category",
      account_id: "Pick an account",
    });
  });

  it("checks the amount and name limits", () => {
    expect(
      errorsOf({ ...valid, amount_cents: 100_000_001, name: "x".repeat(61) }),
    ).toEqual({
      amount_cents: "Enter an amount up to $1,000,000",
      name: "Use 60 characters or fewer",
    });
  });

  it("needs a start date and an end date not before it", () => {
    expect(errorsOf({ ...valid, starts_on: "" })).toEqual({
      starts_on: "Pick a start date",
    });
    expect(errorsOf({ ...valid, ends_on: "2026-11-30" })).toEqual({
      ends_on: "End after the start date",
    });
    expect(errorsOf({ ...valid, ends_on: "2026-12-03" })).toEqual({});
  });
});

describe("request bodies", () => {
  it("sends no month for a monthly rule and null for no end", () => {
    expect(createBody({ ...valid, name: " Rent ", month_of_year: 5 })).toEqual({
      name: "Rent",
      amount_cents: 150000,
      category_id: "housing-rent-mortgage",
      account_id: "acc-chase",
      cadence: "monthly",
      day_of_month: 1,
      month_of_year: null,
      mode: "confirm",
      starts_on: "2026-12-03",
      ends_on: null,
    });
  });

  it("patches only what changed", () => {
    const values = valuesFromRule(rentRule);
    expect(updateBody(rentRule, values)).toEqual({});
    expect(updateBody(rentRule, { ...values, amount_cents: 155000 })).toEqual({
      amount_cents: 155000,
    });
  });

  it("clears the month and the end date with null", () => {
    const yearly: RecurringRule = {
      ...rentRule,
      cadence: "yearly",
      month_of_year: 3,
      ends_on: "2027-12-31",
    };
    const body = updateBody(yearly, {
      ...valuesFromRule(yearly),
      cadence: "monthly",
      ends_on: "",
    });
    expect(body).toEqual({
      cadence: "monthly",
      month_of_year: null,
      ends_on: null,
    });
    expect(changesSchedule(body)).toBe(true);
    expect(changesSchedule({ name: "Rent", amount_cents: 1 })).toBe(false);
  });
});

describe("valuesFromTransaction", () => {
  it("starts from the entry, monthly on its day, Confirm, next month", () => {
    expect(valuesFromTransaction(groceriesTx)).toEqual({
      kind: "expense",
      name: "HEB weekly shop",
      amount_cents: 4512,
      category_id: "food-groceries",
      account_id: "acc-amex",
      cadence: "monthly",
      day_of_month: 3,
      month_of_year: 12,
      mode: "confirm",
      starts_on: "2027-01-01",
      ends_on: "",
    });
  });

  it("uses the subcategory as the name when there is no description", () => {
    expect(
      valuesFromTransaction({ ...groceriesTx, description: "" }).name,
    ).toBe("Groceries");
  });
});
