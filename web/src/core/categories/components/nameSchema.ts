import { z } from "zod";

/** Mirrors the API: 1 to 40 characters after trimming. */
export const categoryName = z
  .string()
  .trim()
  .min(1, "Enter a name")
  .max(40, "Use 40 characters or fewer");
