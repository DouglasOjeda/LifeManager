import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import type { Me } from "@/core/auth/api";
import { seededTree, viewerMe } from "@/test/fixtures";
import {
  jsonResponse,
  renderApp,
  stubSession,
  type Handler,
} from "@/test/renderApp";
import type { ParentCategory, Subcategory } from "./api";

/**
 * A small in memory categories API over the seeded tree. It answers like
 * the real one (sorted, archived left out unless asked, 409 on a duplicate
 * active name under one parent) and records every write.
 */
function fakeCategoriesApi(initial: ParentCategory[] = seededTree()) {
  const tree = structuredClone(initial);
  const writes: { key: string; body: unknown }[] = [];
  let nextId = 1;

  const byOrder = <T extends { sort_order: number; name: string }>(
    a: T,
    b: T,
  ) => a.sort_order - b.sort_order || a.name.localeCompare(b.name);
  const list = (includeArchived: boolean) =>
    jsonResponse(200, {
      items: [...tree].sort(byOrder).map((p) => ({
        ...p,
        children: p.children
          .filter((c) => includeArchived || !c.archived)
          .sort(byOrder),
      })),
    });
  const body = (init: RequestInit | undefined) =>
    JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
  const conflict = () =>
    jsonResponse(409, {
      error: {
        code: "conflict",
        message:
          "an active subcategory with this name already exists under this parent",
      },
    });
  const findSub = (id: string) => {
    for (const p of tree) {
      const c = p.children.find((c) => c.id === id);
      if (c) return { parent: p, sub: c };
    }
    return null;
  };
  const taken = (parent: ParentCategory, name: string, exceptId?: string) =>
    parent.children.some(
      (c) =>
        !c.archived &&
        c.id !== exceptId &&
        c.name.toLowerCase() === name.trim().toLowerCase(),
    );
  const flat = (sub: Subcategory, parentId: string) => ({
    ...sub,
    parent_id: parentId,
    slug: null,
  });

  const handlers: Record<string, Handler> = {
    "GET /categories": () => list(false),
    "GET /categories?include_archived=true": () => list(true),
    "POST /categories": (init) => {
      const b = body(init);
      writes.push({ key: "POST /categories", body: b });
      const parent = tree.find((p) => p.id === b.parent_id);
      if (!parent) throw new Error("bad parent");
      if (taken(parent, String(b.name))) return conflict();
      const sub: Subcategory = {
        id: `new-${nextId++}`,
        name: String(b.name),
        kind: parent.kind,
        plan_period: b.plan_period as Subcategory["plan_period"],
        sort_order:
          Math.max(-1, ...parent.children.map((c) => c.sort_order)) + 1,
        archived: false,
      };
      parent.children.push(sub);
      addSubHandlers(sub.id);
      return jsonResponse(201, flat(sub, parent.id));
    },
  };

  function addSubHandlers(id: string) {
    handlers[`PATCH /categories/${id}`] = (init) => {
      const b = body(init);
      writes.push({ key: `PATCH /categories/${id}`, body: b });
      const found = findSub(id);
      if (!found) throw new Error("no such sub");
      let { parent } = found;
      const { sub } = found;
      if (typeof b.parent_id === "string") {
        const target = tree.find((p) => p.id === b.parent_id);
        if (!target) throw new Error("bad parent");
        if (taken(target, String(b.name ?? sub.name), id)) return conflict();
        parent.children = parent.children.filter((c) => c.id !== id);
        target.children.push(sub);
        parent = target;
      } else if (typeof b.name === "string" && taken(parent, b.name, id)) {
        return conflict();
      }
      if (typeof b.name === "string") sub.name = b.name;
      if (typeof b.plan_period === "string") {
        sub.plan_period = b.plan_period as Subcategory["plan_period"];
      }
      if (typeof b.sort_order === "number") sub.sort_order = b.sort_order;
      return jsonResponse(200, flat(sub, parent.id));
    };
    for (const action of ["archive", "unarchive"] as const) {
      handlers[`POST /categories/${id}/${action}`] = () => {
        writes.push({ key: `POST /categories/${id}/${action}`, body: null });
        const found = findSub(id);
        if (!found) throw new Error("no such sub");
        found.sub.archived = action === "archive";
        return jsonResponse(200, flat(found.sub, found.parent.id));
      };
    }
  }

  for (const parent of tree) {
    // Parents: rename only. No archive handler exists, so a request to
    // archive one fails the test.
    handlers[`PATCH /categories/${parent.id}`] = (init) => {
      const b = body(init);
      writes.push({ key: `PATCH /categories/${parent.id}`, body: b });
      if (typeof b.name === "string") parent.name = b.name;
      return jsonResponse(200, {
        ...parent,
        parent_id: null,
        plan_period: null,
        archived: false,
      });
    };
    for (const c of parent.children) addSubHandlers(c.id);
  }

  return { handlers, writes };
}

