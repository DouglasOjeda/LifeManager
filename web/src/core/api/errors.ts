import { ApiError } from "./client";

/**
 * The API writes messages for people ("an active account with this name
 * already exists") but Go style, starting lowercase. This capitalizes the
 * first letter for display.
 */
export function sentence(message: string): string {
  return message.charAt(0).toUpperCase() + message.slice(1);
}

/** A message to show for any failed request or mutation. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError && err.code !== "unexpected_response") {
    return sentence(err.message);
  }
  if (err instanceof ApiError) {
    return "Something went wrong on the server. Try again in a moment.";
  }
  // fetch rejects with a TypeError when the network is down.
  return "Could not reach the server. Check your connection and try again.";
}

/**
 * Splits a failed save into messages for form fields and one general
 * message. A 409 conflict is about the name (duplicate names are the only
 * conflicts on accounts and categories), so it goes under `name`. A 400 with
 * `fields` goes to the fields the form shows; anything else becomes the
 * general message.
 */
export function formErrors<F extends string>(
  err: unknown,
  formFields: readonly F[],
): { fields: Partial<Record<F, string>>; general: string | null } {
  const fields: Partial<Record<F, string>> = {};
  if (!(err instanceof ApiError)) {
    return { fields, general: errorMessage(err) };
  }
  const isFormField = (key: string): key is F =>
    (formFields as readonly string[]).includes(key);

  const name = "name";
  if (err.code === "conflict" && isFormField(name)) {
    fields[name] = sentence(err.message);
    return { fields, general: null };
  }

  let unplaced = false;
  for (const [key, message] of Object.entries(err.fields)) {
    if (isFormField(key)) fields[key] = sentence(message);
    else unplaced = true;
  }
  const placedAny = Object.keys(fields).length > 0;
  return {
    fields,
    general: placedAny && !unplaced ? null : errorMessage(err),
  };
}
