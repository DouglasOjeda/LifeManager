import type { Account } from "@/core/accounts/api";
import type { Me } from "@/core/auth/api";
import type {
  PendingOccurrence,
  RecurringRule,
} from "@/modules/budget/recurring/api";
import { dueDates } from "@/modules/budget/recurring/schedule";
import { todayISO } from "@/lib/dates";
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
 * transactions, month and recurring endpoints the budget screens use.
 * Transactions are kept in memory and signed like the server does; every
 * write is recorded. Lists take any filter, `pageSize` entries a page.
 * Months are built from the entries and `plan`, which also answers the
 * plan years. Recurring rules add what is due through today when they are
 * created, the way 026 does: entries for Auto, pending items for Confirm.
 */
export function stubBudgetApi(
  options: {
    me?: Me;
    transactions?: Transaction[];
    plan?: StubPlan;
    pageSize?: number;
    rules?: RecurringRule[];
    pending?: PendingOccurrence[];
    extra?: Record<string, Handler>;
  } = {},
) {
  const accounts = [cashAccount, chaseAccount, amexAccount];
  const tree = seededTree();
  let transactions = [...(options.transactions ?? [])];
  let rules = [...(options.rules ?? [])];
  let pending = [...(options.pending ?? [])];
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

  const blankRule: RecurringRule = {
    id: "",
    name: "",
    amount_cents: 0,
    kind: "expense",
    category: { id: "", name: "", parent_id: "", parent_name: "" },
    account: { id: "", name: "", type: "cash" },
    cadence: "monthly",
    day_of_month: 1,
    month_of_year: null,
    mode: "confirm",
    starts_on: "",
    ends_on: null,
    paused: false,
    paused_at: null,
    next_due_on: null,
    created_at: "2026-12-03T12:00:00Z",
    updated_at: "2026-12-03T12:00:00Z",
  };

  /** A rule from a create or patch body, with its next due date. */
  const applyRule = (base: RecurringRule, b: Body): RecurringRule => {
    const categoryId = (b.category_id as string) ?? base.category.id;
    const cat = findCategory(categoryId);
    const account =
      accounts.find(
        (a) => a.id === ((b.account_id as string) ?? base.account.id),
      ) ?? cashAccount;
    const rule: RecurringRule = {
      ...base,
      name: (b.name as string) ?? base.name,
      amount_cents: (b.amount_cents as number) ?? base.amount_cents,
      kind: cat.child.kind,
      category: {
        id: cat.child.id,
        name: cat.child.name,
        parent_id: cat.parent.id,
        parent_name: cat.parent.name,
      },
      account: { id: account.id, name: account.name, type: account.type },
      cadence: (b.cadence as RecurringRule["cadence"]) ?? base.cadence,
      day_of_month: (b.day_of_month as number) ?? base.day_of_month,
      month_of_year:
        "month_of_year" in b
          ? (b.month_of_year as number | null)
          : b.cadence === "monthly"
            ? null
            : base.month_of_year,
      mode: (b.mode as RecurringRule["mode"]) ?? base.mode,
      starts_on: (b.starts_on as string) ?? base.starts_on,
      ends_on: "ends_on" in b ? (b.ends_on as string | null) : base.ends_on,
    };
    return withNextDue(rule);
  };

  const tomorrow = () => {
    const d = new Date();
    d.setDate(d.getDate() + 1);
    return todayISO(d);
  };

  const withNextDue = (rule: RecurringRule): RecurringRule => ({
    ...rule,
    next_due_on: rule.paused
      ? null
      : (dueDates(rule, tomorrow(), "2100-12-31", 1)[0] ?? null),
  });

  /** An entry for a rule's due date, as confirming or Auto adds it. */
  const addRecurringEntry = (
    rule: Pick<RecurringRule, "id" | "name">,
    b: Body,
  ): Transaction => {
    const tx: Transaction = {
      ...apply({ ...blank, id: `tx-new-${nextId++}` }, b),
      recurring: { rule_id: rule.id, name: rule.name },
    };
    transactions.push(tx);
    Object.assign(handlers, entryHandlers());
    return tx;
  };

  /** What creating a rule adds at once: everything due through today. */
  const generate = (rule: RecurringRule) => {
    for (const due of dueDates(rule, rule.starts_on, todayISO())) {
      if (rule.mode === "auto") {
        addRecurringEntry(rule, {
          occurred_on: due,
          amount_cents: rule.amount_cents,
          category_id: rule.category.id,
          account_id: rule.account.id,
          description: rule.name,
        });
      } else {
        pending.push({
          id: `occ-new-${nextId++}`,
          due_on: due,
          rule: { id: rule.id, name: rule.name },
          amount_cents: rule.amount_cents,
          kind: rule.kind,
          category: rule.category,
          account: rule.account,
        });
      }
    }
  };

  const recurringFallback = (
    key: string,
    init: RequestInit | undefined,
  ): Response | undefined => {
    const occurrence =
      /^POST \/budget\/recurring\/occurrences\/([^/]+)\/(confirm|skip)$/.exec(
        key,
      );
    if (occurrence) {
      const [, id, action] = occurrence;
      const b = parse(init);
      writes.push({ key, body: b });
      const item = pending.find((p) => p.id === id);
      if (!item) {
        return jsonResponse(409, {
          error: { code: "conflict", message: "already handled" },
        });
      }
      pending = pending.filter((p) => p.id !== id);
      if (action === "skip") return new Response(null, { status: 204 });
      const tx = addRecurringEntry(item.rule, {
        occurred_on: (b?.occurred_on as string) ?? item.due_on,
        amount_cents: (b?.amount_cents as number) ?? item.amount_cents,
        category_id: item.category.id,
        account_id: (b?.account_id as string) ?? item.account.id,
        description: item.rule.name,
      });
      return jsonResponse(200, tx);
    }
    const ruleAction =
      /^(PATCH|DELETE|POST) \/budget\/recurring\/([^/]+?)(\/pause|\/resume)?$/.exec(
        key,
      );
    if (ruleAction) {
      const [, method, id, action] = ruleAction;
      const b = parse(init);
      writes.push({ key, body: b });
      const rule = rules.find((r) => r.id === id);
      if (!rule) return notFound();
      if (method === "DELETE") {
        rules = rules.filter((r) => r.id !== id);
        pending = pending.filter((p) => p.rule.id !== id);
        return new Response(null, { status: 204 });
      }
      let updated: RecurringRule;
      if (action === "/pause") {
        updated = { ...rule, paused: true, paused_at: "2026-12-03T12:00:00Z" };
      } else if (action === "/resume") {
        updated = { ...rule, paused: false, paused_at: null };
      } else {
        updated = applyRule(rule, b ?? {});
      }
      updated = withNextDue(updated);
      rules = rules.map((r) => (r.id === id ? updated : r));
      return jsonResponse(200, updated);
    }
    return undefined;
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
    "GET /budget/recurring": () => jsonResponse(200, { items: rules }),
    "GET /budget/recurring/pending": () =>
      jsonResponse(200, { items: pending }),
    "POST /budget/recurring": (init) => {
      const b = parse(init) ?? {};
      writes.push({ key: "POST /budget/recurring", body: b });
      const rule = applyRule({ ...blankRule, id: `rule-new-${nextId++}` }, b);
      rules = [...rules, rule].sort((x, y) => x.name.localeCompare(y.name));
      generate(rule);
      return jsonResponse(201, rule);
    },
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

  const fetchMock = stubApi(handlers, (key, init) => {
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
      const m = month[1] ?? "";
      return jsonResponse(200, {
        ...buildMonthOverview(m, tree, transactions, options.plan),
        pending_recurring_count: pending.filter(
          (p) => p.due_on.slice(0, 7) <= m,
        ).length,
      });
    }
    return recurringFallback(key, init);
  });

  return {
    fetchMock,
    writes,
    get transactions() {
      return transactions;
    },
    get rules() {
      return rules;
    },
    get pending() {
      return pending;
    },
  };
}
