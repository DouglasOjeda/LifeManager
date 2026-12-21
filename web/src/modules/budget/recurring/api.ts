import {
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
  type QueryKey,
} from "@tanstack/react-query";
import { apiFetch } from "@/core/api/client";
import type { CategoryKind } from "@/core/categories/api";
import { transactionKeys, type Transaction } from "../transactions/api";

// /budget/recurring (026). The rules for when entries are added are in the
// package comment of api/internal/modules/budget/recurring/service.go.

export type RecurringCadence = "monthly" | "yearly";
export type RecurringMode = "auto" | "confirm";

/** A recurring rule as the API returns it. */
export interface RecurringRule {
  id: string;
  name: string;
  /** Always positive; kind says whether it is spent or earned. */
  amount_cents: number;
  kind: CategoryKind;
  category: Transaction["category"];
  account: Transaction["account"];
  cadence: RecurringCadence;
  /** 1 to 31. Past a month's end it falls on the last day. */
  day_of_month: number;
  /** 1 to 12 for a yearly rule, null for a monthly one. */
  month_of_year: number | null;
  mode: RecurringMode;
  /** "YYYY-MM-DD" */
  starts_on: string;
  ends_on: string | null;
  paused: boolean;
  paused_at: string | null;
  /** The next date it adds (or asks about). Null when paused or ended. */
  next_due_on: string | null;
  created_at: string;
  updated_at: string;
}

/**
 * A due date waiting for a confirm, with what a plain confirm adds: the
 * rule's current amount, subcategory and account.
 */
export interface PendingOccurrence {
  id: string;
  /** "YYYY-MM-DD" */
  due_on: string;
  rule: { id: string; name: string };
  amount_cents: number;
  kind: CategoryKind;
  category: Transaction["category"];
  account: Transaction["account"];
}

/** The body of POST /budget/recurring. */
export interface CreateRuleInput {
  name: string;
  amount_cents: number;
  category_id: string;
  account_id: string;
  cadence: RecurringCadence;
  day_of_month: number;
  /** Required for yearly, null for monthly. */
  month_of_year: number | null;
  mode: RecurringMode;
  starts_on: string;
  ends_on: string | null;
}

/**
 * A PATCH body: a missing field is kept. month_of_year and ends_on take
 * null to clear them; switching cadence to monthly clears the month.
 */
export type UpdateRuleInput = Partial<CreateRuleInput>;

/** The optional confirm body: a missing field keeps the rule's value. */
export interface ConfirmInput {
  amount_cents?: number;
  occurred_on?: string;
  account_id?: string;
}

export const recurringKeys = {
  all: ["budget", "recurring"] as const,
  rules: () => [...recurringKeys.all, "rules"] as const,
  pending: () => [...recurringKeys.all, "pending"] as const,
};

const basePath = "/budget/recurring";
const rulePath = (id: string) => `${basePath}/${encodeURIComponent(id)}`;
const occurrencePath = (id: string, action: "confirm" | "skip") =>
  `${basePath}/occurrences/${encodeURIComponent(id)}/${action}`;

/** The household's rules, by name. */
export function useRecurringRules() {
  return useQuery({
    queryKey: recurringKeys.rules(),
    queryFn: async () => {
      const body = await apiFetch<{ items: RecurringRule[] | null }>(basePath);
      return body.items ?? [];
    },
  });
}

/** Every occurrence waiting for a confirm, oldest first. */
export function usePendingRecurring() {
  return useQuery({
    queryKey: recurringKeys.pending(),
    queryFn: async () => {
      const body = await apiFetch<{ items: PendingOccurrence[] | null }>(
        `${basePath}/pending`,
      );
      return body.items ?? [];
    },
  });
}

/**
 * What any recurring write can change. Creating, editing, pausing or
 * resuming a rule adds what is already due, and confirming adds an entry,
 * so the entries, the month and the year all refetch along with the rules.
 */
const affectedKeys: QueryKey[] = [
  recurringKeys.all,
  transactionKeys.all,
  ["budget", "month"],
  ["budget", "year"],
];

function invalidateAffected(queryClient: QueryClient) {
  return Promise.all(
    affectedKeys.map((queryKey) => queryClient.invalidateQueries({ queryKey })),
  );
}

function useRecurringMutation<TInput, TResult>(
  mutationFn: (input: TInput) => Promise<TResult>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn,
    onSettled: () => invalidateAffected(queryClient),
  });
}

export function useCreateRule() {
  return useRecurringMutation((input: CreateRuleInput) =>
    apiFetch<RecurringRule>(basePath, { method: "POST", body: input }),
  );
}

export function useUpdateRule() {
  return useRecurringMutation(
    ({ id, ...body }: UpdateRuleInput & { id: string }) =>
      apiFetch<RecurringRule>(rulePath(id), { method: "PATCH", body }),
  );
}

export function usePauseRule() {
  return useRecurringMutation((id: string) =>
    apiFetch<RecurringRule>(`${rulePath(id)}/pause`, { method: "POST" }),
  );
}

export function useResumeRule() {
  return useRecurringMutation((id: string) =>
    apiFetch<RecurringRule>(`${rulePath(id)}/resume`, { method: "POST" }),
  );
}

export function useDeleteRule() {
  return useRecurringMutation((id: string) =>
    apiFetch<void>(rulePath(id), { method: "DELETE" }),
  );
}

/** Drops an occurrence from the pending list at once, before the refetch. */
function removePending(queryClient: QueryClient, id: string) {
  queryClient.setQueryData<PendingOccurrence[]>(
    recurringKeys.pending(),
    (old) => old?.filter((p) => p.id !== id),
  );
}

/**
 * Confirms an occurrence, as is or with a changed amount, date or account.
 * Answers with the entry it added. A 409 means it was already confirmed or
 * skipped (on another phone, say); the refetch then drops it.
 */
export function useConfirmOccurrence() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: ConfirmInput & { id: string }) =>
      apiFetch<Transaction>(occurrencePath(id, "confirm"), {
        method: "POST",
        body,
      }),
    onSuccess: (tx, { id }) => {
      removePending(queryClient, id);
      queryClient.setQueryData(transactionKeys.detail(tx.id), tx);
    },
    onSettled: () => invalidateAffected(queryClient),
  });
}

export function useSkipOccurrence() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      apiFetch<void>(occurrencePath(id, "skip"), { method: "POST" }),
    onSuccess: (_data, id) => removePending(queryClient, id),
    onSettled: () => invalidateAffected(queryClient),
  });
}
