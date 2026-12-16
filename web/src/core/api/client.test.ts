import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, apiFetch, setUnauthorizedHandler } from "./client";

function mockFetch(response: Response) {
  const fetchMock = vi.fn<typeof fetch>().mockResolvedValue(response);
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

async function catchApiError(promise: Promise<unknown>): Promise<ApiError> {
  try {
    await promise;
  } catch (err) {
    if (err instanceof ApiError) return err;
    throw err;
  }
  throw new Error("expected apiFetch to throw");
}

afterEach(() => {
  vi.unstubAllGlobals();
  setUnauthorizedHandler(null);
});

describe("apiFetch", () => {
  it("prefixes /api/v1, sends cookies and JSON headers, returns the body", async () => {
    const fetchMock = mockFetch(jsonResponse(200, { status: "ok" }));

    const result = await apiFetch<{ status: string }>("/health");

    expect(result).toEqual({ status: "ok" });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/health");
    expect(init?.credentials).toBe("include");
    expect(new Headers(init?.headers).get("Content-Type")).toBe(
      "application/json",
    );
    expect(init?.body).toBeUndefined();
  });

  it("sends the body as JSON and keeps other options", async () => {
    const fetchMock = mockFetch(jsonResponse(201, { id: "abc" }));

    await apiFetch("/things", {
      method: "POST",
      body: { amount_cents: -1250 },
      headers: { "X-Extra": "1" },
    });

    const [, init] = fetchMock.mock.calls[0] ?? [];
    expect(init?.method).toBe("POST");
    expect(init?.body).toBe('{"amount_cents":-1250}');
    const headers = new Headers(init?.headers);
    expect(headers.get("X-Extra")).toBe("1");
    expect(headers.get("Content-Type")).toBe("application/json");
  });

  it("returns undefined for 204 No Content", async () => {
    mockFetch(new Response(null, { status: 204 }));

    await expect(apiFetch("/things/1", { method: "DELETE" })).resolves.toBe(
      undefined,
    );
  });

  it("throws ApiError with the API error shape", async () => {
    mockFetch(
      jsonResponse(400, {
        error: {
          code: "validation_failed",
          message: "amount_cents is required",
          fields: { amount_cents: "required" },
        },
      }),
    );

    const err = await catchApiError(apiFetch("/things", { method: "POST" }));

    expect(err.status).toBe(400);
    expect(err.code).toBe("validation_failed");
    expect(err.message).toBe("amount_cents is required");
    expect(err.fields).toEqual({ amount_cents: "required" });
  });

  it("defaults fields to an empty object when the API leaves them out", async () => {
    mockFetch(
      jsonResponse(404, { error: { code: "not_found", message: "not found" } }),
    );

    const err = await catchApiError(apiFetch("/things/1"));

    expect(err.status).toBe(404);
    expect(err.code).toBe("not_found");
    expect(err.fields).toEqual({});
  });

  it("throws ApiError for a non JSON error body", async () => {
    mockFetch(
      new Response("<html>502 Bad Gateway</html>", {
        status: 502,
        statusText: "Bad Gateway",
        headers: { "Content-Type": "text/html" },
      }),
    );

    const err = await catchApiError(apiFetch("/health"));

    expect(err.status).toBe(502);
    expect(err.code).toBe("unexpected_response");
    expect(err.message).toBe("Request failed with status 502 Bad Gateway.");
    expect(err.fields).toEqual({});
  });

  it("throws ApiError for JSON that is not the error shape", async () => {
    mockFetch(jsonResponse(500, { message: "boom" }));

    const err = await catchApiError(apiFetch("/health"));

    expect(err.status).toBe(500);
    expect(err.code).toBe("unexpected_response");
  });

  it("throws ApiError for an empty error body", async () => {
    mockFetch(new Response(null, { status: 500 }));

    const err = await catchApiError(apiFetch("/health"));

    expect(err.status).toBe(500);
    expect(err.code).toBe("unexpected_response");
  });

  it("throws ApiError when a success body is not JSON", async () => {
    mockFetch(new Response("ok", { status: 200 }));

    const err = await catchApiError(apiFetch("/health"));

    expect(err.status).toBe(200);
    expect(err.code).toBe("unexpected_response");
  });
});

describe("apiFetch 401 handling", () => {
  const unauthenticated = () =>
    jsonResponse(401, {
      error: { code: "unauthenticated", message: "authentication required" },
    });

  it("calls the unauthorized handler on a 401 and still throws", async () => {
    const handler = vi.fn();
    setUnauthorizedHandler(handler);
    mockFetch(unauthenticated());

    const err = await catchApiError(apiFetch("/accounts"));

    expect(err.status).toBe(401);
    expect(handler).toHaveBeenCalledTimes(1);
  });

  it.each(["/auth/me", "/auth/login", "/auth/logout"])(
    "leaves a 401 from %s to its caller",
    async (path) => {
      const handler = vi.fn();
      setUnauthorizedHandler(handler);
      mockFetch(unauthenticated());

      await catchApiError(apiFetch(path, { method: "POST" }));

      expect(handler).not.toHaveBeenCalled();
    },
  );

  it("does not call the handler for other errors", async () => {
    const handler = vi.fn();
    setUnauthorizedHandler(handler);
    mockFetch(
      jsonResponse(403, { error: { code: "forbidden", message: "forbidden" } }),
    );

    await catchApiError(apiFetch("/accounts"));

    expect(handler).not.toHaveBeenCalled();
  });

  it("works with no handler set", async () => {
    mockFetch(unauthenticated());

    const err = await catchApiError(apiFetch("/accounts"));

    expect(err.status).toBe(401);
  });
});
