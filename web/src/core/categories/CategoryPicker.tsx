import { useEffect, useId, useMemo, useRef, useState } from "react";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { inputClass } from "@/core/ui/styles";
import { useCategoryOptions, type CategoryKind } from "./api";
import {
  filterCategoryOptions,
  groupByParent,
  type CategoryOption,
} from "./options";

export interface CategoryPickerProps {
  /** Only subcategories of this kind are listed. */
  kind: CategoryKind;
  /** Marks the current choice. */
  selectedId?: string | null;
  onSelect: (option: CategoryOption) => void;
  autoFocusSearch?: boolean;
  /** Scrolls to this parent's group once the list has loaded. */
  scrollToParentId?: string;
}

/**
 * A searchable list of subcategories grouped by parent, for quick add,
 * recurring and the plan. Archived subcategories are never offered.
 * Put it inside a Sheet; it does not close anything itself.
 */
export function CategoryPicker({
  kind,
  selectedId,
  onSelect,
  autoFocusSearch = false,
  scrollToParentId,
}: CategoryPickerProps) {
  const searchId = useId();
  const [query, setQuery] = useState("");
  const options = useCategoryOptions({ kind });

  const groups = useMemo(() => {
    const active = (options.data ?? []).filter((o) => !o.archived);
    return groupByParent(filterCategoryOptions(active, query));
  }, [options.data, query]);

  // Scroll once, when the groups first show; never again while typing.
  const scrolled = useRef(false);
  useEffect(() => {
    if (scrolled.current || !scrollToParentId || groups.length === 0) return;
    scrolled.current = true;
    document
      .getElementById(`${searchId}-${scrollToParentId}`)
      ?.closest("section")
      ?.scrollIntoView({ block: "start" });
  }, [groups, scrollToParentId, searchId]);

  return (
    <div className="flex flex-col gap-3">
      <div>
        <label htmlFor={searchId} className="sr-only">
          Search categories
        </label>
        <input
          id={searchId}
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Search categories"
          autoComplete="off"
          autoFocus={autoFocusSearch}
          className={inputClass}
        />
      </div>

      {options.isPending && <Spinner label="Loading categories" />}
      {options.isError && (
        <ErrorBanner
          error={options.error}
          onRetry={() => void options.refetch()}
        />
      )}
      {options.data && groups.length === 0 && (
        <p className="py-6 text-center text-sm text-slate-500">
          {query.trim()
            ? `No categories match “${query.trim()}”.`
            : "No categories yet. Add some in Settings › Categories."}
        </p>
      )}

      {groups.map((group) => (
        <section
          key={group.parentId}
          aria-labelledby={`${searchId}-${group.parentId}`}
        >
          <h3
            id={`${searchId}-${group.parentId}`}
            className="px-1 pb-1 text-sm font-semibold text-slate-500"
          >
            {group.parentName}
          </h3>
          <ul className="flex flex-col">
            {group.options.map((option) => {
              const selected = option.id === selectedId;
              return (
                <li key={option.id}>
                  <button
                    type="button"
                    aria-pressed={selected}
                    onClick={() => onSelect(option)}
                    className={`flex min-h-11 w-full items-center rounded-lg px-3 text-left ${
                      selected
                        ? "bg-teal-50 font-medium text-teal-800"
                        : "text-slate-800 hover:bg-slate-50"
                    }`}
                  >
                    {option.name}
                  </button>
                </li>
              );
            })}
          </ul>
        </section>
      ))}
    </div>
  );
}
