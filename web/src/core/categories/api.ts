import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";
import { apiFetch } from "@/core/api/client";
import { toCategoryOptions, type CategoryOption } from "./options";

export type CategoryKind = "expense" | "income";
export type PlanPeriod = "monthly" | "yearly";

/** A subcategory in the GET /categories tree. */
export interface Subcategory {
  id: string;
  name: string;
  kind: CategoryKind;
  plan_period: PlanPeriod;
  sort_order: number;
  archived: boolean;
}

/** A fixed parent in the GET /categories tree, children in display order. */
export interface ParentCategory {
  id: string;
  slug: string;
  name: string;
  kind: CategoryKind;
  sort_order: number;
  children: Subcategory[];
}

/** One category as the write endpoints return it. */
export interface Category {
  id: string;
  /** null for a parent. */
  parent_id: string | null;
  /** Set only on parents. */
  slug: string | null;
  name: string;
  kind: CategoryKind;
  /** null for a parent. */
  plan_period: PlanPeriod | null;
  sort_order: number;
  archived: boolean;
}

export interface CreateSubcategoryInput {
  name: string;
  parent_id: string;
  plan_period: PlanPeriod;
}

/**
 * A PATCH body: a missing field is kept. Parents take only name and
 * sort_order; the API refuses parent_id and plan_period for them.
 */
export interface UpdateCategoryInput {
  name?: string;
  parent_id?: string;
  plan_period?: PlanPeriod;
  sort_order?: number;
}

export const categoryKeys = {
  all: ["categories"] as const,
  tree: (includeArchived: boolean) =>
    [...categoryKeys.all, "tree", { includeArchived }] as const,
};

/** The query behind useCategoryTree, also for prefetching. */
export function categoryTreeQuery(includeArchived = false) {
  return {
    queryKey: categoryKeys.tree(includeArchived),
    queryFn: async () => {
      const path = includeArchived
        ? "/categories?include_archived=true"
        : "/categories";
      const body = await apiFetch<{ items: ParentCategory[] }>(path);
      return body.items;
    },
  };
}

/** The whole tree: every parent with its subcategories. */
export function useCategoryTree({
  includeArchived = false,
}: { includeArchived?: boolean } = {}) {
  return useQuery(categoryTreeQuery(includeArchived));
}

/**
 * Subcategories of one kind as a flat list for pickers, each labelled
 * "Food › Groceries", in tree order. Archived ones only when asked for.
 */
export function useCategoryOptions({
  kind,
  includeArchived = false,
}: {
  kind: CategoryKind;
  includeArchived?: boolean;
}) {
  const select = useCallback(
    (tree: ParentCategory[]): CategoryOption[] =>
      toCategoryOptions(tree, { kind }),
    [kind],
  );
  return useQuery({ ...categoryTreeQuery(includeArchived), select });
}

/** Wraps a write so that, success or not, every tree query refetches. */
function useCategoryMutation<TInput, TResult = Category>(
  mutationFn: (input: TInput) => Promise<TResult>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn,
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: categoryKeys.all }),
  });
}

const categoryPath = (id: string) => `/categories/${encodeURIComponent(id)}`;

export function useCreateSubcategory() {
  return useCategoryMutation((input: CreateSubcategoryInput) =>
    apiFetch<Category>("/categories", { method: "POST", body: input }),
  );
}

/** Renames a parent, or edits a subcategory (rename, move, plan period). */
export function useUpdateCategory() {
  return useCategoryMutation(
    ({ id, ...body }: UpdateCategoryInput & { id: string }) =>
      apiFetch<Category>(categoryPath(id), { method: "PATCH", body }),
  );
}

/** Subcategories only: the API refuses to archive a parent. */
export function useArchiveSubcategory() {
  return useCategoryMutation((id: string) =>
    apiFetch<Category>(`${categoryPath(id)}/archive`, { method: "POST" }),
  );
}

export function useUnarchiveSubcategory() {
  return useCategoryMutation((id: string) =>
    apiFetch<Category>(`${categoryPath(id)}/unarchive`, { method: "POST" }),
  );
}

/**
 * Saves new sort_order values for some subcategories (see reorderMoves),
 * all at once, and refetches the tree when they are done.
 */
export function useReorderSubcategories() {
  return useCategoryMutation((moves: { id: string; sort_order: number }[]) =>
    Promise.all(
      moves.map(({ id, sort_order }) =>
        apiFetch<Category>(categoryPath(id), {
          method: "PATCH",
          body: { sort_order },
        }),
      ),
    ),
  );
}
