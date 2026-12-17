import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { formErrors } from "@/core/api/errors";
import { Button } from "@/core/ui/Button";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Sheet } from "@/core/ui/Sheet";
import { TextField } from "@/core/ui/TextField";
import { useUpdateCategory, type ParentCategory } from "../api";
import { categoryName } from "./nameSchema";

const schema = z.object({ name: categoryName });
type Values = z.infer<typeof schema>;

/**
 * Renames a parent category. That is the only change a parent allows: it
 * cannot be archived, moved, created or deleted, so months stay
 * comparable. Render it only while open.
 */
export function ParentNameSheet({
  parent,
  onClose,
}: {
  parent: ParentCategory;
  onClose: () => void;
}) {
  const update = useUpdateCategory();
  const [general, setGeneral] = useState<string | null>(null);
  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { name: parent.name },
  });

  const onSubmit = handleSubmit(async ({ name }) => {
    setGeneral(null);
    if (name === parent.name) {
      onClose();
      return;
    }
    try {
      await update.mutateAsync({ id: parent.id, name });
      onClose();
    } catch (err) {
      const { fields, general } = formErrors(err, ["name"] as const);
      if (fields.name) setError("name", { message: fields.name });
      setGeneral(general);
    }
  });

  return (
    <Sheet open onClose={onClose} title="Rename category">
      <form noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
        <TextField
          label="Name"
          autoComplete="off"
          hint="Its subcategories and expenses stay where they are."
          error={errors.name?.message}
          {...register("name")}
        />
        {general && <ErrorBanner error={general} />}
        <Button type="submit" disabled={update.isPending}>
          {update.isPending ? "Saving…" : "Save"}
        </Button>
      </form>
    </Sheet>
  );
}
