import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubBudgetApi } from "@/test/budgetApi";
import { groceriesTx, viewerMe } from "@/test/fixtures";
import { apiError, currentPath, renderApp } from "@/test/renderApp";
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

  it("deletes after a confirm and goes back to the list", async () => {
    const api = stubBudgetApi({ transactions: [groceriesTx] });
    const { user, router } = await renderDetail();

    await user.click(screen.getByRole("button", { name: "Delete" }));
    const confirm = screen.getByRole("alertdialog");
    expect(api.writes).toHaveLength(0);
    await user.click(within(confirm).getByRole("button", { name: "Delete" }));

    await waitFor(() => expect(currentPath(router)).toBe("/budget/expenses"));
    expect(api.writes.map((w) => w.key)).toEqual([
      "DELETE /budget/transactions/tx-1",
    ]);
    expect(await screen.findByText("Nothing logged this month")).toBeTruthy();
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

describe("ExpenseListPage", () => {
  it("lists this month's entries and links to their detail", async () => {
    stubBudgetApi({ transactions: [groceriesTx] });
    const { router } = renderApp("/budget/expenses");
    const user = userEvent.setup();

    const link = await screen.findByRole("link", { name: /HEB weekly shop/ });
    expect(link.textContent).toContain("$45.12");
    await user.click(link);
    expect(currentPath(router)).toBe("/budget/expenses/tx-1");
  });

  it("updates after quick add", async () => {
    stubBudgetApi();
    renderApp("/budget/expenses");
    const user = userEvent.setup();

    await screen.findByText("Nothing logged this month");
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    const sheet = await screen.findByRole("dialog");
    await user.keyboard("5");
    await user.click(
      await within(sheet).findByRole("button", { name: "Coffee" }),
    );
    await user.click(within(sheet).getByRole("button", { name: "Save" }));

    expect(await screen.findByRole("link", { name: /Coffee/ })).toBeTruthy();
  });
});
