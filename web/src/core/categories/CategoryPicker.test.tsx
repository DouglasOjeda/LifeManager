import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { seededTree } from "@/test/fixtures";
import { queryWrapper } from "@/test/queryWrapper";
import { apiError, jsonResponse, stubApi } from "@/test/renderApp";
import { CategoryPicker } from "./CategoryPicker";

function renderPicker(
  props: Partial<Parameters<typeof CategoryPicker>[0]> = {},
  tree = seededTree(),
) {
  stubApi({ "GET /categories": () => jsonResponse(200, { items: tree }) });
  const onSelect = vi.fn();
  const { wrapper } = queryWrapper();
  render(<CategoryPicker kind="expense" onSelect={onSelect} {...props} />, {
    wrapper,
  });
  return { onSelect, user: userEvent.setup() };
}

const search = () =>
  screen.getByRole("searchbox", { name: "Search categories" });
const groupNames = () =>
  screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent);
const optionNames = () =>
  screen.getAllByRole("button").map((b) => b.textContent);

describe("CategoryPicker", () => {
  it("lists subcategories of the kind, grouped by parent", async () => {
    renderPicker();

    await screen.findByRole("button", { name: "Groceries" });
    expect(groupNames()).toEqual([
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
    const food = screen.getByRole("region", { name: "Food" });
    expect(
      within(food)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["Groceries", "Restaurants", "Coffee"]);
    // Parents are headings, never choices; income is a different kind.
    expect(screen.queryByRole("button", { name: "Food" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Paycheck" })).toBeNull();
  });

  it("lists income subcategories for kind income", async () => {
    renderPicker({ kind: "income" });

    await screen.findByRole("button", { name: "Paycheck" });
    expect(groupNames()).toEqual(["Income"]);
    expect(optionNames()).toEqual(["Paycheck", "Other Income"]);
  });

  it("filters as you type, by subcategory or parent name", async () => {
    const { user } = renderPicker();
    await screen.findByRole("button", { name: "Groceries" });

    await user.type(search(), "gro");
    expect(groupNames()).toEqual(["Food"]);
    expect(optionNames()).toEqual(["Groceries"]);

    await user.clear(search());
    await user.type(search(), "transportation");
    expect(optionNames()).toEqual([
      "Gas",
      "Car Maintenance",
      "Car Insurance",
      "Parking/Tolls",
    ]);

    await user.clear(search());
    await user.type(search(), "INSURANCE");
    expect(groupNames()).toEqual(["Housing", "Transportation"]);
    expect(optionNames()).toEqual(["Home Insurance", "Car Insurance"]);
  });

  it("says so when nothing matches", async () => {
    const { user } = renderPicker();
    await screen.findByRole("button", { name: "Groceries" });

    await user.type(search(), "zzz");

    expect(screen.queryAllByRole("button")).toHaveLength(0);
    expect(screen.getByText("No categories match “zzz”.")).toBeTruthy();
  });

  it("never offers archived subcategories", async () => {
    const tree = seededTree();
    for (const p of tree) {
      p.children = p.children.map((c) =>
        c.name === "Coffee" ? { ...c, archived: true } : c,
      );
    }
    renderPicker({}, tree);

    await screen.findByRole("button", { name: "Groceries" });
    expect(screen.queryByRole("button", { name: "Coffee" })).toBeNull();
  });

  it("calls onSelect with the option and marks the selected one", async () => {
    const { user, onSelect } = renderPicker({ selectedId: "food-coffee" });

    const coffee = await screen.findByRole("button", { name: "Coffee" });
    expect(coffee.getAttribute("aria-pressed")).toBe("true");
    expect(
      screen
        .getByRole("button", { name: "Groceries" })
        .getAttribute("aria-pressed"),
    ).toBe("false");

    await user.click(screen.getByRole("button", { name: "Groceries" }));
    expect(onSelect).toHaveBeenCalledWith(
      expect.objectContaining({
        id: "food-groceries",
        label: "Food › Groceries",
      }),
    );
  });

  it("shows an error with Try again when loading fails", async () => {
    stubApi({
      "GET /categories": () => apiError(500, "internal", "internal error"),
    });
    const { wrapper } = queryWrapper();
    render(<CategoryPicker kind="expense" onSelect={vi.fn()} />, { wrapper });

    expect((await screen.findByRole("alert")).textContent).toContain(
      "Internal error",
    );
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
  });
});
