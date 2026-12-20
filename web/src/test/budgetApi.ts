import type { Account } from "@/core/accounts/api";
import type { Me } from "@/core/auth/api";
import type {
  EntryHints,
  Transaction,
} from "@/modules/budget/transactions/api";
import { cashAccount, seededTree } from "./fixtures";
import {
  buildMonthOverview,
  listTransactions,
  type StubPlan,
} from "./monthApi";
import { jsonResponse, stubApi, testMe, type Handler } from "./renderApp";

export const chaseAccount: Account = {
  id: "acc-chase",
  name: "Chase Checking",
  type: "checking",
  last4: null,
  sort_order: 1,
  archived: false,
};

export const amexAccount: Account = {
  id: "acc-amex",
  name: "Amex",
  type: "credit_card",
  last4: null,
  sort_order: 2,
  archived: false,
};

/** Coffee was last paid with the Amex; the last entry overall used Chase. */
export const expenseHints: EntryHints = {
  top_categories: [
    "food-coffee",
    "food-groceries",
    "transportation-gas",
    "food-restaurants",
  ],
  last_account_by_category: { "food-coffee": "acc-amex" },
  last_account_id: "acc-chase",
};

export const incomeHints: EntryHints = {
  top_categories: ["income-paycheck"],
  last_account_by_category: {},
  last_account_id: null,
};

type Body = Record<string, unknown>;

/**
 * Stubs a logged in session (/auth/me) plus the accounts, categories,
 * transactions and month endpoints the budget screens use. Transactions
 * are kept in memory and signed like the server does; every write is
 * recorded. Lists take any filter, `pageSize` entries a page. Months are
 * built from the entries and `plan`, which also answers the plan years.
 */
export function stubBudgetApi(
  options: {
    me?: Me;
    transactions?: Transaction[];
    plan?: StubPlan;
    pageSize?: number;
    extra?: Record<string, Handler>;
  } = {},
) {
  const accounts = [cashAccount, chaseAccount, amexAccount];
  const tree = seededTree();
  let transactions = [...(options.transactions ?? [])];
  let nextId = 1;
  const writes: { key: string; body: Body | null }[] = [];

  const parse = (init: RequestInit | undefined): Body | null =>
    init?.body ? (JSON.parse(String(init.body)) as Body) : null;

  const findCategory = (id: string) => {
    for (const parent of tree) {
      const child = parent.children.find((c) => c.id === id);
      if (child) return { parent, child };
    }
    throw new Error(`no category ${id}`);
  };

  /** Applies a create or patch body to an entry, the way the server does. */
  const apply = (base: Transaction, b: Body): Transaction => {
    const categoryId = (b.category_id as string) ?? base.category.id;
    const { parent, child } = findCategory(categoryId);
    const account =
      accounts.find(
        (a) => a.id === ((b.account_id as string) ?? base.account.id),
      ) ?? cashAccount;
    const display = (b.amount_cents as number) ?? base.display_cents;
    const isRefund = (b.is_refund as boolean) ?? base.is_refund;
    const original =
      "original_cents" in b
        ? (b.original_cents as number | null)
        : base.original_cents;
    const positive = child.kind === "income" || isRefund;
    return {
      ...base,
      occurred_on: (b.occurred_on as string) ?? base.occurred_on,
      amount_cents: positive ? display : -display,
      display_cents: display,
      is_refund: isRefund,
      kind: child.kind,
      description: (b.description as string) ?? base.description,
      notes: (b.notes as string) ?? base.notes,
      original_cents: original,
      discount_cents: original === null ? null : original - display,
      category: {
        id: child.id,
        name: child.name,
        parent_id: parent.id,
        parent_name: parent.name,
      },
      account: { id: account.id, name: account.name, type: account.type },
    };
  };

  const blank: Transaction = {
    id: "",
    occurred_on: "",
    amount_cents: 0,
    display_cents: 0,
    is_refund: false,
    kind: "expense",
    description: "",
    notes: "",
    original_cents: null,
    discount_cents: null,
    category: { id: "", name: "", parent_id: "", parent_name: "" },
    account: { id: "", name: "", type: "cash" },
    recurring: null,
    created_at: "2026-12-03T12:00:00Z",
  };

  const notFound = () =>
    jsonResponse(404, { error: { code: "not_found", message: "not found" } });

  const entryHandlers = (): Record<string, Handler> => {
    const handlers: Record<string, Handler> = {};
    for (const tx of transactions) {
      const path = `/budget/transactions/${tx.id}`;
      handlers[`GET ${path}`] = () => {
        const current = transactions.find((t) => t.id === tx.id);
        return current ? jsonResponse(200, current) : notFound();
      };
      handlers[`PATCH ${path}`] = (init) => {
        const b = parse(init) ?? {};
        writes.push({ key: `PATCH ${path}`, body: b });
        const current = transactions.find((t) => t.id === tx.id);
        if (!current) return notFound();
        const updated = apply(current, b);
        transactions = transactions.map((t) => (t.id === tx.id ? updated : t));
        return jsonResponse(200, updated);
      };
      handlers[`DELETE ${path}`] = () => {
        writes.push({ key: `DELETE ${path}`, body: null });
        if (!transactions.some((t) => t.id === tx.id)) return notFound();
        transactions = transactions.filter((t) => t.id !== tx.id);
        return new Response(null, { status: 204 });
      };
    }
    return handlers;
  };

  // stubApi looks keys up in this very object, so the routes for a new
  // entry can be added when it is created.
  const handlers: Record<string, Handler> = {
    "GET /auth/me": () => jsonResponse(200, options.me ?? testMe),
    "GET /accounts": () => jsonResponse(200, { items: accounts }),
    "GET /categories": () => jsonResponse(200, { items: tree }),
    // Nothing is archived in these tests: the same tree.
    "GET /categories?include_archived=true": () =>
      jsonResponse(200, { items: tree }),
    "GET /budget/transactions/entry-hints?kind=expense": () =>
      jsonResponse(200, expenseHints),
    "GET /budget/transactions/entry-hints?kind=income": () =>
      jsonResponse(200, incomeHints),
    "GET /budget/plans/years": () =>
      jsonResponse(200, { items: options.plan?.years ?? [] }),
    "POST /budget/transactions": (init) => {
      const b = parse(init) ?? {};
      writes.push({ key: "POST /budget/transactions", body: b });
      const tx = apply({ ...blank, id: `tx-new-${nextId++}` }, b);
      transactions.push(tx);
      Object.assign(handlers, entryHandlers());
      return jsonResponse(201, tx);
    },
    ...entryHandlers(),
    ...options.extra,
  };

  const fetchMock = stubApi(handlers, (key) => {
    const list = /^GET \/budget\/transactions\?(.*)$/.exec(key);
    if (list) {
      return jsonResponse(
        200,
        listTransactions(
          list[1] ?? "",
          tree,
          transactions,
          options.pageSize ?? 50,
        ),
      );
    }
    const month = /^GET \/budget\/months\/(\d{4}-\d{2})$/.exec(key);
    if (month) {
      return jsonResponse(
        200,
        buildMonthOverview(month[1] ?? "", tree, transactions, options.plan),
      );
    }
    return undefined;
  });

  return {
    fetchMock,
    writes,
    get transactions() {
      return transactions;
    },
  };
}
