import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubBudgetApi } from "@/test/budgetApi";
import { groceriesTx, seededTree } from "@/test/fixtures";
import type { StubPlan } from "@/test/monthApi";
import { currentPath, renderApp } from "@/test/renderApp";
import type { Transaction } from "../transactions/api";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 3, 18, 0));
});

afterEach(() => {
  vi.useRealTimers();
});

/** An entry in a seeded subcategory, signed like the server does. */
function entry(
  id: string,
  categoryId: string,
  occurred_on: string,
  display: number,
  extra: Partial<Transaction> = {},
): Transaction {
  const parent = seededTree().find((p) =>
    p.children.some((c) => c.id === categoryId),
  );
  const child = parent?.children.find((c) => c.id === categoryId);
  if (!parent || !child) throw new Error(`no category ${categoryId}`);
  const positive = child.kind === "income" || extra.is_refund === true;
  return {
    ...groceriesTx,
    description: "",
    original_cents: null,
    discount_cents: null,
    account: { id: "acc-cash", name: "Cash", type: "cash" },
    ...extra,
    id,
    occurred_on,
    kind: child.kind,
    display_cents: display,
    amount_cents: positive ? display : -display,
    category: {
      id: child.id,
      name: child.name,
      parent_id: parent.id,
      parent_name: parent.name,
    },
    created_at: `${occurred_on}T12:00:00Z`,
  };
}

const plan: StubPlan = {
  years: [2026],
  monthly: {
    "food-groceries": 35000,
    "food-restaurants": 10000,
    "food-coffee": 5000,
    "transportation-gas": 15000,
    "housing-rent-mortgage": 150000,
    "income-paycheck": 420000,
  },
  yearly: { "transportation-car-insurance": 120000 },
};

// December: groceries $45.12 (with a discount) less a $10 refund, coffee,
// rent, the car insurance (a yearly item) and the paycheck. November: gas.
const transactions: Transaction[] = [
  groceriesTx,
  entry("tx-coffee", "food-coffee", "2026-12-02", 500),
  entry("tx-refund", "food-groceries", "2026-12-01", 1000, {
    is_refund: true,
    description: "Returned eggs",
  }),
  entry("tx-rent", "housing-rent-mortgage", "2026-12-01", 150000),
  entry("tx-car", "transportation-car-insurance", "2026-12-01", 60000),
  entry("tx-pay", "income-paycheck", "2026-12-01", 420000),
  entry("tx-gas", "transportation-gas", "2026-11-15", 4000),
];

function setup(
  path: string,
  options: Parameters<typeof stubBudgetApi>[0] = {},
) {
  const api = stubBudgetApi({ transactions, plan, ...options });
  const result = renderApp(path);
  return { ...result, api, user: userEvent.setup() };
}

const summary = () => screen.getByRole("region", { name: "Summary" });
const categories = () => screen.getByRole("region", { name: "Categories" });

/** Visible parent names in the month's category list. */
function parentNames(): string[] {
  return within(categories())
    .getAllByRole("link")
    .map((a) => a.querySelector(".truncate")?.textContent ?? "");
}

