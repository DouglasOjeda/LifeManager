import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Outlet } from "react-router";
import { accountsQuery } from "@/core/accounts/api";
import { errorMessage } from "@/core/api/errors";
import { usePermissions } from "@/core/auth/usePermissions";
import { categoryTreeQuery } from "@/core/categories/api";
import { useToast } from "@/core/ui/toastContext";
import {
  entryHintsQuery,
  useDeleteTransaction,
  type Transaction,
} from "./transactions/api";
import { QuickAddSheet } from "./transactions/components/QuickAddSheet";
import { savedMessage } from "./transactions/quickAdd";
import {
  QuickAddContext,
  type QuickAddApi,
  type QuickAddOptions,
} from "./transactions/quickAddContext";

/**
 * Wraps every budget screen: the floating + button and the quick add sheet
 * it opens. It stays mounted while the screens change, so it is also where
 * the toast's Undo runs.
 */
export function BudgetLayout() {
  const { canWrite } = usePermissions();
  const toast = useToast();
  const remove = useDeleteTransaction();
  const [sheet, setSheet] = useState<QuickAddOptions | null>(null);

  usePrefetchQuickAdd(canWrite);

  const api = useMemo<QuickAddApi>(
    () => ({ open: (options = {}) => setSheet(options) }),
    [],
  );

  const onSaved = useCallback(
    (tx: Transaction, created: boolean) =>
      toast.show({
        message: savedMessage(tx),
        action: created
          ? {
              label: "Undo",
              onClick: () =>
                remove.mutate(tx.id, {
                  onError: (err) => toast.show({ message: errorMessage(err) }),
                }),
            }
          : undefined,
      }),
    [toast, remove],
  );

  return (
    <QuickAddContext value={api}>
      {/* Room at the bottom so the + button never covers the last row. */}
      <div className={canWrite ? "pb-20 md:pb-0" : undefined}>
        <Outlet />
      </div>

      {canWrite && (
        <button
          type="button"
          aria-label="Add expense"
          onClick={() => setSheet({})}
          className="fixed right-4 bottom-[calc(4.5rem+env(safe-area-inset-bottom))] z-20 flex size-14 items-center justify-center rounded-full bg-teal-700 text-white shadow-lg hover:bg-teal-800 md:right-6 md:bottom-6"
        >
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={2.25}
            strokeLinecap="round"
            aria-hidden="true"
            className="size-7"
          >
            <path d="M12 5v14M5 12h14" />
          </svg>
        </button>
      )}

      {canWrite && sheet && (
        <QuickAddSheet
          transaction={sheet.transaction}
          initialCategory={sheet.category}
          onClose={() => setSheet(null)}
          onSaved={onSaved}
        />
      )}
    </QuickAddContext>
  );
}

/**
 * Loads what quick add needs as soon as a budget screen opens, so tapping
 * + shows chips and accounts at once instead of a spinner.
 */
function usePrefetchQuickAdd(canWrite: boolean) {
  const queryClient = useQueryClient();
  useEffect(() => {
    if (!canWrite) return;
    void queryClient.prefetchQuery(entryHintsQuery("expense"));
    void queryClient.prefetchQuery(accountsQuery());
    void queryClient.prefetchQuery(categoryTreeQuery());
  }, [canWrite, queryClient]);
}
