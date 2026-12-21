import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
  type QueryKey,
} from "@tanstack/react-query";
import type { AccountType } from "@/core/accounts/api";
import { apiFetch } from "@/core/api/client";
import type { CategoryKind, PlanPeriod } from "@/core/categories/api";

/** An expense or income entry as the API returns it (020). */
export interface Transaction {
  id: string;
  /** "YYYY-MM-DD" */
  occurred_on: string;
  /** Signed as stored: negative for spending, positive for income and refunds. */
  amount_cents: number;
  /** Always positive: what the person typed. */
  display_cents: number;
  is_refund: boolean;
  kind: CategoryKind;
  description: string;
  notes: string;
  /** The price before a discount, or null. */
  original_cents: number | null;
  /** original_cents minus display_cents, or null. */
  discount_cents: number | null;
  category: {
    id: string;
    name: string;
    parent_id: string;
    parent_name: string;
  };
  account: { id: string; name: string; type: AccountType };
  /** Filled in by 026. */
  recurring: { rule_id: string; name: string } | null;
  created_at: string;
}

/**
 * The body of POST /budget/transactions. amount_cents is always positive:
 * the server signs it from the category's kind and is_refund.
 */
export interface CreateTransactionInput {
  occurred_on: string;
  amount_cents: number;
  category_id: string;
  account_id: string;
  description: string;
  notes: string;
  is_refund: boolean;
  original_cents: number | null;
}

/**
 * A PATCH body: a missing field is kept. original_cents null clears it; no
 * other field takes null. The server checks the result as a whole.
 */
export type UpdateTransactionInput = Partial<CreateTransactionInput>;

/** GET /budget/transactions filters. Use month or from/to, not both. */
export interface TransactionFilters {
  /** "YYYY-MM" */
  month?: string;
  from?: string;
  to?: string;
  category_id?: string;
  parent_id?: string;
  account_id?: string;
  kind?: CategoryKind;
  /**
   * Only entries whose subcategory is planned this way. The parent screen's
   * "All" list asks for monthly: yearly items are not in the parent's total.
   */
  plan_period?: PlanPeriod;
  discounted?: boolean;
  limit?: number;
}

export interface TransactionPage {
  items: Transaction[];
  /** null on the last page. */
  next_cursor: string | null;
  /** For the whole filter, on every page. Refunds are netted out. */
  total_display_cents: number;
  total_discount_cents: number;
}

/** What quick add needs to preselect things (GET .../entry-hints). */
export interface EntryHints {
  /** Up to six active subcategory ids, most used first. Can be short or empty. */
  top_categories: string[];
  /** Subcategory id -> the account of its latest entry. */
  last_account_by_category: Record<string, string>;
  last_account_id: string | null;
}

export const transactionKeys = {
  all: ["budget", "transactions"] as const,
  list: (filters: TransactionFilters) =>
    [...transactionKeys.all, "list", filters] as const,
  detail: (id: string) => [...transactionKeys.all, "detail", id] as const,
  hints: (kind: CategoryKind) =>
    [...transactionKeys.all, "hints", kind] as const,
};

/**
 * Query keys a saved or deleted entry changes. The month and year keys are
 * made in 025 and 028; invalidating a key nobody uses yet does nothing.
 */
const affectedKeys: QueryKey[] = [
  transactionKeys.all,
  ["budget", "month"],
  ["budget", "year"],
];

const basePath = "/budget/transactions";
const transactionPath = (id: string) => `${basePath}/${encodeURIComponent(id)}`;

/** Builds the list query string in a fixed order, skipping unset filters. */
export function listQueryString(
  filters: TransactionFilters,
  cursor: string | null,
): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value !== undefined && value !== "") params.set(key, String(value));
  }
  if (cursor) params.set("cursor", cursor);
  const qs = params.toString();
  return qs ? `?${qs}` : "";
}

/** A list of entries, newest first, one page at a time. */
export function useTransactions(filters: TransactionFilters) {
  return useInfiniteQuery({
    queryKey: transactionKeys.list(filters),
    queryFn: ({ pageParam }) =>
      apiFetch<TransactionPage>(basePath + listQueryString(filters, pageParam)),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  });
}

export function useTransaction(id: string) {
  return useQuery({
    queryKey: transactionKeys.detail(id),
    queryFn: () => apiFetch<Transaction>(transactionPath(id)),
  });
}

/** The options for quick add's hints, so the shell can prefetch them. */
export function entryHintsQuery(kind: CategoryKind) {
  return {
    queryKey: transactionKeys.hints(kind),
    queryFn: async (): Promise<EntryHints> => {
      const hints = await apiFetch<EntryHints>(
        `${basePath}/entry-hints?kind=${kind}`,
      );
      // Go writes an empty list or map as null when it was never filled.
      return {
        top_categories: hints.top_categories ?? [],
        last_account_by_category: hints.last_account_by_category ?? {},
        last_account_id: hints.last_account_id ?? null,
      };
    },
  };
}

export function useEntryHints(kind: CategoryKind) {
  return useQuery(entryHintsQuery(kind));
}

function invalidateAffected(
  queryClient: QueryClient,
  skipDetailId?: string,
): Promise<void[]> {
  const skip = skipDetailId ? transactionKeys.detail(skipDetailId) : null;
  return Promise.all(
    affectedKeys.map((queryKey) =>
      queryClient.invalidateQueries({
        queryKey,
        // A deleted entry's detail would only refetch into a 404.
        predicate: skip
          ? (q) => JSON.stringify(q.queryKey) !== JSON.stringify(skip)
          : undefined,
      }),
    ),
  );
}

export function useCreateTransaction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateTransactionInput) =>
      apiFetch<Transaction>(basePath, { method: "POST", body: input }),
    onSuccess: (tx) => {
      queryClient.setQueryData(transactionKeys.detail(tx.id), tx);
    },
    onSettled: () => invalidateAffected(queryClient),
  });
}

export function useUpdateTransaction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...body }: UpdateTransactionInput & { id: string }) =>
      apiFetch<Transaction>(transactionPath(id), { method: "PATCH", body }),
    onSuccess: (tx) => {
      queryClient.setQueryData(transactionKeys.detail(tx.id), tx);
    },
    onSettled: () => invalidateAffected(queryClient),
  });
}

export function useDeleteTransaction() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      apiFetch<void>(transactionPath(id), { method: "DELETE" }),
    onSettled: (_data, _err, id) => invalidateAffected(queryClient, id),
  });
}
