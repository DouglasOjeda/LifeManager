import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubBudgetApi } from "@/test/budgetApi";
import { viewerMe } from "@/test/fixtures";
import { jsonResponse, renderApp } from "@/test/renderApp";

beforeEach(() => {
  // 6pm on Thu, Dec 3, 2026. Only Date is faked; timers stay real.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 3, 18, 0));
});

afterEach(() => {
  vi.useRealTimers();
});

/** Renders /budget logged in and opens quick add with the + button. */
async function openQuickAdd() {
  const result = renderApp("/budget");
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Add expense" }));
  const sheet = await screen.findByRole("dialog", { name: /Add expense/ });
  // The chips come from the prefetched hints.
  await within(sheet).findByRole("button", { name: "Coffee" });
  return { ...result, user, sheet };
}

const sheetQueries = () => within(screen.getByRole("dialog"));
const saveButton = () => sheetQueries().getByRole("button", { name: "Save" });
const accountSelect = () =>
  sheetQueries().getByLabelText<HTMLSelectElement>("Account");

describe("QuickAddSheet", () => {
  it("logs a $5 coffee in four taps: +, 5, Coffee, Save", async () => {
    const api = stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    // The amount has focus already, so typing goes straight in.
    expect(document.activeElement).toBe(within(sheet).getByLabelText("Amount"));
    await user.keyboard("5");
    await user.click(within(sheet).getByRole("button", { name: "Coffee" }));
    await user.click(saveButton());

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(api.writes).toEqual([
      {
        key: "POST /budget/transactions",
        body: {
          occurred_on: "2026-12-03",
          amount_cents: 500,
          category_id: "food-coffee",
          account_id: "acc-amex",
          description: "",
          notes: "",
          is_refund: false,
          original_cents: null,
        },
      },
    ]);
    expect(await screen.findByText("Saved $5.00 · Coffee")).toBeTruthy();
  });

  it("keeps Save off until there is an amount and a subcategory", async () => {
    stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    expect(saveButton()).toHaveProperty("disabled", true);
    await user.click(within(sheet).getByRole("button", { name: "Coffee" }));
    expect(saveButton()).toHaveProperty("disabled", true);
    await user.type(within(sheet).getByLabelText("Amount"), "0");
    expect(saveButton()).toHaveProperty("disabled", true);
    await user.clear(within(sheet).getByLabelText("Amount"));
    await user.type(within(sheet).getByLabelText("Amount"), "3.50");
    expect(saveButton()).toHaveProperty("disabled", false);
  });

  it("saves on Enter in the amount once a chip is selected", async () => {
    const api = stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    await user.keyboard("12{Enter}");
    expect(api.writes).toHaveLength(0);

    await user.click(within(sheet).getByRole("button", { name: "Gas" }));
    await user.type(within(sheet).getByLabelText("Amount"), "{Enter}");
    await waitFor(() => expect(api.writes).toHaveLength(1));
    expect(api.writes[0]?.body).toMatchObject({
      amount_cents: 1200,
      category_id: "transportation-gas",
    });
  });

  it("defaults the account to the one last used for the subcategory", async () => {
    stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    await user.click(within(sheet).getByRole("button", { name: "Coffee" }));
    expect(accountSelect().value).toBe("acc-amex");
    // No history for Groceries: the account last used at all.
    await user.click(within(sheet).getByRole("button", { name: "Groceries" }));
    expect(accountSelect().value).toBe("acc-chase");

    // Once picked by hand, the account stays put.
    await user.selectOptions(accountSelect(), "acc-cash");
    await user.click(within(sheet).getByRole("button", { name: "Coffee" }));
    expect(accountSelect().value).toBe("acc-cash");
  });

  it("Undo in the toast deletes the new entry", async () => {
    const api = stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    await user.keyboard("5");
    await user.click(within(sheet).getByRole("button", { name: "Coffee" }));
    await user.click(saveButton());
    await screen.findByText("Saved $5.00 · Coffee");

    await user.click(screen.getByRole("button", { name: "Undo" }));
    await waitFor(() =>
      expect(api.writes.map((w) => w.key)).toEqual([
        "POST /budget/transactions",
        "DELETE /budget/transactions/tx-new-1",
      ]),
    );
    expect(api.transactions).toHaveLength(0);
  });

  it("switches to income subcategories and saves a positive amount", async () => {
    const api = stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    await user.click(within(sheet).getByRole("button", { name: "Income" }));
    await within(sheet).findByRole("button", { name: "Paycheck" });
    expect(within(sheet).queryByRole("button", { name: "Coffee" })).toBeNull();

    await user.type(within(sheet).getByLabelText("Amount"), "4200");
    await user.click(within(sheet).getByRole("button", { name: "Paycheck" }));
    await user.click(saveButton());

    await waitFor(() => expect(api.writes).toHaveLength(1));
    expect(api.writes[0]?.body).toMatchObject({
      amount_cents: 420000,
      category_id: "income-paycheck",
      is_refund: false,
    });
    expect(api.transactions[0]?.amount_cents).toBe(420000);
  });

  it("offers Refund only for expenses", async () => {
    const api = stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    expect(within(sheet).getByLabelText("Refund")).toBeTruthy();
    await user.click(within(sheet).getByRole("button", { name: "Income" }));
    expect(within(sheet).queryByLabelText("Refund")).toBeNull();
    await user.click(within(sheet).getByRole("button", { name: "Expense" }));

    await user.type(within(sheet).getByLabelText("Amount"), "20");
    await user.click(within(sheet).getByRole("button", { name: "Groceries" }));
    await user.click(within(sheet).getByLabelText("Refund"));
    await user.click(saveButton());

    await waitFor(() => expect(api.writes).toHaveLength(1));
    expect(api.writes[0]?.body).toMatchObject({
      amount_cents: 2000,
      is_refund: true,
      original_cents: null,
    });
  });

  it("keeps More closed by default and shows the live saved amount", async () => {
    const api = stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    expect(within(sheet).queryByLabelText("Original price")).toBeNull();
    expect(within(sheet).queryByLabelText("Notes")).toBeNull();

    await user.keyboard("45.12");
    await user.click(within(sheet).getByRole("button", { name: "Groceries" }));
    await user.click(within(sheet).getByRole("button", { name: "More" }));
    const original = within(sheet).getByLabelText("Original price");

    await user.type(original, "45");
    expect(
      within(sheet).getByText(
        "The original price must be more than what you paid",
      ),
    ).toBeTruthy();
    expect(saveButton()).toHaveProperty("disabled", true);

    await user.clear(original);
    await user.type(original, "52");
    expect(within(sheet).getByText("You saved $6.88")).toBeTruthy();
    expect(saveButton()).toHaveProperty("disabled", false);

    await user.click(saveButton());
    await waitFor(() => expect(api.writes).toHaveLength(1));
    expect(api.writes[0]?.body).toMatchObject({
      amount_cents: 4512,
      original_cents: 5200,
    });
    expect(
      await screen.findByText("Saved $45.12 · Groceries · $6.88 off"),
    ).toBeTruthy();
  });

  it("hides the original price for income and refunds", async () => {
    stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    await user.click(within(sheet).getByRole("button", { name: "More" }));
    expect(within(sheet).getByLabelText("Original price")).toBeTruthy();
    await user.click(within(sheet).getByLabelText("Refund"));
    expect(within(sheet).queryByLabelText("Original price")).toBeNull();
    await user.click(within(sheet).getByLabelText("Refund"));
    await user.click(within(sheet).getByRole("button", { name: "Income" }));
    expect(within(sheet).queryByLabelText("Original price")).toBeNull();
    expect(within(sheet).getByLabelText("Notes")).toBeTruthy();
  });

  it("picks a subcategory from More… and shows it as a chip", async () => {
    const api = stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    await user.keyboard("30");
    await user.click(within(sheet).getByRole("button", { name: "More…" }));
    const picker = await screen.findByRole("dialog", {
      name: "Choose a category",
    });
    await user.click(within(picker).getByRole("button", { name: "Haircut" }));

    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Choose a category" }),
      ).toBeNull(),
    );
    const chip = within(sheet).getByRole("button", { name: "Haircut" });
    expect(chip.getAttribute("aria-pressed")).toBe("true");
    await user.click(saveButton());
    await waitFor(() => expect(api.writes).toHaveLength(1));
    expect(api.writes[0]?.body).toMatchObject({
      category_id: "personal-haircut",
    });
  });

  it("sends yesterday as the local calendar date", async () => {
    const api = stubBudgetApi();
    const { user, sheet } = await openQuickAdd();

    await user.keyboard("5");
    await user.click(within(sheet).getByRole("button", { name: "Coffee" }));
    await user.selectOptions(within(sheet).getByLabelText("Date"), "yesterday");
    await user.click(saveButton());

    await waitFor(() => expect(api.writes).toHaveLength(1));
    expect(api.writes[0]?.body).toMatchObject({ occurred_on: "2026-12-02" });
  });

  it("keeps what was typed and shows the error when a save fails", async () => {
    const api = stubBudgetApi({
      extra: {
        "POST /budget/transactions": () =>
          jsonResponse(400, {
            error: {
              code: "validation_failed",
              message: "some fields are not valid",
              fields: { occurred_on: "must be within 1 year from today" },
            },
          }),
      },
    });
    const { user, sheet } = await openQuickAdd();

    await user.keyboard("5");
    await user.click(within(sheet).getByRole("button", { name: "Coffee" }));
    await user.click(saveButton());

    expect(
      await within(sheet).findByText("Must be within 1 year from today"),
    ).toBeTruthy();
    expect(screen.getByRole("dialog")).toBe(sheet);
    expect(within(sheet).getByLabelText<HTMLInputElement>("Amount").value).toBe(
      "5.00",
    );
    expect(
      within(sheet)
        .getByRole("button", { name: "Coffee" })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(api.transactions).toHaveLength(0);
  });

  it("shows no + button to a viewer", async () => {
    stubBudgetApi({ me: viewerMe });
    renderApp("/budget");

    await screen.findByText("Read only");
    expect(screen.queryByRole("button", { name: "Add expense" })).toBeNull();
  });
});
