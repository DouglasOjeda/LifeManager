import { useCallback, useEffect, useState } from "react";
import { ApiError } from "@/core/api/client";
import { errorMessage, sentence } from "@/core/api/errors";
import { useSetPlanAmount, type PlanBody } from "../api";
import type { Draft } from "../planMath";

const SAVED_MARK_MS = 2000;

/** A save error for one row: the field's message when the API names one. */
export function planErrorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    const field = Object.values(err.fields)[0];
    if (field) return sentence(field);
  }
  return errorMessage(err);
}

/**
 * Saving for one plan row: the save itself, a check mark for a moment
 * after it worked, and the error when it did not. On success the row's
 * draft is dropped, unless more was typed meanwhile; on error the draft
 * stays, so the typed value stays on screen.
 */
export function usePlanRowSave(
  year: number,
  categoryId: string,
  onSaved: (categoryId: string, sent: Draft | undefined) => void,
) {
  const mutation = useSetPlanAmount(year);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!saved) return;
    const timer = setTimeout(() => setSaved(false), SAVED_MARK_MS);
    return () => clearTimeout(timer);
  }, [saved]);

  const save = (body: PlanBody, sent: Draft | undefined) => {
    setError(null);
    setSaved(false);
    mutation.mutate(
      { categoryId, body },
      {
        onSuccess: () => {
          onSaved(categoryId, sent);
          setSaved(true);
        },
        onError: (err) => setError(planErrorMessage(err)),
      },
    );
  };

  const clearError = useCallback(() => setError(null), []);

  return { save, saved, error, clearError, pending: mutation.isPending };
}
