import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { cashAccount, viewerMe } from "@/test/fixtures";
import {
  jsonResponse,
  renderApp,
  stubSession,
  type Handler,
} from "@/test/renderApp";
import type { Me } from "@/core/auth/api";
import type { Account } from "./api";

/**
 * A small in memory accounts API: it keeps the list, answers like the real
 * one (sorted, archived left out unless asked, 409 on a duplicate active
 * name), and records every write.
 */
function fakeAccountsApi(initial: Account[] = [cashAccount]) {
  let accounts = [...initial];
  let nextId = 1;
  const writes: { key: string; body: unknown }[] = [];

  const list = (includeArchived: boolean) =>
    jsonResponse(200, {
      items: accounts
        .filter((a) => includeArchived || !a.archived)
        .sort(
          (a, b) => a.sort_order - b.sort_order || a.name.localeCompare(b.name),
        ),
    });
  const nameTaken = (name: string, exceptId?: string) =>
    accounts.some(
      (a) =>
        !a.archived &&
        a.id !== exceptId &&
        a.name.toLowerCase() === name.trim().toLowerCase(),
    );
  const conflict = () =>
    jsonResponse(409, {
      error: {
        code: "conflict",
        message: "an active account with this name already exists",
      },
    });
  const body = (init: RequestInit | undefined) =>
    JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;

  const handlers: Record<string, Handler> = {
    "GET /accounts": () => list(false),
    "GET /accounts?include_archived=true": () => list(true),
    "POST /accounts": (init) => {
      const b = body(init);
      writes.push({ key: "POST /accounts", body: b });
      if (nameTaken(String(b.name))) return conflict();
      const account: Account = {
        id: `new-${nextId++}`,
        name: String(b.name),
        type: b.type as Account["type"],
        last4: (b.last4 as string | null) || null,
        sort_order: 0,
        archived: false,
      };
      accounts.push(account);
      handlers[`PATCH /accounts/${account.id}`] = patch(account.id);
      handlers[`POST /accounts/${account.id}/archive`] = setArchived(
        account.id,
        true,
      );
      handlers[`POST /accounts/${account.id}/unarchive`] = setArchived(
        account.id,
        false,
      );
      return jsonResponse(201, account);
    },
  };

  function patch(id: string): Handler {
    return (init) => {
      const b = body(init);
      writes.push({ key: `PATCH /accounts/${id}`, body: b });
      if (typeof b.name === "string" && nameTaken(b.name, id))
        return conflict();
      accounts = accounts.map((a) =>
        a.id === id
          ? ({
              ...a,
              ...b,
              last4:
                b.last4 === undefined
                  ? a.last4
                  : (b.last4 as string | null) || null,
            } as Account)
          : a,
      );
      return jsonResponse(
        200,
        accounts.find((a) => a.id === id),
      );
    };
  }
  function setArchived(id: string, archived: boolean): Handler {
    return () => {
      const key = `POST /accounts/${id}/${archived ? "archive" : "unarchive"}`;
      writes.push({ key, body: null });
      accounts = accounts.map((a) => (a.id === id ? { ...a, archived } : a));
      return jsonResponse(
        200,
        accounts.find((a) => a.id === id),
      );
    };
  }
  for (const a of initial) {
    handlers[`PATCH /accounts/${a.id}`] = patch(a.id);
    handlers[`POST /accounts/${a.id}/archive`] = setArchived(a.id, true);
    handlers[`POST /accounts/${a.id}/unarchive`] = setArchived(a.id, false);
  }

  return { handlers, writes, current: () => accounts };
}

async function renderAccounts(options: { accounts?: Account[]; me?: Me } = {}) {
  const api = fakeAccountsApi(options.accounts);
  stubSession({ loggedIn: true, me: options.me, extra: api.handlers });
  renderApp("/settings/accounts");
  await screen.findByRole("region", { name: "Cash" });
  return { api, user: userEvent.setup() };
}

const amex: Account = {
  id: "acc-amex",
  name: "Amex",
  type: "credit_card",
  last4: "1005",
  sort_order: 0,
  archived: false,
};
const oldCard: Account = {
  id: "acc-old",
  name: "Old Visa",
  type: "credit_card",
  last4: null,
  sort_order: 0,
  archived: true,
};

