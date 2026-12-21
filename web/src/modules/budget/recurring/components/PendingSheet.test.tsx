import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubBudgetApi } from "@/test/budgetApi";
import { netflixPending, viewerMe } from "@/test/fixtures";
import {
  apiError,
  currentPath,
  jsonResponse,
  renderApp,
} from "@/test/renderApp";
import type { PendingOccurrence } from "../api";
import { pendingForMonth } from "../pending";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 3, 18, 0));
});

afterEach(() => {
  vi.useRealTimers();
});

const gymPending: PendingOccurrence = {
  ...netflixPending,
  id: "occ-gym",
  due_on: "2026-11-30",
  rule: { id: "rule-gym", name: "Gym" },
  amount_cents: 4000,
};

/** Opens the month and taps "N recurring to confirm". */
async function openPending() {
  const user = userEvent.setup();
  const result = renderApp("/budget");
  await user.click(
    await screen.findByRole("link", { name: /recurring to confirm/ }),
  );
  const sheet = await screen.findByRole("dialog", {
    name: "Recurring to confirm",
  });
  return { ...result, user, sheet };
}

/** The list item for a rule in the sheet. */
function item(sheet: HTMLElement, name: string): HTMLElement {
  const items = within(sheet).getAllByRole("listitem");
  const found = items.find((li) => li.textContent?.startsWith(name));
  if (!found) throw new Error(`no pending item ${name}`);
  return found;
}

describe("pendingForMonth", () => {
  it("keeps what is due on or before the month's last day", () => {
    const items = [gymPending, netflixPending];
    expect(pendingForMonth(items, "2026-11")).toEqual([gymPending]);
    expect(pendingForMonth(items, "2026-12")).toEqual(items);
    expect(pendingForMonth(items, "2026-10")).toEqual([]);
  });
});

