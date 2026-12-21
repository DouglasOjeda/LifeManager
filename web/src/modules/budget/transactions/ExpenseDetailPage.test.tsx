import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubBudgetApi } from "@/test/budgetApi";
import { groceriesTx, rentRule, viewerMe } from "@/test/fixtures";
import {
  apiError,
  currentPath,
  jsonResponse,
  renderApp,
  testMe,
  unauthenticated,
} from "@/test/renderApp";
import type { Transaction } from "./api";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 3, 18, 0));
});

afterEach(() => {
  vi.useRealTimers();
});

/** The value next to a label in the detail list. */
function row(label: string): string {
  const term = screen.getByText(label, { selector: "dt" });
  return term.nextElementSibling?.textContent ?? "";
}

async function renderDetail(tx: Transaction = groceriesTx) {
  const result = renderApp(`/budget/expenses/${tx.id}`);
  await screen.findByText("Date", { selector: "dt" });
  return { ...result, user: userEvent.setup() };
}

describe("ExpenseDetailPage", () => {
  it("shows the amount, description and every detail row", async () => {
    stubBudgetApi({ transactions: [groceriesTx] });
    await renderDetail();

    expect(screen.getByText("$45.12")).toBeTruthy();
    expect(screen.getByText("HEB weekly shop")).toBeTruthy();
    expect(row("Date")).toBe("Thu, Dec 3, 2026");
    expect(row("Category")).toBe("Food › Groceries");
    expect(row("Account")).toBe("Amex");
    expect(row("Original")).toBe("$52.00 (saved $6.88)");
    expect(row("Notes")).toBe("—");
  });

  it("labels refunds and leaves out an unset original price", async () => {
    const refund: Transaction = {
      ...groceriesTx,
      amount_cents: 2000,
      display_cents: 2000,
      is_refund: true,
      original_cents: null,
      discount_cents: null,
      notes: "Returned the blender",
    };
    stubBudgetApi({ transactions: [refund] });
    await renderDetail(refund);

    expect(screen.getByText("Refund")).toBeTruthy();
    expect(screen.queryByText("Original", { selector: "dt" })).toBeNull();
    expect(row("Notes")).toBe("Returned the blender");
  });

  it("shows no Edit or Delete to a viewer", async () => {
    stubBudgetApi({ me: viewerMe, transactions: [groceriesTx] });
    await renderDetail();

    expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
  });

  it("edits in the quick add sheet, filled in, with More open", async () => {
    const api = stubBudgetApi({ transactions: [groceriesTx] });
    const { user } = await renderDetail();

    await user.click(screen.getByRole("button", { name: "Edit" }));
    const sheet = await screen.findByRole("dialog", { name: "Edit expense" });
    expect(within(sheet).getByLabelText<HTMLInputElement>("Amount").value).toBe(
      "45.12",
    );
    expect(
      within(sheet)
        .getByRole("button", { name: "Groceries" })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(
      within(sheet).getByLabelText<HTMLSelectElement>("Account").value,
    ).toBe("acc-amex");
    // More is open because the entry has an original price.
    expect(
      within(sheet).getByLabelText<HTMLInputElement>("Original price").value,
    ).toBe("52.00");
    expect(within(sheet).getByText("You saved $6.88")).toBeTruthy();

    const description = within(sheet).getByLabelText("Description (optional)");
    await user.clear(description);
    await user.type(description, "HEB");
    await user.click(
      within(sheet).getByRole("button", { name: "Save changes" }),
    );

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(api.writes).toEqual([
      {
        key: "PATCH /budget/transactions/tx-1",
        body: { description: "HEB" },
      },
    ]);
    expect(await screen.findByText("HEB")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  });

  it("clears the original price in the same PATCH when switching to income", async () => {
    const api = stubBudgetApi({ transactions: [groceriesTx] });
    const { user } = await renderDetail();

    await user.click(screen.getByRole("button", { name: "Edit" }));
    const sheet = await screen.findByRole("dialog", { name: "Edit expense" });
    await user.click(within(sheet).getByRole("button", { name: "Income" }));
    await user.click(
      await within(sheet).findByRole("button", { name: "Paycheck" }),
    );
    await user.click(
      within(sheet).getByRole("button", { name: "Save changes" }),
    );

    await waitFor(() => expect(api.writes).toHaveLength(1));
    expect(api.writes[0]?.body).toEqual({
      category_id: "income-paycheck",
      original_cents: null,
    });
  });

  it("deletes after a confirm and goes to its subcategory's list", async () => {
    const api = stubBudgetApi({ transactions: [groceriesTx] });
    const { user, router } = await renderDetail();

    await user.click(screen.getByRole("button", { name: "Delete" }));
    const confirm = screen.getByRole("alertdialog");
    expect(api.writes).toHaveLength(0);
    await user.click(within(confirm).getByRole("button", { name: "Delete" }));

    await waitFor(() =>
      expect(currentPath(router)).toBe(
        "/budget/c/food/food-groceries?month=2026-12",
      ),
    );
    expect(api.writes.map((w) => w.key)).toEqual([
      "DELETE /budget/transactions/tx-1",
    ]);
    expect(
      await screen.findByText("Nothing logged here this month"),
    ).toBeTruthy();
  });

  it("names the rule an entry came from and links to it", async () => {
    const fromRule: Transaction = {
      ...groceriesTx,
      recurring: { rule_id: "rule-rent", name: "Rent" },
    };
    stubBudgetApi({ transactions: [fromRule], rules: [rentRule] });
    const { user, router } = await renderDetail(fromRule);

    expect(row("Recurring")).toBe("Rent ›");
    // It already repeats: nothing to make recurring.
    expect(screen.queryByRole("button", { name: "Make recurring" })).toBeNull();

    await user.click(screen.getByRole("link", { name: /Rent/ }));
    expect(currentPath(router)).toBe("/settings/recurring?rule=rule-rent");
    expect(
      await screen.findByRole("dialog", { name: "Edit recurring" }),
    ).toBeTruthy();
  });

  it("makes a rule from the entry, filled in, starting next month", async () => {
    const api = stubBudgetApi({ transactions: [groceriesTx] });
    const { user } = await renderDetail();
    expect(screen.queryByText("Recurring", { selector: "dt" })).toBeNull();

    await user.click(screen.getByRole("button", { name: "Make recurring" }));
    const sheet = await screen.findByRole("dialog", { name: "New recurring" });
    expect(within(sheet).getByLabelText<HTMLInputElement>("Name").value).toBe(
      "HEB weekly shop",
    );
    expect(within(sheet).getByLabelText<HTMLInputElement>("Amount").value).toBe(
      "45.12",
    );
    expect(
      within(sheet).getByRole("button", { name: /^Category/ }).textContent,
    ).toContain("Food › Groceries");
    expect(
      within(sheet).getByLabelText<HTMLSelectElement>("Account").value,
    ).toBe("acc-amex");
    expect(within(sheet).getByLabelText<HTMLSelectElement>("Day").value).toBe(
      "3",
    );
    expect(
      within(sheet)
        .getByRole("button", { name: "Confirm" })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(within(sheet).getByLabelText<HTMLInputElement>("Starts").value).toBe(
      "2027-01-01",
    );

    await user.click(
      within(sheet).getByRole("button", { name: "Add recurring" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(api.writes).toEqual([
      {
        key: "POST /budget/recurring",
        body: {
          name: "HEB weekly shop",
          amount_cents: 4512,
          category_id: "food-groceries",
          account_id: "acc-amex",
          cadence: "monthly",
          day_of_month: 3,
          month_of_year: null,
          mode: "confirm",
          starts_on: "2027-01-01",
          ends_on: null,
        },
      },
    ]);
    expect(
      await screen.findByText(
        "Added HEB weekly shop · next on Sun, Jan 3, 2027",
      ),
    ).toBeTruthy();
  });

  it("offers no Make recurring for a refund", async () => {
    const refund: Transaction = { ...groceriesTx, is_refund: true };
    stubBudgetApi({ transactions: [refund] });
    await renderDetail(refund);
    expect(screen.queryByRole("button", { name: "Make recurring" })).toBeNull();
  });

  it("goes Back to the subcategory list when it was opened through login", async () => {
    let loggedIn = false;
    stubBudgetApi({
      transactions: [groceriesTx],
      extra: {
        "GET /auth/me": () =>
          loggedIn ? jsonResponse(200, testMe) : unauthenticated(),
        "POST /auth/login": () => {
          loggedIn = true;
          return jsonResponse(200, testMe);
        },
      },
    });
    const user = userEvent.setup();
    const { router } = renderApp("/budget/expenses/tx-1");

    await screen.findByRole("heading", { name: "Log in" });
    expect(currentPath(router)).toBe("/login?next=/budget/expenses/tx-1");
    await user.type(screen.getByLabelText("Email"), "douglas@example.com");
    await user.type(screen.getByLabelText("Password"), "secret-password");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    await screen.findByText("Date", { selector: "dt" });

    // Nothing of the app is behind it: Back names where it goes.
    expect(screen.queryByRole("link", { name: "Back" })).toBeNull();
    await user.click(screen.getByRole("link", { name: "Groceries" }));
    await waitFor(() =>
      expect(currentPath(router)).toBe(
        "/budget/c/food/food-groceries?month=2026-12",
      ),
    );
  });

  it("says when the entry does not exist", async () => {
    stubBudgetApi({
      extra: {
        "GET /budget/transactions/tx-gone": () =>
          apiError(404, "not_found", "transaction not found"),
      },
    });
    renderApp("/budget/expenses/tx-gone");
    expect(await screen.findByText("Entry not found")).toBeTruthy();
  });
});
