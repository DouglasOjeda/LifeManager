import { describe, expect, it } from "vitest";
import { ApiError } from "@/core/api/client";
import { createQueryClient, shouldRetryQuery } from "./queryClient";

describe("shouldRetryQuery", () => {
  it.each([400, 401, 403, 404, 409, 429])("does not retry a %i", (status) => {
    expect(shouldRetryQuery(0, new ApiError(status, "x", "x"))).toBe(false);
  });

  it("retries a 5xx once", () => {
    const err = new ApiError(500, "internal", "x");
    expect(shouldRetryQuery(0, err)).toBe(true);
    expect(shouldRetryQuery(1, err)).toBe(false);
  });

  it("retries a network error once", () => {
    const err = new TypeError("Failed to fetch");
    expect(shouldRetryQuery(0, err)).toBe(true);
    expect(shouldRetryQuery(1, err)).toBe(false);
  });
});

describe("createQueryClient", () => {
  it("sets the defaults", () => {
    const defaults = createQueryClient().getDefaultOptions();
    expect(defaults.queries?.staleTime).toBe(30_000);
    expect(defaults.queries?.retry).toBe(shouldRetryQuery);
    expect(defaults.mutations?.retry).toBe(0);
  });
});
