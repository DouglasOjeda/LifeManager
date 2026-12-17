import type {
  CategoryKind,
  ParentCategory,
  PlanPeriod,
  Subcategory,
} from "./api";

/** A subcategory flattened for pickers. */
export interface CategoryOption {
  id: string;
  /** "Food › Groceries" */
  label: string;
  name: string;
  parentId: string;
  parentName: string;
  kind: CategoryKind;
  planPeriod: PlanPeriod;
  archived: boolean;
}

/**
 * Flattens the tree into subcategory options of one kind, in tree order
 * (parents by sort_order, then their children). Parents themselves are
 * never options: every expense points at a subcategory. Whether archived
 * ones are in depends on which tree was fetched.
 */
export function toCategoryOptions(
  tree: ParentCategory[],
  { kind }: { kind: CategoryKind },
): CategoryOption[] {
  return tree
    .filter((parent) => parent.kind === kind)
    .flatMap((parent) =>
      parent.children.map((child) => ({
        id: child.id,
        label: `${parent.name} › ${child.name}`,
        name: child.name,
        parentId: parent.id,
        parentName: parent.name,
        kind: child.kind,
        planPeriod: child.plan_period,
        archived: child.archived,
      })),
    );
}

/**
 * Options whose subcategory or parent name contains every word of the
 * query, ignoring case and accents. "food" finds all of Food; "gro" finds
 * Groceries; "food cof" finds Food › Coffee. An empty query matches all.
 */
export function filterCategoryOptions(
  options: CategoryOption[],
  query: string,
): CategoryOption[] {
  const words = normalize(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return options;
  return options.filter((o) => {
    const haystack = normalize(`${o.parentName} ${o.name}`);
    return words.every((w) => haystack.includes(w));
  });
}

/** Groups options by parent, keeping their order. */
export function groupByParent(
  options: CategoryOption[],
): { parentId: string; parentName: string; options: CategoryOption[] }[] {
  const groups: {
    parentId: string;
    parentName: string;
    options: CategoryOption[];
  }[] = [];
  for (const o of options) {
    const last = groups[groups.length - 1];
    if (last && last.parentId === o.parentId) last.options.push(o);
    else
      groups.push({
        parentId: o.parentId,
        parentName: o.parentName,
        options: [o],
      });
  }
  return groups;
}

function normalize(s: string): string {
  return s.normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase().trim();
}

/**
 * The sort_order changes that move the subcategory at `index` one place up
 * or down among `siblings` (as shown). When every sibling has its own
 * sort_order, the two just swap values: two writes. When some tie (the
 * server then sorts them by name, so a swap could land in the wrong spot),
 * every sibling is renumbered 0, 1, 2, ... in the new order, writing only
 * the ones that change. Returns [] when the move would go past either end.
 */
export function reorderMoves(
  siblings: Pick<Subcategory, "id" | "sort_order">[],
  index: number,
  direction: "up" | "down",
): { id: string; sort_order: number }[] {
  const other = direction === "up" ? index - 1 : index + 1;
  const a = siblings[index];
  const b = siblings[other];
  if (!a || !b) return [];

  const unique =
    new Set(siblings.map((s) => s.sort_order)).size === siblings.length;
  if (unique) {
    return [
      { id: a.id, sort_order: b.sort_order },
      { id: b.id, sort_order: a.sort_order },
    ];
  }

  const reordered = [...siblings];
  reordered[index] = b;
  reordered[other] = a;
  return reordered
    .map((s, i) => ({ id: s.id, sort_order: i, changed: s.sort_order !== i }))
    .filter((m) => m.changed)
    .map(({ id, sort_order }) => ({ id, sort_order }));
}