describe("PendingSheet", () => {
  it("creates Netflix $15.49 as Confirm, then one tap confirms it", async () => {
    const api = stubBudgetApi();
    const user = userEvent.setup();
    const { router } = renderApp("/settings/recurring");

    await user.click(
      await screen.findByRole("button", { name: "Add recurring" }),
    );
    const ruleSheet = await screen.findByRole("dialog", {
      name: "New recurring",
    });
    await user.type(within(ruleSheet).getByLabelText("Name"), "Netflix");
    await user.type(within(ruleSheet).getByLabelText("Amount"), "15.49");
    await user.click(
      within(ruleSheet).getByRole("button", { name: /^Category/ }),
    );
    const picker = await screen.findByRole("dialog", {
      name: "Choose a category",
    });
    await user.click(
      await within(picker).findByRole("button", { name: "Subscriptions" }),
    );
    await user.selectOptions(within(ruleSheet).getByLabelText("Day"), "2");
    // Confirm is the default mode; the start (today) has the 2nd behind it,
    // so nothing is due yet. Start it on the 1st instead.
    const starts = within(ruleSheet).getByLabelText("Starts");
    await user.clear(starts);
    await user.type(starts, "2026-12-01");
    expect(
      await within(ruleSheet).findByText(
        "1 expense (Dec 2) will wait for you to confirm.",
      ),
    ).toBeTruthy();
    await user.click(
      within(ruleSheet).getByRole("button", { name: "Add recurring" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    await router.navigate("/budget");
    await user.click(
      await screen.findByRole("link", { name: "1 recurring to confirm" }),
    );
    const sheet = await screen.findByRole("dialog", {
      name: "Recurring to confirm",
    });
    const netflix = item(sheet, "Netflix");
    expect(netflix.textContent).toContain("Due Wed, Dec 2, 2026");
    expect(netflix.textContent).toContain("$15.49");

    await user.click(within(netflix).getByRole("button", { name: "Confirm" }));

    expect(
      await within(sheet).findByText("All done. Nothing left to confirm."),
    ).toBeTruthy();
    expect(await screen.findByText("Confirmed Netflix · $15.49")).toBeTruthy();
    const confirm = api.writes.find((w) => w.key.endsWith("/confirm"));
    expect(confirm?.body).toEqual({});
    expect(api.transactions).toHaveLength(1);
    expect(api.transactions[0]?.recurring?.name).toBe("Netflix");

    // Closing goes back to the month, which counts it now.
    await user.click(within(sheet).getByRole("button", { name: "Close" }));
    await waitFor(() => expect(currentPath(router)).toBe("/budget"));
    await waitFor(() =>
      expect(
        screen.queryByRole("link", { name: /recurring to confirm/ }),
      ).toBeNull(),
    );
    const personal = await screen.findByRole("link", { name: /Personal/ });
    expect(personal.textContent).toContain("$15.49");
  });

  it("edits the amount, date and account, then confirms", async () => {
    const api = stubBudgetApi({ pending: [netflixPending] });
    const { user, sheet } = await openPending();

    const netflix = item(sheet, "Netflix");
    await user.click(within(netflix).getByRole("button", { name: "Edit" }));
    const amount = within(netflix).getByLabelText<HTMLInputElement>("Amount");
    expect(amount.value).toBe("15.49");
    expect(within(netflix).getByLabelText<HTMLInputElement>("Date").value).toBe(
      "2026-12-02",
    );
    await user.clear(amount);
    await user.type(amount, "16.99");
    await user.selectOptions(
      within(netflix).getByLabelText("Account"),
      "acc-chase",
    );
    await user.click(within(netflix).getByRole("button", { name: "Confirm" }));

    expect(await screen.findByText("Confirmed Netflix · $16.99")).toBeTruthy();
    expect(api.writes).toEqual([
      {
        key: "POST /budget/recurring/occurrences/occ-netflix/confirm",
        body: { amount_cents: 1699, account_id: "acc-chase" },
      },
    ]);
    expect(api.transactions[0]?.display_cents).toBe(1699);
  });

  it("skips one, leaving the others", async () => {
    const api = stubBudgetApi({ pending: [gymPending, netflixPending] });
    const { user, sheet } = await openPending();
    expect(
      screen.getByRole("link", { name: /2 recurring to confirm/ }),
    ).toBeTruthy();

    await user.click(
      within(item(sheet, "Gym")).getByRole("button", { name: "Skip" }),
    );

    expect(
      await screen.findByText("Skipped Gym for Mon, Nov 30, 2026"),
    ).toBeTruthy();
    await waitFor(() =>
      expect(within(sheet).getAllByRole("listitem")).toHaveLength(1),
    );
    expect(api.writes.map((w) => w.key)).toEqual([
      "POST /budget/recurring/occurrences/occ-gym/skip",
    ]);
    expect(api.transactions).toEqual([]);
  });

  it.each(["Confirm", "Skip"])(
    "shows the %s toast when the refetch after it is slow",
    async (action) => {
      // On a real network the row is gone (dropped from the list at once)
      // well before the refetches finish.
      const slowPending = async () => {
        await new Promise((resolve) => setTimeout(resolve, 50));
        return jsonResponse(200, { items: api.pending });
      };
      const api = stubBudgetApi({
        pending: [netflixPending],
        extra: { "GET /budget/recurring/pending": slowPending },
      });
      const { user, sheet } = await openPending();
      await within(sheet).findByText("Netflix");

      await user.click(
        within(item(sheet, "Netflix")).getByRole("button", { name: action }),
      );
      expect(
        await screen.findByText(
          action === "Confirm"
            ? "Confirmed Netflix · $15.49"
            : "Skipped Netflix for Wed, Dec 2, 2026",
        ),
      ).toBeTruthy();
    },
  );

  it("says when another phone already handled it", async () => {
    stubBudgetApi({
      pending: [netflixPending],
      extra: {
        "POST /budget/recurring/occurrences/occ-netflix/confirm": () =>
          apiError(409, "conflict", "already confirmed or skipped"),
      },
    });
    const { user, sheet } = await openPending();

    await user.click(
      within(item(sheet, "Netflix")).getByRole("button", { name: "Confirm" }),
    );
    expect(await screen.findByText("Netflix was already handled")).toBeTruthy();
  });

  it("names the field when the API rejects an edit", async () => {
    stubBudgetApi({
      pending: [netflixPending],
      extra: {
        "POST /budget/recurring/occurrences/occ-netflix/confirm": () =>
          jsonResponse(400, {
            error: {
              code: "validation_failed",
              message: "some fields are not valid",
              fields: { occurred_on: "must be at most 1 year in the future" },
            },
          }),
      },
    });
    const { user, sheet } = await openPending();

    const netflix = item(sheet, "Netflix");
    await user.click(within(netflix).getByRole("button", { name: "Edit" }));
    await user.click(within(netflix).getByRole("button", { name: "Confirm" }));
    expect((await within(netflix).findByRole("alert")).textContent).toBe(
      "Date: Must be at most 1 year in the future",
    );
  });

  it("shows a viewer the list with no buttons", async () => {
    stubBudgetApi({ me: viewerMe, pending: [netflixPending] });
    const { sheet } = await openPending();

    expect(item(sheet, "Netflix").textContent).toContain("$15.49");
    expect(within(sheet).queryByRole("button", { name: "Confirm" })).toBeNull();
    expect(within(sheet).queryByRole("button", { name: "Skip" })).toBeNull();
  });

  it("opens from a link and closes by dropping the param", async () => {
    stubBudgetApi({ pending: [netflixPending] });
    const user = userEvent.setup();
    const { router } = renderApp("/budget?month=2026-12&confirm=recurring");

    const sheet = await screen.findByRole("dialog", {
      name: "Recurring to confirm",
    });
    await user.click(within(sheet).getByRole("button", { name: "Close" }));
    await waitFor(() =>
      expect(currentPath(router)).toBe("/budget?month=2026-12"),
    );
  });
});
