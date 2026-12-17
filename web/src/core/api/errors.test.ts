import { describe, expect, it } from "vitest";
import { ApiError } from "./client";
import { errorMessage, formErrors } from "./errors";

const fields = ["name", "type", "last4"] as const;

describe("formErrors", () => {
  it("puts a conflict under name", () => {
    const err = new ApiError(
      409,
      "conflict",
      "an active account with this name already exists",
    );
    expect(formErrors(err, fields)).toEqual({
      fields: { name: "An active account with this name already exists" },
      general: null,
    });
  });

  it("puts 400 fields under the matching form fields", () => {
    const err = new ApiError(400, "validation_failed", "invalid input", {
      last4: "must be 4 digits",
    });
    expect(formErrors(err, fields)).toEqual({
      fields: { last4: "Must be 4 digits" },
      general: null,
    });
  });

  it("falls back to a general message for fields the form does not show", () => {
    const err = new ApiError(400, "validation_failed", "invalid input", {
      sort_order: "wrong type",
    });
    expect(formErrors(err, fields)).toEqual({
      fields: {},
      general: "Invalid input",
    });
  });

  it("gives a general message for a network failure", () => {
    expect(formErrors(new TypeError("Failed to fetch"), fields)).toEqual({
      fields: {},
      general:
        "Could not reach the server. Check your connection and try again.",
    });
  });
});

describe("errorMessage", () => {
  it("hides a non JSON server response behind a plain message", () => {
    expect(
      errorMessage(
        new ApiError(
          502,
          "unexpected_response",
          "Request failed with status 502.",
        ),
      ),
    ).toBe("Something went wrong on the server. Try again in a moment.");
  });
});
