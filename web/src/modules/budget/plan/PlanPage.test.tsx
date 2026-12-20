import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { viewerMe } from "@/test/fixtures";
import { every, stubPlanApi, type StoredPlan } from "@/test/planApi";
import { apiError, currentPath, renderApp } from "@/test/renderApp";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 3, 18, 0));
});

afterEach(() => {
  vi.useRealTimers();
});

const plan2027: StoredPlan = {
  "income-paycheck": every(420000),
  "food-groceries": every(35000),
  "transportation-car-insurance": 120000,
};

async function renderPlan(path = "/budget/plan/2027") {
  const result = renderApp(path);
  await screen.findByRole("region", { name: "Totals" });
  return { ...result, user: userEvent.setup() };
}

const section = (name: string) => screen.getByRole("region", { name });
const row = (name: string) => screen.getByRole("group", { name });
const sectionTotal = (name: string) =>
  within(section(name)).getByRole("heading").lastElementChild?.textContent;
const totalsText = () => section("Totals").textContent;
const field = (name: string) =>
  within(row(name)).getByLabelText<HTMLInputElement>(name);

describe("PlanPage", () => {
  it("lists income first, then each expense parent, then yearly items", async () => {
    stubPlanApi({ plans: { 2027: plan2027 } });
    await renderPlan();

    const names = screen
      .getAllByRole("region")
      .map((r) => r.getAttribute("aria-label"));
    expect(names).toEqual([
      "Totals",
      "Income",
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
      "Yearly items",
    ]);
    // Car insurance is planned yearly: under Yearly items, not Transportation.
    expect(
      within(section("Transportation")).queryByText("Car Insurance"),
    ).toBeNull();
    expect(
      within(section("Yearly items")).getByLabelText<HTMLInputElement>(
        "Car Insurance per year",
      ).value,
    ).toBe("1,200.00");
    expect(sectionTotal("Yearly items")).toBe("$1,200/yr");

    expect(field("Groceries").value).toBe("350.00");
    // $0 is an empty field, ready to type into.
    expect(field("Coffee").value).toBe("");
    expect(sectionTotal("Food")).toBe("$350/mo");
    expect(totalsText()).toContain(
      "Planned spending $350/mo · Income $4,200/mo",
    );
  });

  it("opens on this year and switches years", async () => {
    stubPlanApi({ plans: { 2027: plan2027 } });
    const { router, user } = await renderPlan("/budget/plan");

    expect(screen.getByRole("heading", { name: "Plan 2026" })).toBeTruthy();
    await user.click(screen.getByRole("link", { name: "Next year" }));
    expect(currentPath(router)).toBe("/budget/plan/2027");
    expect(
      await screen.findByRole("heading", { name: "Plan 2027" }),
    ).toBeTruthy();
  });

  it("updates totals as you type and saves every_month on blur", async () => {
    const api = stubPlanApi({ plans: { 2027: plan2027 } });
    const { user } = await renderPlan();

    await user.type(field("Restaurants"), "100");
    // Before any save.
    expect(sectionTotal("Food")).toBe("$450/mo");
    expect(totalsText()).toContain("Planned spending $450/mo");
    expect(api.writes).toEqual([]);

    await user.tab();
    await waitFor(() =>
      expect(api.writes).toEqual([
        {
          key: "PUT /budget/plans/2027/categories/food-restaurants",
          body: { every_month: 10000 },
        },
      ]),
    );
    expect(
      await within(row("Restaurants")).findByRole("img", { name: "Saved" }),
    ).toBeTruthy();
    expect(field("Restaurants").value).toBe("100.00");
    expect(sectionTotal("Food")).toBe("$450/mo");
  });

  it("warns when spending is above income, live as you type", async () => {
    stubPlanApi({
      plans: {
        2027: {
          "income-paycheck": every(100000),
          "food-groceries": [
            ...every(90000).slice(0, 9),
            120000,
            120000,
            120000,
          ],
        },
      },
    });
    const { user } = await renderPlan();

    expect(totalsText()).toContain("Spending is above income in 3 months");

    await user.type(field("Other Income"), "300");
    expect(totalsText()).not.toContain("Spending is above income");
  });

  it("varies by month and collapses back to one field when equal", async () => {
    const api = stubPlanApi({ plans: { 2027: plan2027 } });
    const { user } = await renderPlan();
    const groceries = () => row("Groceries");

    await user.click(
      within(groceries()).getByRole("button", { name: "Vary by month" }),
    );
    const dec = () =>
      within(groceries()).getByLabelText<HTMLInputElement>("Dec");
    expect(dec().value).toBe("350.00");

    await user.clear(dec());
    await user.type(dec(), "500");
    expect(sectionTotal("Food")).toBe("avg $362.50/mo");
    await user.tab();
    await waitFor(() =>
      expect(api.writes.at(-1)).toEqual({
        key: "PUT /budget/plans/2027/categories/food-groceries",
        body: { months: [...every(35000).slice(0, 11), 50000] },
      }),
    );

    await user.click(within(groceries()).getByRole("button", { name: "Done" }));
    expect(
      within(groceries()).getByRole("button", { name: "Varies · avg $362.50" }),
    ).toBeTruthy();
    expect(within(groceries()).queryByLabelText("Groceries")).toBeNull();

    // Back to $350 in December: every month equal again.
    await user.click(
      within(groceries()).getByRole("button", { name: "Edit months" }),
    );
    await user.clear(dec());
    await user.type(dec(), "350");
    await user.tab();
    await waitFor(() =>
      expect(api.writes.at(-1)?.body).toEqual({ months: every(35000) }),
    );
    await user.click(within(groceries()).getByRole("button", { name: "Done" }));
    expect(field("Groceries").value).toBe("350.00");
    expect(sectionTotal("Food")).toBe("$350/mo");
  });

  it("keeps the typed value and shows the error when a save fails", async () => {
    stubPlanApi({
      plans: { 2027: plan2027 },
      putError: () => apiError(500, "internal", "internal error"),
    });
    const { user } = await renderPlan();

    await user.type(field("Coffee"), "75");
    await user.tab();

    expect(await within(row("Coffee")).findByRole("alert")).toBeTruthy();
    expect(within(row("Coffee")).getByRole("alert").textContent).toBe(
      "Internal error",
    );
    expect(field("Coffee").value).toBe("75.00");
    expect(sectionTotal("Food")).toBe("$425/mo");
    expect(
      within(row("Coffee")).queryByRole("img", { name: "Saved" }),
    ).toBeNull();
  });

  it("offers Copy only for an empty year, and copies", async () => {
    const api = stubPlanApi({ plans: { 2026: plan2027 } });
    const user = userEvent.setup();
    renderApp("/budget/plan/2027");

    await user.click(
      await screen.findByRole("button", { name: "Copy plan from 2026" }),
    );
    expect(await screen.findByRole("region", { name: "Totals" })).toBeTruthy();
    expect(api.writes).toEqual([
      { key: "POST /budget/plans/2027/copy-from/2026", body: null },
    ]);
    expect(field("Groceries").value).toBe("350.00");
    expect(screen.queryByRole("button", { name: /Copy plan/ })).toBeNull();
  });

  it("starts from scratch, and shows no card without an earlier plan", async () => {
    stubPlanApi({ plans: { 2026: plan2027 } });
    const user = userEvent.setup();
    renderApp("/budget/plan/2027");

    await user.click(
      await screen.findByRole("button", { name: "Start from scratch" }),
    );
    expect(field("Groceries").value).toBe("");

    // 2025 has nothing before it: straight to the empty editor.
    await user.click(screen.getByRole("link", { name: "Previous year" }));
    await user.click(screen.getByRole("link", { name: "Previous year" }));
    await screen.findByRole("heading", { name: "Plan 2025" });
    expect(await screen.findByRole("region", { name: "Totals" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Copy plan/ })).toBeNull();
  });

  it("is read only for a viewer", async () => {
    stubPlanApi({
      me: viewerMe,
      plans: {
        2027: {
          ...plan2027,
          "food-coffee": [...every(5000).slice(0, 11), 10000],
        },
      },
    });
    const { user } = await renderPlan();

    expect(screen.queryAllByRole("textbox")).toEqual([]);
    expect(
      screen.queryByRole("button", { name: /Add subcategory/ }),
    ).toBeNull();
    expect(within(row("Groceries")).getByText("$350")).toBeTruthy();
    expect(within(row("Coffee")).getByText("Varies · avg $54.17")).toBeTruthy();

    await user.click(
      within(row("Coffee")).getByRole("button", { name: "Show months" }),
    );
    expect(within(row("Coffee")).getByText("$100")).toBeTruthy();
  });

  it("shows archived amounts read only, with a way to clear them", async () => {
    const api = stubPlanApi({
      plans: { 2027: { ...plan2027, "food-coffee": every(5000) } },
      archived: ["food-coffee"],
    });
    const { user } = await renderPlan();

    expect(within(row("Coffee")).getByText("Archived")).toBeTruthy();
    expect(within(row("Coffee")).queryByRole("textbox")).toBeNull();

    await user.click(
      within(row("Coffee")).getByRole("button", { name: "Clear amount" }),
    );
    await waitFor(() =>
      expect(api.writes).toEqual([
        {
          key: "PUT /budget/plans/2027/categories/food-coffee",
          body: { every_month: 0 },
        },
      ]),
    );
    // With nothing planned, the archived subcategory leaves the plan.
    await waitFor(() =>
      expect(screen.queryByRole("group", { name: "Coffee" })).toBeNull(),
    );
  });

  it("adds a subcategory from the plan", async () => {
    stubPlanApi({ plans: { 2027: plan2027 } });
    const { user } = await renderPlan();

    await user.click(
      screen.getByRole("button", { name: "Add subcategory to Food" }),
    );
    expect(
      await screen.findByRole("dialog", { name: "Add to Food" }),
    ).toBeTruthy();
  });
});
