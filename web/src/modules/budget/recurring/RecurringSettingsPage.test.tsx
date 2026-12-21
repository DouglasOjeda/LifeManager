import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubBudgetApi } from "@/test/budgetApi";
import { rentRule, viewerMe } from "@/test/fixtures";
import { currentPath, renderApp } from "@/test/renderApp";
import type { RecurringRule } from "./api";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 3, 18, 0));
});

afterEach(() => {
  vi.useRealTimers();
});

const insuranceRule: RecurringRule = {
  ...rentRule,
  id: "rule-insurance",
  name: "Car insurance",
  amount_cents: 60000,
  category: {
    id: "transportation-car-insurance",
    name: "Car Insurance",
    parent_id: "transportation",
    parent_name: "Transportation",
  },
  cadence: "yearly",
  day_of_month: 15,
  month_of_year: 3,
  mode: "confirm",
  next_due_on: "2027-03-15",
};

const pausedRule: RecurringRule = {
  ...rentRule,
  id: "rule-gym",
  name: "Gym",
  amount_cents: 4000,
  day_of_month: 31,
  paused: true,
  paused_at: "2026-11-01T00:00:00Z",
  next_due_on: null,
};

async function renderRecurring(path = "/settings/recurring") {
  const result = renderApp(path);
  await screen.findByRole("heading", { name: "Recurring" });
  return { ...result, user: userEvent.setup() };
}

/** The rule sheet's fields, by label. */
function sheetFields(sheet: HTMLElement) {
  return {
    name: within(sheet).getByLabelText<HTMLInputElement>("Name"),
    amount: within(sheet).getByLabelText<HTMLInputElement>("Amount"),
    account: within(sheet).getByLabelText<HTMLSelectElement>("Account"),
    day: within(sheet).getByLabelText<HTMLSelectElement>("Day"),
    starts: within(sheet).getByLabelText<HTMLInputElement>("Starts"),
  };
}

async function pickCategory(
  user: ReturnType<typeof userEvent.setup>,
  sheet: HTMLElement,
  name: string,
) {
  await user.click(within(sheet).getByRole("button", { name: /^Category/ }));
  const picker = await screen.findByRole("dialog", {
    name: "Choose a category",
  });
  await user.click(await within(picker).findByRole("button", { name }));
}