async function renderCategories(
  options: { tree?: ParentCategory[]; me?: Me } = {},
) {
  const api = fakeCategoriesApi(options.tree);
  stubSession({ loggedIn: true, me: options.me, extra: api.handlers });
  renderApp("/settings/categories");
  await screen.findByRole("region", { name: "Food" });
  return { api, user: userEvent.setup() };
}

const section = (name: string) => screen.getByRole("region", { name });
const childNames = (parent: string) =>
  within(section(parent))
    .getAllByRole("listitem")
    .map((li) => li.querySelector("span")?.textContent);

describe("CategoriesSettingsPage", () => {
  it("shows the 11 seeded parents with their subcategories", async () => {
    await renderCategories();

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
      "Categories",
    );
    const parents = screen
      .getAllByRole("heading", { level: 2 })
      .map((h) => h.textContent?.replace(/Rename$/, ""));
    expect(parents).toEqual([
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
      "Income",
    ]);
    expect(childNames("Food")).toEqual(["Groceries", "Restaurants", "Coffee"]);
    const car = within(section("Transportation")).getByRole("button", {
      name: /^Car Insurance/,
    });
    expect(within(car).getByText("Yearly")).toBeTruthy();
  });

  it("offers no way to archive or delete a parent", async () => {
    const { user } = await renderCategories();

    expect(screen.queryByRole("button", { name: /delete/i })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Rename Food" }));
    const sheet = screen.getByRole("dialog", { name: "Rename category" });
    expect(
      within(sheet)
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["", "Save"]);
    expect(within(sheet).queryByText(/archive|delete/i)).toBeNull();
  });

  it("renames a parent", async () => {
    const { api, user } = await renderCategories();

    await user.click(screen.getByRole("button", { name: "Rename Food" }));
    const name = within(screen.getByRole("dialog")).getByLabelText("Name");
    await user.clear(name);
    await user.type(name, "Food & Drink");
    await user.click(screen.getByRole("button", { name: "Save" }));

    expect(
      await screen.findByRole("region", { name: "Food & Drink" }),
    ).toBeTruthy();
    expect(api.writes).toEqual([
      { key: "PATCH /categories/food", body: { name: "Food & Drink" } },
    ]);
  });

  it("adds a subcategory at the end of its parent", async () => {
    const { api, user } = await renderCategories();

    await user.click(
      screen.getByRole("button", { name: "Add subcategory to Food" }),
    );
    const sheet = screen.getByRole("dialog", { name: "Add to Food" });
    // No parent picker when adding: it goes under the section it came from.
    expect(within(sheet).queryByLabelText("Category")).toBeNull();
    await user.type(within(sheet).getByLabelText("Name"), "Costco");
    await user.click(
      within(sheet).getByRole("button", { name: "Add subcategory" }),
    );

    await waitFor(() =>
      expect(childNames("Food")).toEqual([
        "Groceries",
        "Restaurants",
        "Coffee",
        "Costco",
      ]),
    );
    expect(api.writes).toEqual([
      {
        key: "POST /categories",
        body: { name: "Costco", parent_id: "food", plan_period: "monthly" },
      },
    ]);
  });

  it("adds a yearly subcategory", async () => {
    const { api, user } = await renderCategories();

    await user.click(
      screen.getByRole("button", { name: "Add subcategory to Personal" }),
    );
    const sheet = screen.getByRole("dialog");
    await user.type(within(sheet).getByLabelText("Name"), "Costco Membership");
    await user.click(
      within(sheet).getByRole("switch", { name: "Plan this yearly" }),
    );
    await user.click(
      within(sheet).getByRole("button", { name: "Add subcategory" }),
    );

    const row = await screen.findByRole("button", {
      name: /^Costco Membership/,
    });
    expect(within(row).getByText("Yearly")).toBeTruthy();
    expect(api.writes[0]?.body).toMatchObject({ plan_period: "yearly" });
  });

  it("shows a duplicate name under the name field", async () => {
    const { user } = await renderCategories();

    await user.click(
      screen.getByRole("button", { name: "Add subcategory to Food" }),
    );
    const sheet = screen.getByRole("dialog");
    await user.type(within(sheet).getByLabelText("Name"), "groceries");
    await user.click(
      within(sheet).getByRole("button", { name: "Add subcategory" }),
    );

    expect(
      await within(sheet).findByText(
        "An active subcategory with this name already exists under this parent",
      ),
    ).toBeTruthy();
  });

  it("renames a subcategory, sending only the name", async () => {
    const { api, user } = await renderCategories();

    await user.click(screen.getByRole("button", { name: "Coffee" }));
    const sheet = screen.getByRole("dialog", { name: "Edit subcategory" });
    const name = within(sheet).getByLabelText("Name");
    await user.clear(name);
    await user.type(name, "Coffee Shops");
    await user.click(within(sheet).getByRole("button", { name: "Save" }));

    expect(
      await screen.findByRole("button", { name: "Coffee Shops" }),
    ).toBeTruthy();
    expect(api.writes).toEqual([
      { key: "PATCH /categories/food-coffee", body: { name: "Coffee Shops" } },
    ]);
  });

  it("moves a subcategory to another parent of the same kind", async () => {
    const { api, user } = await renderCategories();

    await user.click(screen.getByRole("button", { name: "Coffee" }));
    const sheet = screen.getByRole("dialog");
    const parent = within(sheet).getByLabelText<HTMLSelectElement>("Category");
    expect(parent.value).toBe("food");
    // Only expense parents: Income is a different kind.
    expect([...parent.options].map((o) => o.textContent)).toEqual([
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
    await user.selectOptions(parent, "entertainment");
    await user.click(within(sheet).getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(childNames("Food")).toEqual(["Groceries", "Restaurants"]),
    );
    // At the end of its new parent, like a new subcategory.
    expect(childNames("Entertainment")).toEqual([
      "Going Out",
      "Hobbies",
      "Travel",
      "Coffee",
    ]);
    expect(api.writes).toEqual([
      {
        key: "PATCH /categories/food-coffee",
        body: { parent_id: "entertainment", sort_order: 3 },
      },
    ]);
  });

  it("only offers Income as a parent for an income subcategory", async () => {
    const { user } = await renderCategories();

    await user.click(screen.getByRole("button", { name: "Paycheck" }));
    const parent = within(
      screen.getByRole("dialog"),
    ).getByLabelText<HTMLSelectElement>("Category");
    expect([...parent.options].map((o) => o.textContent)).toEqual(["Income"]);
  });

  it("toggles yearly planning", async () => {
    const { api, user } = await renderCategories();

    await user.click(screen.getByRole("button", { name: /^Car Insurance/ }));
    const sheet = screen.getByRole("dialog");
    const yearly = within(sheet).getByRole("switch", {
      name: "Plan this yearly",
    });
    expect(yearly.getAttribute("aria-checked")).toBe("true");
    await user.click(yearly);
    await user.click(within(sheet).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const row = screen.getByRole("button", { name: /^Car Insurance/ });
    expect(within(row).queryByText("Yearly")).toBeNull();
    expect(api.writes).toEqual([
      {
        key: "PATCH /categories/transportation-car-insurance",
        body: { plan_period: "monthly" },
      },
    ]);
  });

  it("archives a subcategory after a confirm, and shows it with Show archived", async () => {
    const { api, user } = await renderCategories();

    await user.click(screen.getByRole("button", { name: "Coffee" }));
    await user.click(
      screen.getByRole("button", { name: "Archive subcategory" }),
    );
    await user.click(
      within(
        screen.getByRole("alertdialog", { name: "Archive Coffee?" }),
      ).getByRole("button", { name: "Archive" }),
    );

    expect(await screen.findByText("Archived Coffee")).toBeTruthy();
    await waitFor(() =>
      expect(childNames("Food")).toEqual(["Groceries", "Restaurants"]),
    );

    await user.click(screen.getByRole("switch", { name: "Show archived" }));
    const row = await screen.findByRole("button", { name: /^Coffee/ });
    expect(within(row).getByText("Archived")).toBeTruthy();

    await user.click(row);
    await user.click(
      screen.getByRole("button", { name: "Unarchive subcategory" }),
    );
    await waitFor(() => expect(within(row).queryByText("Archived")).toBeNull());
    expect(api.writes.map((w) => w.key)).toEqual([
      "POST /categories/food-coffee/archive",
      "POST /categories/food-coffee/unarchive",
    ]);
  });

  it("reorders with the up and down buttons", async () => {
    const { api, user } = await renderCategories();

    const food = section("Food");
    expect(
      (
        within(food).getByRole("button", {
          name: "Move Groceries up",
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
    expect(
      (
        within(food).getByRole("button", {
          name: "Move Coffee down",
        }) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    await user.click(
      within(food).getByRole("button", { name: "Move Coffee up" }),
    );

    await waitFor(() =>
      expect(childNames("Food")).toEqual([
        "Groceries",
        "Coffee",
        "Restaurants",
      ]),
    );
    expect(api.writes).toEqual([
      { key: "PATCH /categories/food-coffee", body: { sort_order: 1 } },
      { key: "PATCH /categories/food-restaurants", body: { sort_order: 2 } },
    ]);
  });

  it("shows a viewer the tree with no write controls", async () => {
    await renderCategories({ me: viewerMe });

    expect(screen.getByText("Groceries")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Rename/ })).toBeNull();
    expect(
      screen.queryByRole("button", { name: /Add subcategory/ }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: /Move/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "Groceries" })).toBeNull();
  });
});