describe("AccountsSettingsPage", () => {
  it("shows the seeded Cash account under its type", async () => {
    await renderAccounts();

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
      "Accounts",
    );
    const cash = screen.getByRole("region", { name: "Cash" });
    expect(within(cash).getByRole("button").textContent).toBe("CashCash");
    const back = within(screen.getByRole("main")).getByRole("link", {
      name: /Settings/,
    });
    expect(back.getAttribute("href")).toBe("/settings");
  });

  it("adds Chase Checking and Amex with last 4 digits", async () => {
    const { api, user } = await renderAccounts();

    await user.click(screen.getByRole("button", { name: "Add account" }));
    const sheet = screen.getByRole("dialog", { name: "Add account" });
    await user.type(within(sheet).getByLabelText("Name"), "Chase Checking");
    await user.click(
      within(sheet).getByRole("button", { name: "Add account" }),
    );
    await screen.findByRole("region", { name: "Checking" });

    await user.click(screen.getByRole("button", { name: "Add account" }));
    const sheet2 = screen.getByRole("dialog", { name: "Add account" });
    await user.type(within(sheet2).getByLabelText("Name"), "Amex");
    await user.selectOptions(
      within(sheet2).getByLabelText("Type"),
      "credit_card",
    );
    await user.type(
      within(sheet2).getByLabelText("Last 4 digits (optional)"),
      "1005",
    );
    await user.click(
      within(sheet2).getByRole("button", { name: "Add account" }),
    );

    const cards = await screen.findByRole("region", { name: "Credit card" });
    expect(within(cards).getByText("Amex")).toBeTruthy();
    expect(within(cards).getByText("Credit card · •••• 1005")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(api.writes.map((w) => w.body)).toEqual([
      { name: "Chase Checking", type: "checking", last4: null },
      { name: "Amex", type: "credit_card", last4: "1005" },
    ]);
    // Groups follow the type order: Checking, Credit card, Cash.
    expect(
      screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent),
    ).toEqual(["Checking", "Credit card", "Cash"]);
  });

  it("checks the form before sending", async () => {
    const { api, user } = await renderAccounts();

    await user.click(screen.getByRole("button", { name: "Add account" }));
    const sheet = screen.getByRole("dialog", { name: "Add account" });
    await user.type(
      within(sheet).getByLabelText("Last 4 digits (optional)"),
      "12",
    );
    await user.click(
      within(sheet).getByRole("button", { name: "Add account" }),
    );

    expect(await within(sheet).findByText("Enter a name")).toBeTruthy();
    expect(
      within(sheet).getByText("Enter exactly 4 digits, or leave it empty"),
    ).toBeTruthy();
    expect(api.writes).toEqual([]);
  });

  it("shows a duplicate name conflict under the name field", async () => {
    const { user } = await renderAccounts();

    await user.click(screen.getByRole("button", { name: "Add account" }));
    const sheet = screen.getByRole("dialog", { name: "Add account" });
    const name = within(sheet).getByLabelText("Name");
    await user.type(name, " cash ");
    await user.click(
      within(sheet).getByRole("button", { name: "Add account" }),
    );

    expect(
      await within(sheet).findByText(
        "An active account with this name already exists",
      ),
    ).toBeTruthy();
    expect(name.getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByRole("dialog", { name: "Add account" })).toBeTruthy();
  });

  it("edits an account and clears its last 4 digits", async () => {
    const { api, user } = await renderAccounts({
      accounts: [cashAccount, amex],
    });

    await user.click(screen.getByRole("button", { name: /Amex/ }));
    const sheet = screen.getByRole("dialog", { name: "Edit account" });
    const name = within(sheet).getByLabelText("Name");
    await user.clear(name);
    await user.type(name, "Amex Blue Cash");
    await user.clear(within(sheet).getByLabelText("Last 4 digits (optional)"));
    await user.click(within(sheet).getByRole("button", { name: "Save" }));

    expect(await screen.findByText("Amex Blue Cash")).toBeTruthy();
    expect(api.writes).toEqual([
      {
        key: "PATCH /accounts/acc-amex",
        body: { name: "Amex Blue Cash", type: "credit_card", last4: null },
      },
    ]);
  });

  it("archives after a confirm, and Undo brings it back", async () => {
    const { api, user } = await renderAccounts({
      accounts: [cashAccount, amex],
    });

    await user.click(screen.getByRole("button", { name: /Amex/ }));
    await user.click(screen.getByRole("button", { name: "Archive account" }));
    const confirm = screen.getByRole("alertdialog", { name: "Archive Amex?" });

    // Cancel first: nothing happens, the sheet is still there.
    await user.click(within(confirm).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(screen.getByRole("dialog", { name: "Edit account" })).toBeTruthy();
    expect(api.writes).toEqual([]);

    await user.click(screen.getByRole("button", { name: "Archive account" }));
    await user.click(screen.getByRole("button", { name: "Archive" }));

    expect(await screen.findByText("Archived Amex")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByText("Amex")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText("Amex")).toBeTruthy();
    expect(api.writes.map((w) => w.key)).toEqual([
      "POST /accounts/acc-amex/archive",
      "POST /accounts/acc-amex/unarchive",
    ]);
  });

  it("shows archived accounts on request and can unarchive them", async () => {
    const { api, user } = await renderAccounts({
      accounts: [cashAccount, oldCard],
    });
    expect(screen.queryByText("Old Visa")).toBeNull();

    await user.click(screen.getByRole("switch", { name: "Show archived" }));
    const row = await screen.findByRole("button", { name: /Old Visa/ });
    expect(within(row).getByText("Archived")).toBeTruthy();

    await user.click(row);
    const sheet = screen.getByRole("dialog", { name: "Edit account" });
    expect(
      within(sheet).queryByRole("button", { name: "Archive account" }),
    ).toBeNull();
    await user.click(
      within(sheet).getByRole("button", { name: "Unarchive account" }),
    );

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(
      within(screen.getByRole("button", { name: /Old Visa/ })).queryByText(
        "Archived",
      ),
    ).toBeNull();
    expect(api.writes.map((w) => w.key)).toEqual([
      "POST /accounts/acc-old/unarchive",
    ]);
    expect(api.current().find((a) => a.id === "acc-old")?.archived).toBe(false);
  });

  it("closes the sheet with Escape", async () => {
    const { user } = await renderAccounts();

    await user.click(screen.getByRole("button", { name: "Add account" }));
    expect(screen.getByRole("dialog")).toBeTruthy();
    await user.keyboard("{Escape}");

    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows a viewer the list with no write controls", async () => {
    await renderAccounts({ accounts: [cashAccount, amex], me: viewerMe });

    expect(screen.getByText("Amex")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Add account" })).toBeNull();
    expect(screen.queryByRole("button", { name: /Amex/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Cash/ })).toBeNull();
    // The archived toggle only reads, so a viewer keeps it.
    expect(screen.getByRole("switch", { name: "Show archived" })).toBeTruthy();
  });
});
