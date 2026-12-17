import { useState } from "react";
import { errorMessage } from "@/core/api/errors";
import { usePermissions } from "@/core/auth/usePermissions";
import { BackLink } from "@/core/ui/BackLink";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { Switch } from "@/core/ui/Switch";
import { useToast } from "@/core/ui/toastContext";
import {
  useCategoryTree,
  useReorderSubcategories,
  useUnarchiveSubcategory,
  type ParentCategory,
  type Subcategory,
} from "./api";
import { ParentNameSheet } from "./components/ParentNameSheet";
import { SubcategorySheet } from "./components/SubcategorySheet";
import { reorderMoves } from "./options";

type Editing =
  | { type: "parent"; parent: ParentCategory }
  | { type: "add"; parent: ParentCategory }
  | { type: "edit"; parent: ParentCategory; subcategory: Subcategory };

/**
 * Settings → Categories: the fixed parents as section headers (tap to
 * rename), their subcategories underneath. Parents can only be renamed;
 * subcategories can be added, renamed, moved, reordered, planned yearly and
 * archived. Nothing is ever deleted.
 */
export function CategoriesSettingsPage() {
  const { canWrite } = usePermissions();
  const [showArchived, setShowArchived] = useState(false);
  const tree = useCategoryTree({ includeArchived: showArchived });
  const reorder = useReorderSubcategories();
  const unarchive = useUnarchiveSubcategory();
  const toast = useToast();
  const [editing, setEditing] = useState<Editing | null>(null);

  const move = (
    siblings: Subcategory[],
    index: number,
    direction: "up" | "down",
  ) => {
    const moves = reorderMoves(siblings, index, direction);
    if (moves.length === 0) return;
    reorder.mutate(moves, {
      onError: (err) => toast.show({ message: errorMessage(err) }),
    });
  };

  const onArchived = (sub: Subcategory) =>
    toast.show({
      message: `Archived ${sub.name}`,
      action: {
        label: "Undo",
        onClick: () =>
          unarchive.mutate(sub.id, {
            onError: (err) => toast.show({ message: errorMessage(err) }),
          }),
      },
    });

  return (
    <div className="flex flex-col gap-4">
      <BackLink to="/settings" label="Settings" />

      <Switch
        label="Show archived"
        checked={showArchived}
        onChange={setShowArchived}
      />

      {tree.isPending && <Spinner label="Loading categories" />}
      {tree.isError && (
        <ErrorBanner error={tree.error} onRetry={() => void tree.refetch()} />
      )}

      {tree.data?.map((parent) => (
        <section
          key={parent.id}
          aria-label={parent.name}
          className="overflow-hidden rounded-2xl border border-slate-200 bg-white"
        >
          <h2 className="border-b border-slate-100 bg-slate-50 font-semibold text-slate-900">
            {canWrite ? (
              <button
                type="button"
                onClick={() => setEditing({ type: "parent", parent })}
                aria-label={`Rename ${parent.name}`}
                className="flex min-h-12 w-full items-center justify-between gap-2 px-4 text-left hover:bg-slate-100"
              >
                {parent.name}
                <span
                  aria-hidden="true"
                  className="text-sm font-normal text-teal-700"
                >
                  Rename
                </span>
              </button>
            ) : (
              <span className="flex min-h-12 items-center px-4">
                {parent.name}
              </span>
            )}
          </h2>

          {parent.children.length === 0 && (
            <p className="px-4 py-3 text-sm text-slate-500">
              No subcategories yet.
            </p>
          )}
          <ul className="divide-y divide-slate-100">
            {parent.children.map((sub, index) => (
              <li key={sub.id} className="flex items-center gap-1 pr-2">
                <SubcategoryRow
                  subcategory={sub}
                  onEdit={
                    canWrite
                      ? () =>
                          setEditing({ type: "edit", parent, subcategory: sub })
                      : undefined
                  }
                />
                {canWrite && (
                  <>
                    <MoveButton
                      direction="up"
                      name={sub.name}
                      disabled={index === 0 || reorder.isPending}
                      onClick={() => move(parent.children, index, "up")}
                    />
                    <MoveButton
                      direction="down"
                      name={sub.name}
                      disabled={
                        index === parent.children.length - 1 ||
                        reorder.isPending
                      }
                      onClick={() => move(parent.children, index, "down")}
                    />
                  </>
                )}
              </li>
            ))}
          </ul>

          {canWrite && (
            <button
              type="button"
              onClick={() => setEditing({ type: "add", parent })}
              aria-label={`Add subcategory to ${parent.name}`}
              className="flex min-h-12 w-full items-center gap-2 border-t border-slate-100 px-4 text-left font-medium text-teal-700 hover:bg-teal-50"
            >
              <span aria-hidden="true">+</span> Add subcategory
            </button>
          )}
        </section>
      ))}

      {editing?.type === "parent" && (
        <ParentNameSheet
          parent={editing.parent}
          onClose={() => setEditing(null)}
        />
      )}
      {(editing?.type === "add" || editing?.type === "edit") && (
        <SubcategorySheet
          parent={editing.parent}
          subcategory={editing.type === "edit" ? editing.subcategory : null}
          parents={tree.data ?? []}
          onClose={() => setEditing(null)}
          onArchived={onArchived}
        />
      )}
    </div>
  );
}

function SubcategoryRow({
  subcategory,
  onEdit,
}: {
  subcategory: Subcategory;
  /** Missing for viewers: the row is then plain text. */
  onEdit?: () => void;
}) {
  const content = (
    <>
      <span className="min-w-0 truncate">{subcategory.name}</span>
      {subcategory.plan_period === "yearly" && (
        <span className="shrink-0 rounded-full bg-teal-50 px-2 py-0.5 text-xs font-medium text-teal-800">
          Yearly
        </span>
      )}
      {subcategory.archived && (
        <span className="shrink-0 rounded-full bg-slate-100 px-2 py-0.5 text-xs font-medium text-slate-600">
          Archived
        </span>
      )}
    </>
  );
  const rowClass =
    "flex min-h-12 min-w-0 flex-1 items-center gap-2 py-2 pl-4 text-left text-slate-800";

  if (!onEdit) return <div className={`${rowClass} pr-2`}>{content}</div>;
  return (
    <button
      type="button"
      onClick={onEdit}
      className={`${rowClass} hover:text-teal-800`}
    >
      {content}
    </button>
  );
}

function MoveButton({
  direction,
  name,
  disabled,
  onClick,
}: {
  direction: "up" | "down";
  name: string;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      aria-label={`Move ${name} ${direction}`}
      disabled={disabled}
      onClick={onClick}
      className="flex size-11 shrink-0 items-center justify-center rounded-lg text-slate-600 hover:bg-slate-100 disabled:text-slate-300 disabled:hover:bg-transparent"
    >
      <svg
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
        aria-hidden="true"
        className="size-5"
      >
        <path d={direction === "up" ? "m6 15 6-6 6 6" : "m6 9 6 6 6-6"} />
      </svg>
    </button>
  );
}
