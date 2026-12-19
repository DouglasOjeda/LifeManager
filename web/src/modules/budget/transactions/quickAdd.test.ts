import { describe, expect, it } from "vitest";
import { groceriesTx } from "@/test/fixtures";
import type { EntryHints, Transaction } from "./api";
import {
  canHaveOriginalPrice,
  canRefund,
  canSave,
  chipList,
  createBody,
  defaultAccountId,
  originalPriceState,
  savedMessage,
  updateBody,
  valuesFromTransaction,
  type QuickAddValues,
} from "./quickAdd";

const hints: EntryHints = {
  top_categories: ["food-coffee"],
  last_account_by_category: { "food-coffee": "acc-amex" },
  last_account_id: "acc-chase",
};

const ready: QuickAddValues = {
  kind: "expense",
  amount_cents: 500,
  category_id: "food-coffee",
  account_id: "acc-amex",
  occurred_on: "2026-12-03",
  description: "",
  is_refund: false,
  notes: "",
  original_cents: null,
};

describe("defaultAccountId", () => {
  const accounts = ["acc-cash", "acc-chase", "acc-amex"];

  it("prefers the account last used for the subcategory", () => {
    expect(defaultAccountId(hints, "food-coffee", accounts)).toBe("acc-amex");
  });

  it("falls back to the account last used at all", () => {
    expect(defaultAccountId(hints, "food-groceries", accounts)).toBe(
      "acc-chase",
    );
    expect(defaultAccountId(hints, null, accounts)).toBe("acc-chase");
  });

  it("falls back to the first account with no history", () => {
    const empty: EntryHints = {
      top_categories: [],
      last_account_by_category: {},
      last_account_id: null,
    };
    expect(defaultAccountId(empty, "food-coffee", accounts)).toBe("acc-cash");
    expect(defaultAccountId(undefined, "food-coffee", accounts)).toBe(
      "acc-cash",
    );
  });

  it("skips accounts that are no longer offered", () => {
    expect(
      defaultAccountId(hints, "food-coffee", ["acc-cash", "acc-chase"]),
    ).toBe("acc-chase");
    expect(defaultAccountId(hints, "food-coffee", ["acc-cash"])).toBe(
      "acc-cash",
    );
  });

  it("gives null with no accounts", () => {
    expect(defaultAccountId(hints, "food-coffee", [])).toBeNull();
  });
});

describe("canSave", () => {
  it("is on with an amount, a subcategory and an account", () => {
    expect(canSave(ready)).toBe(true);
  });

  it("needs an amount above zero", () => {
    expect(canSave({ ...ready, amount_cents: null })).toBe(false);
    expect(canSave({ ...ready, amount_cents: 0 })).toBe(false);
    expect(canSave({ ...ready, amount_cents: -500 })).toBe(false);
  });

  it("needs a subcategory and an account", () => {
    expect(canSave({ ...ready, category_id: null })).toBe(false);
    expect(canSave({ ...ready, account_id: "" })).toBe(false);
  });

  it("is off while the original price is not above the amount", () => {
    expect(canSave({ ...ready, original_cents: 500 })).toBe(false);
    expect(canSave({ ...ready, original_cents: 400 })).toBe(false);
    expect(canSave({ ...ready, original_cents: 501 })).toBe(true);
  });

  it("ignores a hidden original price on income and refunds", () => {
    expect(canSave({ ...ready, kind: "income", original_cents: 100 })).toBe(
      true,
    );
    expect(canSave({ ...ready, is_refund: true, original_cents: 100 })).toBe(
      true,
    );
  });
});

describe("refund and original price rules", () => {
  it("offers refunds only for expenses", () => {
    expect(canRefund("expense")).toBe(true);
    expect(canRefund("income")).toBe(false);
  });

  it("offers an original price only on non refund expenses", () => {
    expect(canHaveOriginalPrice("expense", false)).toBe(true);
    expect(canHaveOriginalPrice("expense", true)).toBe(false);
    expect(canHaveOriginalPrice("income", false)).toBe(false);
  });
});

