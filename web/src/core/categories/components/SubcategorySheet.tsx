import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";
import { formErrors } from "@/core/api/errors";
import { Button } from "@/core/ui/Button";
import { ConfirmDialog } from "@/core/ui/ConfirmDialog";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Select } from "@/core/ui/Select";
import { Sheet } from "@/core/ui/Sheet";
import { Switch } from "@/core/ui/Switch";
import { TextField } from "@/core/ui/TextField";
import {
  useArchiveSubcategory,
  useCreateSubcategory,
  useUnarchiveSubcategory,
  useUpdateCategory,
  type ParentCategory,
  type Subcategory,
  type UpdateCategoryInput,
} from "../api";
import { categoryName } from "./nameSchema";

const schema = z.object({
  name: categoryName,
  parent_id: z.string().min(1, "Pick a category"),
  plan_period: z.enum(["monthly", "yearly"]),
});
type Values = z.infer<typeof schema>;
const formFields = ["name", "parent_id", "plan_period"] as const;

export interface SubcategorySheetProps {
  /** Where it lives now, or where a new one goes. */
  parent: ParentCategory;
  /** The subcategory to edit, or null to add one under `parent`. */
  subcategory: Subcategory | null;
  /** Every parent; the ones of the same kind are offered as move targets. */
  parents: ParentCategory[];
  onClose: () => void;
  /** Called after an archive, so the page can offer Undo. */
  onArchived?: (subcategory: Subcategory) => void;
}

/**
 * Add a subcategory under a parent, or edit one: rename, move to another
 * parent of the same kind, plan it yearly, archive or unarchive. Never
 * deletes. Render it only while open.
 */
export function SubcategorySheet({
  parent,
  subcategory,
  parents,
  onClose,
  onArchived,
}: SubcategorySheetProps) {
  const create = useCreateSubcategory();
  const update = useUpdateCategory();
  const archive = useArchiveSubcategory();
  const unarchive = useUnarchiveSubcategory();
  const [general, setGeneral] = useState<string | null>(null);
  const [confirmArchive, setConfirmArchive] = useState(false);

  const {
    register,
    control,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: {
      name: subcategory?.name ?? "",
      parent_id: parent.id,
      plan_period: subcategory?.plan_period ?? "monthly",
    },
  });

  const moveTargets = parents
    .filter((p) => p.kind === parent.kind)
    .map((p) => ({ value: p.id, label: p.name }));

  const showError = (err: unknown) => {
    const { fields, general } = formErrors(err, formFields);
    for (const [field, message] of Object.entries(fields)) {
      setError(field as (typeof formFields)[number], { message });
    }
    setGeneral(general);
  };

  const onSubmit = handleSubmit(async (values) => {
    setGeneral(null);
    try {
      if (!subcategory) {
        await create.mutateAsync({
          name: values.name,
          parent_id: parent.id,
          plan_period: values.plan_period,
        });
      } else {
        // Send only what changed, so a plain rename never touches the parent.
        const patch: UpdateCategoryInput = {};
        if (values.name !== subcategory.name) patch.name = values.name;
        if (values.parent_id !== parent.id) {
          patch.parent_id = values.parent_id;
          // The API keeps sort_order on a move, which would drop it in the
          // middle of the new parent. Put it at the end, like a new one.
          patch.sort_order = endOf(parents, values.parent_id);
        }
        if (values.plan_period !== subcategory.plan_period) {
          patch.plan_period = values.plan_period;
        }
        if (Object.keys(patch).length > 0) {
          await update.mutateAsync({ id: subcategory.id, ...patch });
        }
      }
      onClose();
    } catch (err) {
      showError(err);
    }
  });

  const doArchive = async () => {
    if (!subcategory) return;
    try {
      await archive.mutateAsync(subcategory.id);
      onArchived?.(subcategory);
      onClose();
    } catch (err) {
      setConfirmArchive(false);
      showError(err);
    }
  };

  const doUnarchive = async () => {
    if (!subcategory) return;
    setGeneral(null);
    try {
      await unarchive.mutateAsync(subcategory.id);
      onClose();
    } catch (err) {
      showError(err);
    }
  };

  const saving = create.isPending || update.isPending;
  const busy = saving || archive.isPending || unarchive.isPending;

  return (
    <Sheet
      open
      onClose={onClose}
      title={subcategory ? "Edit subcategory" : `Add to ${parent.name}`}
    >
      <form noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
        <TextField
          label="Name"
          autoComplete="off"
          autoFocus={!subcategory}
          error={errors.name?.message}
          {...register("name")}
        />
        {subcategory && (
          <Select
            label="Category"
            options={moveTargets}
            error={errors.parent_id?.message}
            {...register("parent_id")}
          />
        )}
        <Controller
          control={control}
          name="plan_period"
          render={({ field }) => (
            <div>
              <Switch
                label="Plan this yearly"
                description="One amount for the whole year, like car insurance."
                checked={field.value === "yearly"}
                onChange={(on) => field.onChange(on ? "yearly" : "monthly")}
              />
              {errors.plan_period && (
                <p className="mt-1 text-sm text-red-700">
                  {errors.plan_period.message}
                </p>
              )}
            </div>
          )}
        />

        {general && <ErrorBanner error={general} />}

        <Button type="submit" disabled={busy}>
          {saving ? "Saving…" : subcategory ? "Save" : "Add subcategory"}
        </Button>

        {subcategory && !subcategory.archived && (
          <Button
            variant="dangerOutline"
            disabled={busy}
            onClick={() => setConfirmArchive(true)}
          >
            Archive subcategory
          </Button>
        )}
        {subcategory?.archived && (
          <Button variant="secondary" disabled={busy} onClick={doUnarchive}>
            {unarchive.isPending ? "Unarchiving…" : "Unarchive subcategory"}
          </Button>
        )}
      </form>

      <ConfirmDialog
        open={confirmArchive}
        title={`Archive ${subcategory?.name ?? "subcategory"}?`}
        message="It will no longer be offered when you add an expense or plan a new month. Past expenses and plans keep it."
        confirmLabel="Archive"
        destructive
        pending={archive.isPending}
        onConfirm={doArchive}
        onCancel={() => setConfirmArchive(false)}
      />
    </Sheet>
  );
}

/** One past the highest sort_order among the parent's subcategories shown. */
function endOf(parents: ParentCategory[], parentId: string): number {
  const children = parents.find((p) => p.id === parentId)?.children ?? [];
  return Math.max(-1, ...children.map((c) => c.sort_order)) + 1;
}