describe("MonthPage", () => {
  it("opens on this month with the plan and actuals", async () => {
    const { router } = setup("/");

    await screen.findByRole("region", { name: "Summary" });
    expect(currentPath(router)).toBe("/budget");
    expect(
      screen.getByRole("heading", { name: "December 2026", level: 2 }),
    ).toBeTruthy();

    // Spent leaves out the $600 car insurance: 35.12 + 5 + 1,500.
    const text = summary().textContent;
    expect(text).toContain("Spent$1,540.12 of $2,150");
    expect(text).toContain("72%");
    expect(text).toContain("Income$4,200 of $4,200");
    expect(text).toContain("$609.88 left this month");
    expect(text).not.toContain("Plan spends");

    const discounts = within(summary()).getByRole("link", {
      name: /Discounts saved this month/,
    });
    expect(discounts.textContent).toContain("$6.88");
    expect(discounts.getAttribute("href")).toBe(
      "/budget/discounts?month=2026-12",
    );

    // Housing, Food and Transportation have a plan or spending.
    expect(parentNames()).toEqual(["Housing", "Food", "Transportation"]);
    expect(within(categories()).getByText("$40.12").textContent).toBe("$40.12");
  });

  it("shows empty parents behind Show all categories", async () => {
    const { user } = setup("/budget?month=2026-12");

    const showAll = await screen.findByRole("button", {
      name: "Show all categories",
    });
    await user.click(showAll);
    expect(parentNames()).toEqual([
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
    await user.click(
      screen.getByRole("button", { name: "Hide empty categories" }),
    );
    expect(parentNames()).toHaveLength(3);
  });

  it("lists yearly items apart, used of the year", async () => {
    setup("/budget?month=2026-12");

    const card = await screen.findByRole("region", { name: "Yearly items" });
    const row = await within(card).findByRole("link", {
      name: /Car Insurance/,
    });
    expect(row.textContent).toContain("$600 / $1,200 this year");
    expect(row.textContent).toContain("Transportation · $600 this month");
    await waitFor(() =>
      expect(row.getAttribute("href")).toBe(
        "/budget/c/transportation/transportation-car-insurance?month=2026-12",
      ),
    );
    // Transportation counts gas only: $0 of $150, not over.
    const transport = within(categories()).getByRole("link", {
      name: /Transportation/,
    });
    expect(transport.textContent).toContain("$0 / $150");
    expect(transport.querySelector("[data-over]")).toBeNull();
  });

  it("marks a parent over plan in red", async () => {
    setup("/budget?month=2026-12", {
      transactions: [
        ...transactions,
        entry("tx-big", "food-restaurants", "2026-12-02", 60000),
      ],
    });

    await screen.findByRole("region", { name: "Summary" });
    const food = within(categories()).getByRole("link", { name: /Food/ });
    expect(food.querySelector("[data-over]")).toBeTruthy();
    const housing = within(categories()).getByRole("link", {
      name: /Housing/,
    });
    expect(housing.querySelector("[data-over]")).toBeNull();
  });

  it("changes months with the arrows, and the month name comes back", async () => {
    const { router, user } = setup("/budget");

    await user.click(
      await screen.findByRole("link", { name: "Previous month" }),
    );
    expect(currentPath(router)).toBe("/budget?month=2026-11");
    expect(await screen.findByText("Finished $2,110 under plan")).toBeTruthy();
    expect(screen.getByText("Consider moving it to savings")).toBeTruthy();

    await user.click(screen.getByRole("link", { name: /November 2026/ }));
    expect(currentPath(router)).toBe("/budget?month=2026-12");
    await screen.findByText("$609.88 left this month");

    await user.click(screen.getByRole("link", { name: "Next month" }));
    expect(currentPath(router)).toBe("/budget?month=2027-01");

    // The back button retraces the months.
    await router.navigate(-1);
    expect(currentPath(router)).toBe("/budget?month=2026-12");
    await router.navigate(-1);
    expect(currentPath(router)).toBe("/budget?month=2026-11");
  });

  it("words a past month over plan with the hint to cover it", async () => {
    setup("/budget?month=2026-11", {
      transactions: [
        entry("tx-gas", "transportation-gas", "2026-11-15", 225000),
      ],
    });

    expect(await screen.findByText("Finished $100 over plan")).toBeTruthy();
    expect(screen.getByText("Consider covering it from savings")).toBeTruthy();
  });

  it("words a future month as its plan", async () => {
    const { user } = setup("/budget?month=2026-12", {
      plan: { ...plan, years: [2026, 2027] },
    });

    await user.click(await screen.findByRole("link", { name: "Next month" }));
    expect(
      await screen.findByText("Planned: $2,150 spending, $4,200 income"),
    ).toBeTruthy();
  });

  it("changes months with a sideways swipe, not a vertical one", async () => {
    const { router } = setup("/budget?month=2026-12");

    const swipe = async (from: [number, number], to: [number, number]) => {
      // A new month mounts a new summary: find the one on screen now.
      const surface = await screen.findByRole("region", { name: "Summary" });
      const base = { pointerId: 1, isPrimary: true, pointerType: "touch" };
      fireEvent.pointerDown(surface, {
        ...base,
        clientX: from[0],
        clientY: from[1],
      });
      fireEvent.pointerUp(surface, {
        ...base,
        clientX: to[0],
        clientY: to[1],
      });
    };

    await swipe([300, 200], [280, 500]); // a scroll
    expect(currentPath(router)).toBe("/budget?month=2026-12");

    await swipe([300, 200], [100, 220]); // left: next month
    await waitFor(() =>
      expect(currentPath(router)).toBe("/budget?month=2027-01"),
    );

    await swipe([50, 200], [300, 190]); // right: back
    await waitFor(() =>
      expect(currentPath(router)).toBe("/budget?month=2026-12"),
    );
  });

  it("warns in amber when the plan spends more than planned income", async () => {
    setup("/budget?month=2026-12", {
      plan: {
        ...plan,
        monthly: { ...plan.monthly, "income-paycheck": 100000 },
      },
    });

    // 2,150 + 1,200 / 12 - 1,000.
    expect(
      await screen.findByText("Plan spends $1,250 more than planned income."),
    ).toBeTruthy();
  });

  it("offers to set up a plan and shows actuals only when the year has none", async () => {
    setup("/budget?month=2026-12", { plan: undefined });

    const setUp = await screen.findByRole("link", {
      name: /Set up your 2026 plan/,
    });
    expect(setUp.getAttribute("href")).toBe("/budget/plan/2026");
    const text = summary().textContent;
    expect(text).toContain("Spent$1,540.12");
    expect(text).not.toContain(" of ");
    expect(text).not.toContain("left this month");
    // Spending with no plan is not over: no red bars.
    expect(categories().querySelector("[data-over]")).toBeNull();
  });

  it("links to the plan and the year view for the month's year", async () => {
    setup("/budget?month=2026-12");

    const nav = await screen.findByRole("navigation", { name: "Budget pages" });
    expect(
      within(nav).getByRole("link", { name: "Plan" }).getAttribute("href"),
    ).toBe("/budget/plan/2026");
    expect(
      within(nav).getByRole("link", { name: "Year view" }).getAttribute("href"),
    ).toBe("/budget/year/2026");
  });

  it("says when the month in the URL is not one it can show", async () => {
    setup("/budget?month=1999-12");

    expect(
      await screen.findByText("That is not a month we can show"),
    ).toBeTruthy();
  });
});

describe("drill down", () => {
  it("goes month, parent, subcategory, entry, and an edit updates every screen", async () => {
    const { router, user } = setup("/budget?month=2026-12");

    await user.click(
      await within(
        await screen.findByRole("region", { name: "Categories" }),
      ).findByRole("link", { name: /Food/ }),
    );
    expect(currentPath(router)).toBe("/budget/c/food?month=2026-12");

    // Parent: total, subcategories with counts, and all of Food.
    await screen.findByRole("heading", { name: /Food/ });
    expect(screen.getByText("$40.12").closest("p")?.textContent).toBe(
      "$40.12 of $500",
    );
    const subs = screen.getByRole("region", { name: "Subcategories" });
    const groceries = within(subs).getByRole("link", { name: /Groceries/ });
    expect(groceries.textContent).toContain("2 expenses");
    expect(groceries.textContent).toContain("$35.12 / $350");
    expect(
      within(subs).getByRole("link", { name: /Coffee/ }).textContent,
    ).toContain("1 expense$5 / $50");
    expect(
      within(subs)
        .getByRole("link", { name: /All Food expenses \(3\)/ })
        .getAttribute("href"),
    ).toBe("/budget/c/food/all?month=2026-12");

    // Subcategory list: total, grouped by day, refunds marked.
    await user.click(groceries);
    expect(currentPath(router)).toBe(
      "/budget/c/food/food-groceries?month=2026-12",
    );
    expect(
      await screen.findByRole("heading", { name: "Groceries" }),
    ).toBeTruthy();
    await screen.findByRole("region", { name: "Today" });
    expect(screen.getByText("Total").parentElement?.textContent).toBe(
      "Total$35.12",
    );
    const today = screen.getByRole("region", { name: "Today" });
    const heb = within(today).getByRole("link", { name: /HEB weekly shop/ });
    expect(heb.textContent).toContain("Amex");
    expect(heb.textContent).toContain("$45.12");
    const refund = within(
      screen.getByRole("region", { name: "Tue, Dec 1" }),
    ).getByRole("link", { name: /Returned eggs/ });
    expect(refund.textContent).toContain("-$10.00");
    expect(refund.textContent).toContain("Refund");

    // Entry, then edit its amount.
    await user.click(heb);
    expect(currentPath(router)).toBe("/budget/expenses/tx-1");
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    const sheet = await screen.findByRole("dialog", { name: "Edit expense" });
    const amount = within(sheet).getByLabelText("Amount");
    await user.clear(amount);
    await user.type(amount, "50");
    await user.click(
      within(sheet).getByRole("button", { name: "Save changes" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    // Back goes where the entry was opened from, with new numbers.
    await user.click(screen.getByRole("link", { name: "Back" }));
    expect(currentPath(router)).toBe(
      "/budget/c/food/food-groceries?month=2026-12",
    );
    await waitFor(() =>
      expect(screen.getByText("Total").parentElement?.textContent).toBe(
        "Total$40",
      ),
    );

    await user.click(screen.getByRole("link", { name: "Food" }));
    await waitFor(() =>
      expect(
        within(screen.getByRole("region", { name: "Subcategories" })).getByRole(
          "link",
          { name: /Groceries/ },
        ).textContent,
      ).toContain("$40 / $350"),
    );

    await user.click(screen.getByRole("link", { name: "December 2026" }));
    await waitFor(() =>
      expect(summary().textContent).toContain("Spent$1,545 of $2,150"),
    );
  });

  it("lists all of a parent's entries, naming the subcategory", async () => {
    setup("/budget/c/food/all?month=2026-12");

    expect(
      await screen.findByRole("heading", { name: "All Food expenses" }),
    ).toBeTruthy();
    const heb = await screen.findByRole("link", { name: /HEB weekly shop/ });
    expect(heb.textContent).toContain("Groceries · Amex");
    // No description: the subcategory is the title, not repeated.
    const coffee = screen.getByRole("link", { name: /Coffee/ });
    expect(coffee.textContent).toContain("CoffeeCash");
    expect(screen.getByText("Total").parentElement?.textContent).toBe(
      "Total$40.12",
    );
  });

  it("leaves yearly items out of a parent's list, as from its total", async () => {
    // December's only Transportation entry is the yearly car insurance.
    setup("/budget/c/transportation/all?month=2026-12");

    expect(
      await screen.findByRole("heading", {
        name: "All Transportation expenses",
      }),
    ).toBeTruthy();
    expect(
      await screen.findByText("Nothing logged here this month"),
    ).toBeTruthy();
    expect(screen.queryByRole("link", { name: /Car Insurance/ })).toBeNull();
  });

  it("lists the month's discounted entries from Discounts saved", async () => {
    const { router, user } = setup("/budget?month=2026-12");

    await user.click(
      await screen.findByRole("link", { name: /Discounts saved this month/ }),
    );
    expect(currentPath(router)).toBe("/budget/discounts?month=2026-12");
    expect(
      await screen.findByRole("heading", { name: "Discounts saved", level: 2 }),
    ).toBeTruthy();
    await screen.findByRole("link", { name: /HEB weekly shop/ });
    expect(screen.getByText("Saved").parentElement?.textContent).toBe(
      "Saved$6.88",
    );
    expect(screen.queryByRole("link", { name: /Coffee/ })).toBeNull();
  });

  it("loads more entries at the end of a long list", async () => {
    const { user } = setup("/budget/c/food/food-groceries?month=2026-12", {
      pageSize: 1,
    });

    await screen.findByRole("link", { name: /HEB weekly shop/ });
    expect(screen.queryByRole("link", { name: /Returned eggs/ })).toBeNull();
    // The total is for the whole list, not the page.
    expect(screen.getByText("Total").parentElement?.textContent).toBe(
      "Total$35.12",
    );
    await user.click(screen.getByRole("button", { name: "Load more" }));
    expect(
      await screen.findByRole("link", { name: /Returned eggs/ }),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
  });

  it("says when a parent is not a spending category", async () => {
    setup("/budget/c/income?month=2026-12");

    expect(await screen.findByText("Category not found")).toBeTruthy();
  });
});

describe("income", () => {
  it("opens the month's income from the Income line, and an entry can be edited", async () => {
    const { router, user } = setup("/budget?month=2026-12");

    await user.click(
      await within(
        await screen.findByRole("region", { name: "Summary" }),
      ).findByRole("link", { name: /Income/ }),
    );
    expect(currentPath(router)).toBe("/budget/income?month=2026-12");
    expect(
      await screen.findByRole("heading", { name: "Income", level: 2 }),
    ).toBeTruthy();
    const pay = await screen.findByRole("link", { name: /Paycheck/ });
    expect(pay.textContent).toContain("+$4,200.00");
    // Only income: no expenses in the list.
    expect(screen.queryByRole("link", { name: /HEB weekly shop/ })).toBeNull();
    expect(screen.getByText("Total").parentElement?.textContent).toBe(
      "Total$4,200",
    );

    await user.click(pay);
    expect(currentPath(router)).toBe("/budget/expenses/tx-pay");
    await user.click(await screen.findByRole("button", { name: "Edit" }));
    const sheet = await screen.findByRole("dialog", { name: "Edit income" });
    const amount = within(sheet).getByLabelText("Amount");
    await user.clear(amount);
    await user.type(amount, "4300");
    await user.click(
      within(sheet).getByRole("button", { name: "Save changes" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    await user.click(screen.getByRole("link", { name: "Back" }));
    expect(currentPath(router)).toBe("/budget/income?month=2026-12");
    await waitFor(() =>
      expect(screen.getByText("Total").parentElement?.textContent).toBe(
        "Total$4,300",
      ),
    );
    await user.click(screen.getByRole("link", { name: "December 2026" }));
    await waitFor(() =>
      expect(summary().textContent).toContain("Income$4,300 of $4,200"),
    );
  });

  it("deletes an income entry and goes to the income list", async () => {
    const { router, user } = setup("/budget/expenses/tx-pay");

    await user.click(await screen.findByRole("button", { name: "Delete" }));
    await user.click(
      within(screen.getByRole("alertdialog")).getByRole("button", {
        name: "Delete",
      }),
    );
    await waitFor(() =>
      expect(currentPath(router)).toBe("/budget/income?month=2026-12"),
    );
    expect(await screen.findByText("No income logged this month")).toBeTruthy();
  });

  it("starts quick add on Income from the income list", async () => {
    const { user } = setup("/budget/income?month=2026-12");

    await screen.findByRole("link", { name: /Paycheck/ });
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    const sheet = await screen.findByRole("dialog", { name: "Add income" });
    expect(
      within(sheet)
        .getByRole("button", { name: "Income" })
        .getAttribute("aria-pressed"),
    ).toBe("true");
  });
});

describe("quick add from the drill down", () => {
  it("preselects the subcategory of the list it is opened from", async () => {
    const { user } = setup("/budget/c/food/food-coffee?month=2026-12");

    await screen.findByRole("heading", { name: "Coffee" });
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    const sheet = await screen.findByRole("dialog", { name: "Add expense" });
    expect(
      within(sheet)
        .getByRole("button", { name: "Coffee" })
        .getAttribute("aria-pressed"),
    ).toBe("true");
  });

  it("opens More… at the parent from a parent screen, with nothing preselected", async () => {
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView");
    const { user } = setup("/budget/c/health?month=2026-12");

    await screen.findByRole("heading", { name: /Health/ });
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    const sheet = await screen.findByRole("dialog", { name: "Add expense" });
    expect(
      within(sheet)
        .queryAllByRole("button", { pressed: true })
        .map((b) => b.textContent),
    ).toEqual(["Expense"]);

    await user.click(within(sheet).getByRole("button", { name: "More…" }));
    const picker = await screen.findByRole("dialog", {
      name: "Choose a category",
    });
    const health = await within(picker).findByRole("region", {
      name: "Health",
    });
    await waitFor(() => expect(scroll).toHaveBeenCalled());
    expect(scroll.mock.contexts.at(-1)).toBe(health);
    scroll.mockRestore();
  });

  it("preselects nothing on the month screen", async () => {
    const { user } = setup("/budget?month=2026-12");

    await screen.findByRole("region", { name: "Summary" });
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    const sheet = await screen.findByRole("dialog", { name: "Add expense" });
    expect(
      within(sheet).queryAllByRole("button", { pressed: true }),
    ).toHaveLength(1);
  });
});