describe("RecurringSettingsPage", () => {
  it("lists rules with their category, account, schedule, mode and state", async () => {
    stubBudgetApi({ rules: [insuranceRule, pausedRule, rentRule] });
    await renderRecurring();

    const list = await screen.findByRole("list", { name: "Recurring rules" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows.map((r) => r.textContent)).toEqual([
      "Car insuranceConfirmTransportation › Car Insurance · Chase CheckingYearly on Mar 15 · next Mar 15$600.00",
      "GymAutoPausedHousing › Rent/Mortgage · Chase CheckingMonthly on the last day$40.00",
      "RentAutoHousing › Rent/Mortgage · Chase CheckingMonthly on the 1st · next Jan 1$1,500.00",
    ]);
  });

  it("is read only for a viewer", async () => {
    stubBudgetApi({ me: viewerMe, rules: [rentRule] });
    await renderRecurring("/settings/recurring?rule=rule-rent");

    expect(
      await screen.findByText("Monthly on the 1st · next Jan 1"),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Add recurring" })).toBeNull();
    expect(screen.queryByRole("button", { name: /Rent/ })).toBeNull();
    // The link from an entry does not open the sheet either.
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("creates Rent $1,500 monthly on the 1st, Auto, and it shows in the month", async () => {
    const api = stubBudgetApi();
    const { user, router } = await renderRecurring();
    await screen.findByText("Nothing recurring yet");

    await user.click(screen.getByRole("button", { name: "Add recurring" }));
    const sheet = await screen.findByRole("dialog", { name: "New recurring" });
    const f = sheetFields(sheet);
    await user.type(f.name, "Rent");
    await user.type(f.amount, "1500");
    await pickCategory(user, sheet, "Rent/Mortgage");
    expect(
      within(sheet).getByRole("button", { name: /^Category/ }).textContent,
    ).toContain("Housing › Rent/Mortgage");
    await user.selectOptions(f.account, "acc-chase");
    await user.selectOptions(f.day, "1");
    await user.click(within(sheet).getByRole("button", { name: "Auto" }));
    fireEvent.change(f.starts, { target: { value: "2026-12-01" } });
    expect(
      await within(sheet).findByText("Saving adds 1 expense now (Dec 1)."),
    ).toBeTruthy();

    await user.click(
      within(sheet).getByRole("button", { name: "Add recurring" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(api.writes[0]).toEqual({
      key: "POST /budget/recurring",
      body: {
        name: "Rent",
        amount_cents: 150000,
        category_id: "housing-rent-mortgage",
        account_id: "acc-chase",
        cadence: "monthly",
        day_of_month: 1,
        month_of_year: null,
        mode: "auto",
        starts_on: "2026-12-01",
        ends_on: null,
      },
    });
    expect(
      await screen.findByText("Added Rent · next on Fri, Jan 1, 2027"),
    ).toBeTruthy();
    expect(
      await screen.findByText("Monthly on the 1st · next Jan 1"),
    ).toBeTruthy();

    // The month already has it.
    await router.navigate("/budget");
    const housing = await screen.findByRole("link", { name: /Housing/ });
    expect(housing.textContent).toContain("$1,500");
    expect(currentPath(router)).toBe("/budget");
  });

  it("checks the form before saving: a yearly rule needs a month", async () => {
    const api = stubBudgetApi();
    const { user } = await renderRecurring();

    await user.click(
      await screen.findByRole("button", { name: "Add recurring" }),
    );
    const sheet = await screen.findByRole("dialog", { name: "New recurring" });
    await user.click(within(sheet).getByRole("button", { name: "Yearly" }));
    await user.click(
      within(sheet).getByRole("button", { name: "Add recurring" }),
    );

    expect(await within(sheet).findByText("Pick a month")).toBeTruthy();
    expect(within(sheet).getByText("Enter a name")).toBeTruthy();
    expect(within(sheet).getByText("Enter an amount")).toBeTruthy();
    expect(within(sheet).getByText("Pick a category")).toBeTruthy();
    expect(api.writes).toEqual([]);
  });

  it("edits a rule, sending only what changed, and says when the next one is", async () => {
    const api = stubBudgetApi({ rules: [rentRule] });
    const { user } = await renderRecurring();

    await user.click(await screen.findByRole("button", { name: /Rent/ }));
    const sheet = await screen.findByRole("dialog", { name: "Edit recurring" });
    const f = sheetFields(sheet);
    expect(f.amount.value).toBe("1,500.00");
    expect(f.account.value).toBe("acc-chase");
    expect(
      within(sheet).getByText(/Changes apply from the next one on/),
    ).toBeTruthy();

    await user.selectOptions(f.day, "15");
    await user.click(
      within(sheet).getByRole("button", { name: "Save changes" }),
    );

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(api.writes).toEqual([
      { key: "PATCH /budget/recurring/rule-rent", body: { day_of_month: 15 } },
    ]);
    expect(
      await screen.findByText("Saved Rent · next on Tue, Dec 15, 2026"),
    ).toBeTruthy();
  });

  it("pauses and resumes", async () => {
    const api = stubBudgetApi({ rules: [rentRule] });
    const { user } = await renderRecurring();

    await user.click(await screen.findByRole("button", { name: /Rent/ }));
    let sheet = await screen.findByRole("dialog", { name: "Edit recurring" });
    await user.click(within(sheet).getByRole("button", { name: "Pause" }));
    expect(await screen.findByText("Paused Rent")).toBeTruthy();
    expect(await screen.findByText("Paused")).toBeTruthy();

    await user.click(screen.getByRole("button", { name: /Rent/ }));
    sheet = await screen.findByRole("dialog", { name: "Edit recurring" });
    expect(
      within(sheet).getByText("Resuming skips the dates missed while paused."),
    ).toBeTruthy();
    await user.click(within(sheet).getByRole("button", { name: "Resume" }));
    await waitFor(() => expect(screen.queryByText("Paused")).toBeNull());
    expect(api.writes.map((w) => w.key)).toEqual([
      "POST /budget/recurring/rule-rent/pause",
      "POST /budget/recurring/rule-rent/resume",
    ]);
  });

  it("deletes after a confirm that says past expenses stay", async () => {
    const api = stubBudgetApi({ rules: [rentRule] });
    const { user } = await renderRecurring();

    await user.click(await screen.findByRole("button", { name: /Rent/ }));
    const sheet = await screen.findByRole("dialog", { name: "Edit recurring" });
    await user.click(within(sheet).getByRole("button", { name: "Delete" }));
    const confirm = screen.getByRole("alertdialog", { name: "Delete Rent?" });
    expect(confirm.textContent).toContain("Expenses it already added stay.");
    await user.click(within(confirm).getByRole("button", { name: "Delete" }));

    expect(await screen.findByText("Nothing recurring yet")).toBeTruthy();
    expect(api.writes.map((w) => w.key)).toEqual([
      "DELETE /budget/recurring/rule-rent",
    ]);
  });

  it("opens the rule an entry links to, and closing drops the link", async () => {
    stubBudgetApi({ rules: [insuranceRule, rentRule] });
    const { user, router } = await renderRecurring(
      "/settings/recurring?rule=rule-rent",
    );

    const sheet = await screen.findByRole("dialog", { name: "Edit recurring" });
    expect(sheetFields(sheet).name.value).toBe("Rent");
    await user.click(within(sheet).getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(currentPath(router)).toBe("/settings/recurring");
  });
});
