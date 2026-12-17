import { describe, expect, it } from "vitest";
import { seededTree } from "@/test/fixtures";
import type { ParentCategory } from "./api";
import {
  filterCategoryOptions,
  groupByParent,
  reorderMoves,
  toCategoryOptions,
} from "./options";

describe("toCategoryOptions", () => {
  it("flattens expense subcategories in tree order with full labels", () => {
    const options = toCategoryOptions(seededTree(), { kind: "expense" });

    expect(options[0]).toEqual({
      id: "housing-rent-mortgage",
      label: "Housing › Rent/Mortgage",
      name: "Rent/Mortgage",
      parentId: "housing",
      parentName: "Housing",
      kind: "expense",
      planPeriod: "monthly",
      archived: false,
    });
    expect(options.map((o) => o.label).slice(3, 6)).toEqual([
      "Food › Groceries",
      "Food › Restaurants",
      "Food › Coffee",
    ]);
    expect(options.at(-1)?.label).toBe("Other › Miscellaneous");
  });

  it("never includes parents, only subcategories", () => {
    const ids = toCategoryOptions(seededTree(), { kind: "expense" }).map(
      (o) => o.id,
    );
    expect(ids).not.toContain("food");
    expect(ids).toHaveLength(28);
  });

  it("filters by kind", () => {
    const income = toCategoryOptions(seededTree(), { kind: "income" });
    expect(income.map((o) => o.label)).toEqual([
      "Income › Paycheck",
      "Income › Other Income",
    ]);
    expect(income.every((o) => o.kind === "income")).toBe(true);
  });

  it("carries the plan period", () => {
    const car = toCategoryOptions(seededTree(), { kind: "expense" }).find(
      (o) => o.name === "Car Insurance",
    );
    expect(car?.planPeriod).toBe("yearly");
  });

  it("keeps archived subcategories when the tree has them, marked", () => {
    const tree: ParentCategory[] = seededTree();
    const food = tree[1];
    if (!food?.children[2]) throw new Error("fixture changed");
    food.children[2] = { ...food.children[2], archived: true };

    const coffee = toCategoryOptions(tree, { kind: "expense" }).find(
      (o) => o.name === "Coffee",
    );
    expect(coffee?.archived).toBe(true);
  });
});

describe("filterCategoryOptions", () => {
  const options = toCategoryOptions(seededTree(), { kind: "expense" });
  const names = (q: string) =>
    filterCategoryOptions(options, q).map((o) => o.label);

  it("returns everything for an empty query", () => {
    expect(filterCategoryOptions(options, "  ")).toBe(options);
  });

  it("matches subcategory names, ignoring case", () => {
    expect(names("GRO")).toEqual(["Food › Groceries"]);
  });

  it("matches the parent name, so a parent finds all its children", () => {
    expect(names("food")).toEqual([
      "Food › Groceries",
      "Food › Restaurants",
      "Food › Coffee",
    ]);
  });

  it("needs every word to match", () => {
    expect(names("food cof")).toEqual(["Food › Coffee"]);
    expect(names("insurance car")).toEqual(["Transportation › Car Insurance"]);
  });

  it("ignores accents", () => {
    const first = options[0];
    if (!first) throw new Error("fixture changed");
    const cafe = { ...first, name: "Café", label: "Housing › Café" };
    expect(filterCategoryOptions([cafe], "cafe")).toEqual([cafe]);
    expect(filterCategoryOptions([first], "hóusing")).toEqual([first]);
  });

  it("returns nothing when nothing matches", () => {
    expect(names("zzz")).toEqual([]);
  });
});

describe("groupByParent", () => {
  it("groups options by parent, keeping the order", () => {
    const groups = groupByParent(
      toCategoryOptions(seededTree(), { kind: "expense" }),
    );
    expect(groups.map((g) => g.parentName)).toEqual([
      "Housing",
      "Food",
      "Transportation",
      "Utilities",
      "Health",
      "Personal",
      "Entertainment",
      "Giving",
      "Savings",
      "Other",
    ]);
    expect(groups[1]?.options.map((o) => o.name)).toEqual([
      "Groceries",
      "Restaurants",
      "Coffee",
    ]);
  });

  it("returns no groups for no options", () => {
    expect(groupByParent([])).toEqual([]);
  });
});

describe("reorderMoves", () => {
  const subs = (...orders: number[]) =>
    orders.map((sort_order, i) => ({ id: `s${i}`, sort_order }));

  it("swaps two neighbours when every sort_order is unique", () => {
    expect(reorderMoves(subs(0, 1, 2), 1, "up")).toEqual([
      { id: "s1", sort_order: 0 },
      { id: "s0", sort_order: 1 },
    ]);
    expect(reorderMoves(subs(0, 5, 9), 1, "down")).toEqual([
      { id: "s1", sort_order: 9 },
      { id: "s2", sort_order: 5 },
    ]);
  });

  it("renumbers when sort_orders tie, writing only what changes", () => {
    expect(reorderMoves(subs(0, 0, 0), 2, "up")).toEqual([
      { id: "s2", sort_order: 1 },
      { id: "s1", sort_order: 2 },
    ]);
    expect(reorderMoves(subs(0, 1, 1), 0, "down")).toEqual([
      { id: "s1", sort_order: 0 },
      { id: "s0", sort_order: 1 },
      { id: "s2", sort_order: 2 },
    ]);
  });

  it("does nothing past either end", () => {
    expect(reorderMoves(subs(0, 1), 0, "up")).toEqual([]);
    expect(reorderMoves(subs(0, 1), 1, "down")).toEqual([]);
  });
});
