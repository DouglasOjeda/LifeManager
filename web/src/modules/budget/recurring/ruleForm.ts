import { z } from "zod";
import type { CategoryKind } from "@/core/categories/api";
import type { Transaction } from "../transactions/api";
import { MAX_AMOUNT_CENTS } from "../transactions/quickAdd";
import type {
  CreateRuleInput,
  RecurringCadence,
  RecurringMode,
  RecurringRule,
  UpdateRuleInput,
} from "./api";
import { firstOfNextMonth } from "./schedule";

/** The API's limit on a rule's name (it becomes each entry's description). */
export const MAX_NAME_LENGTH = 60;

/** What the rule sheet edits. */
export interface RuleFormValues {
  kind: CategoryKind;
  name: string;
  amount_cents: number | null;
  category_id: string | null;
  /** "" until the person picks one: the sheet then shows a default. */
  account_id: string;
  cadence: RecurringCadence;
  day_of_month: number;
  /** Only read when cadence is yearly. */
  month_of_year: number | null;
  mode: RecurringMode;
  starts_on: string;
  /** "" for no end. */
  ends_on: string;
}

const isoDate = /^\d{4}-\d{2}-\d{2}$/;

// Mirrors the API's checks (026). The range of the start date (at most ten
// years back, one ahead) is left to the server, which says so per field.
export const ruleSchema = z
  .object({
    kind: z.enum(["expense", "income"]),
    name: z
      .string()
      .trim()
      .min(1, "Enter a name")
      .max(MAX_NAME_LENGTH, `Use ${MAX_NAME_LENGTH} characters or fewer`),
    amount_cents: z
      .number({ error: "Enter an amount" })
      .int()
      .min(1, "Enter an amount more than $0")
      .max(MAX_AMOUNT_CENTS, "Enter an amount up to $1,000,000")
      .nullable(),
    category_id: z.string().nullable(),
    account_id: z.string(),
    cadence: z.enum(["monthly", "yearly"]),
    day_of_month: z.number().int().min(1).max(31),
    month_of_year: z.number().int().min(1).max(12).nullable(),
    mode: z.enum(["auto", "confirm"]),
    starts_on: z.string().regex(isoDate, "Pick a start date"),
    ends_on: z.string().refine((v) => v === "" || isoDate.test(v), {
      error: "Pick an end date, or leave it empty",
    }),
  })
  .superRefine((v, ctx) => {
    if (v.amount_cents === null) {
      ctx.addIssue({
        code: "custom",
        path: ["amount_cents"],
        message: "Enter an amount",
      });
    }
    if (v.category_id === null || v.category_id === "") {
      ctx.addIssue({
        code: "custom",
        path: ["category_id"],
        message: "Pick a category",
      });
    }
    if (v.account_id === "") {
      ctx.addIssue({
        code: "custom",
        path: ["account_id"],
        message: "Pick an account",
      });
    }
    if (v.cadence === "yearly" && v.month_of_year === null) {
      ctx.addIssue({
        code: "custom",
        path: ["month_of_year"],
        message: "Pick a month",
      });
    }
    if (
      v.ends_on !== "" &&
      isoDate.test(v.starts_on) &&
      v.ends_on < v.starts_on
    ) {
      ctx.addIssue({
        code: "custom",
        path: ["ends_on"],
        message: "End after the start date",
      });
    }
  }) satisfies z.ZodType<RuleFormValues>;

/** A blank rule: monthly, Confirm, starting today. */
export function blankRule(today: string): RuleFormValues {
  return {
    kind: "expense",
    name: "",
    amount_cents: null,
    category_id: null,
    account_id: "",
    cadence: "monthly",
    day_of_month: Number(today.slice(8, 10)),
    month_of_year: null,
    mode: "confirm",
    starts_on: today,
    ends_on: "",
  };
}

export function valuesFromRule(rule: RecurringRule): RuleFormValues {
  return {
    kind: rule.kind,
    name: rule.name,
    amount_cents: rule.amount_cents,
    category_id: rule.category.id,
    account_id: rule.account.id,
    cadence: rule.cadence,
    day_of_month: rule.day_of_month,
    month_of_year: rule.month_of_year,
    mode: rule.mode,
    starts_on: rule.starts_on,
    ends_on: rule.ends_on ?? "",
  };
}

/**
 * "Make recurring" on an entry: the same amount, subcategory and account,
 * monthly on its day, Confirm. It starts the month after the entry, so the
 * month the entry is in does not get a second one.
 */
export function valuesFromTransaction(tx: Transaction): RuleFormValues {
  const day = Number(tx.occurred_on.slice(8, 10));
  return {
    kind: tx.kind,
    name: (tx.description || tx.category.name).slice(0, MAX_NAME_LENGTH),
    amount_cents: tx.display_cents,
    category_id: tx.category.id,
    account_id: tx.account.id,
    cadence: "monthly",
    day_of_month: day,
    month_of_year: Number(tx.occurred_on.slice(5, 7)),
    mode: "confirm",
    starts_on: firstOfNextMonth(tx.occurred_on),
    ends_on: "",
  };
}

/** The month as the API takes it: only a yearly rule has one. */
const monthFor = (v: RuleFormValues) =>
  v.cadence === "yearly" ? v.month_of_year : null;

/** POST body. Only call it with values the schema accepted. */
export function createBody(v: RuleFormValues): CreateRuleInput {
  return {
    name: v.name.trim(),
    amount_cents: v.amount_cents ?? 0,
    category_id: v.category_id ?? "",
    account_id: v.account_id,
    cadence: v.cadence,
    day_of_month: v.day_of_month,
    month_of_year: monthFor(v),
    mode: v.mode,
    starts_on: v.starts_on,
    ends_on: v.ends_on === "" ? null : v.ends_on,
  };
}

/** PATCH body with only what changed. Empty when nothing did. */
export function updateBody(
  rule: RecurringRule,
  v: RuleFormValues,
): UpdateRuleInput {
  const next = createBody(v);
  const body: UpdateRuleInput = {};
  if (next.name !== rule.name) body.name = next.name;
  if (next.amount_cents !== rule.amount_cents) {
    body.amount_cents = next.amount_cents;
  }
  if (next.category_id !== rule.category.id) {
    body.category_id = next.category_id;
  }
  if (next.account_id !== rule.account.id) body.account_id = next.account_id;
  if (next.cadence !== rule.cadence) body.cadence = next.cadence;
  if (next.day_of_month !== rule.day_of_month) {
    body.day_of_month = next.day_of_month;
  }
  if (next.month_of_year !== rule.month_of_year) {
    body.month_of_year = next.month_of_year;
  }
  if (next.mode !== rule.mode) body.mode = next.mode;
  if (next.starts_on !== rule.starts_on) body.starts_on = next.starts_on;
  if (next.ends_on !== rule.ends_on) body.ends_on = next.ends_on;
  return body;
}

/** Whether a PATCH moves when the rule is due, so the sheet says when next. */
export function changesSchedule(body: UpdateRuleInput): boolean {
  return (
    "cadence" in body ||
    "day_of_month" in body ||
    "month_of_year" in body ||
    "starts_on" in body ||
    "ends_on" in body
  );
}
