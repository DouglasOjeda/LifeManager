import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/core/api/client";

export type AccountType =
  "checking" | "savings" | "credit_card" | "cash" | "other";

/** Display order and labels for account types. */
export const accountTypes: { value: AccountType; label: string }[] = [
  { value: "checking", label: "Checking" },
  { value: "savings", label: "Savings" },
  { value: "credit_card", label: "Credit card" },
  { value: "cash", label: "Cash" },
  { value: "other", label: "Other" },
];

export function accountTypeLabel(type: AccountType): string {
  return accountTypes.find((t) => t.value === type)?.label ?? type;
}

/** An account as the API returns it. A label only: no balance. */
export interface Account {
  id: string;
  name: string;
  type: AccountType;
  last4: string | null;
  sort_order: number;
  archived: boolean;
}

export interface CreateAccountInput {
  name: string;
  type: AccountType;
  /** null or "" for none. */
  last4: string | null;
}

/** A PATCH body: a missing field is kept, last4 null clears it. */
export interface UpdateAccountInput {
  name?: string;
  type?: AccountType;
  last4?: string | null;
  sort_order?: number;
}

export const accountKeys = {
  all: ["accounts"] as const,
  list: (includeArchived: boolean) =>
    [...accountKeys.all, "list", { includeArchived }] as const,
};

/** The query behind useAccounts, also for prefetching. */
export function accountsQuery(includeArchived = false) {
  return {
    queryKey: accountKeys.list(includeArchived),
    queryFn: async () => {
      const path = includeArchived
        ? "/accounts?include_archived=true"
        : "/accounts";
      const body = await apiFetch<{ items: Account[] }>(path);
      return body.items;
    },
  };
}

/** The household's accounts, sorted. Archived ones only when asked for. */
export function useAccounts({
  includeArchived = false,
}: { includeArchived?: boolean } = {}) {
  return useQuery(accountsQuery(includeArchived));
}

/** Wraps a write so that, success or not, every account list refetches. */
function useAccountMutation<TInput>(
  mutationFn: (input: TInput) => Promise<Account>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn,
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: accountKeys.all }),
  });
}

export function useCreateAccount() {
  return useAccountMutation((input: CreateAccountInput) =>
    apiFetch<Account>("/accounts", { method: "POST", body: input }),
  );
}

export function useUpdateAccount() {
  return useAccountMutation(
    ({ id, ...body }: UpdateAccountInput & { id: string }) =>
      apiFetch<Account>(`/accounts/${encodeURIComponent(id)}`, {
        method: "PATCH",
        body,
      }),
  );
}

export function useArchiveAccount() {
  return useAccountMutation((id: string) =>
    apiFetch<Account>(`/accounts/${encodeURIComponent(id)}/archive`, {
      method: "POST",
    }),
  );
}

export function useUnarchiveAccount() {
  return useAccountMutation((id: string) =>
    apiFetch<Account>(`/accounts/${encodeURIComponent(id)}/unarchive`, {
      method: "POST",
    }),
  );
}