describe("originalPriceState", () => {
  it("shows the saved amount when the original is higher", () => {
    expect(originalPriceState(4512, 5200)).toEqual({
      kind: "saved",
      cents: 688,
    });
  });

  it("is an error at or below the amount", () => {
    expect(originalPriceState(4512, 4512).kind).toBe("error");
    expect(originalPriceState(4512, 100).kind).toBe("error");
  });

  it("is an error above the $1M bound", () => {
    expect(originalPriceState(100, 100_000_001).kind).toBe("error");
  });

  it("shows nothing until both are typed", () => {
    expect(originalPriceState(null, 5200).kind).toBe("none");
    expect(originalPriceState(4512, null).kind).toBe("none");
  });
});

describe("chipList", () => {
  const names = new Map([
    ["a", "A"],
    ["b", "B"],
    ["c", "C"],
    ["d", "D"],
    ["e", "E"],
    ["f", "F"],
    ["g", "G"],
  ]);

  it("keeps the hint order and drops ids no longer offered", () => {
    expect(chipList(["b", "gone", "a"], names, null)).toEqual([
      { id: "b", name: "B" },
      { id: "a", name: "A" },
    ]);
  });

  it("puts a selected subcategory up front when it is not a chip", () => {
    const chips = chipList(["a", "b", "c", "d", "e", "f"], names, {
      id: "g",
      name: "G",
    });
    expect(chips.map((c) => c.id)).toEqual(["g", "a", "b", "c", "d", "e"]);
  });

  it("does not repeat a selected chip", () => {
    const chips = chipList(["a", "b"], names, { id: "b", name: "B" });
    expect(chips.map((c) => c.id)).toEqual(["a", "b"]);
  });

  it("can be empty", () => {
    expect(chipList([], names, null)).toEqual([]);
  });
});

describe("createBody", () => {
  it("sends the amount positive and trims text", () => {
    expect(
      createBody({ ...ready, description: "  Latte ", notes: " oat " }),
    ).toEqual({
      occurred_on: "2026-12-03",
      amount_cents: 500,
      category_id: "food-coffee",
      account_id: "acc-amex",
      description: "Latte",
      notes: "oat",
      is_refund: false,
      original_cents: null,
    });
  });

  it("drops the original price and refund flag where they do not apply", () => {
    const body = createBody({
      ...ready,
      kind: "income",
      is_refund: true,
      original_cents: 900,
    });
    expect(body.is_refund).toBe(false);
    expect(body.original_cents).toBeNull();

    const refund = createBody({
      ...ready,
      is_refund: true,
      original_cents: 900,
    });
    expect(refund.is_refund).toBe(true);
    expect(refund.original_cents).toBeNull();
  });
});

describe("updateBody", () => {
  it("sends only what changed", () => {
    const values = valuesFromTransaction(groceriesTx);
    expect(updateBody(groceriesTx, values)).toEqual({});
    expect(updateBody(groceriesTx, { ...values, description: "HEB" })).toEqual({
      description: "HEB",
    });
  });

  it("clears the original price when switching to income", () => {
    const values = valuesFromTransaction(groceriesTx);
    expect(
      updateBody(groceriesTx, {
        ...values,
        kind: "income",
        category_id: "income-paycheck",
      }),
    ).toEqual({ category_id: "income-paycheck", original_cents: null });
  });

  it("clears the original price when turning on refund", () => {
    const values = valuesFromTransaction(groceriesTx);
    expect(updateBody(groceriesTx, { ...values, is_refund: true })).toEqual({
      is_refund: true,
      original_cents: null,
    });
  });

  it("turns refund off when moving a refund to income", () => {
    const refund: Transaction = {
      ...groceriesTx,
      amount_cents: 4512,
      is_refund: true,
      original_cents: null,
      discount_cents: null,
    };
    const values = valuesFromTransaction(refund);
    expect(
      updateBody(refund, {
        ...values,
        kind: "income",
        category_id: "income-other-income",
      }),
    ).toEqual({ category_id: "income-other-income", is_refund: false });
  });
});

describe("savedMessage", () => {
  it("names the amount and subcategory", () => {
    expect(
      savedMessage({
        ...groceriesTx,
        original_cents: null,
        discount_cents: null,
      }),
    ).toBe("Saved $45.12 · Groceries");
  });

  it("adds the discount when there is one", () => {
    expect(savedMessage(groceriesTx)).toBe(
      "Saved $45.12 · Groceries · $6.88 off",
    );
  });
});
