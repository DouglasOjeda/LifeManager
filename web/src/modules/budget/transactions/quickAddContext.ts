import { createContext, useContext } from "react";
import type { CategoryKind } from "@/core/categories/api";
import type { Transaction } from "./api";

export interface QuickAddOptions {
  /** Edit this entry instead of adding one. */
  transaction?: Transaction;
  /** Preselect this subcategory (from a subcategory screen). */
  category?: { id: string; kind: CategoryKind };
  /** Open the More… picker scrolled to this parent (from a parent screen). */
  parentId?: string;
  /** Start on Expense or Income (the income list starts on Income). */
  kind?: CategoryKind;
}

export interface QuickAddApi {
  /** Opens the quick add sheet. */
  open: (options?: QuickAddOptions) => void;
}

export const QuickAddContext = createContext<QuickAddApi | null>(null);

/** Opens quick add from any budget screen. Needs BudgetLayout. */
export function useQuickAdd(): QuickAddApi {
  const api = useContext(QuickAddContext);
  if (!api) throw new Error("useQuickAdd must be used inside BudgetLayout");
  return api;
}
