// The one API client. Every request goes through apiFetch so the base path,
// cookies and error shape are handled in a single place.

const API_BASE = "/api/v1";

let unauthorizedHandler: (() => void) | null = null;

/**
 * Sets what happens when the session is gone: any request answered with 401
 * calls this handler (and still throws). The auth guard registers one that
 * clears cached data and goes to /login. Pass null to remove it.
 *
 * Requests under /auth/ never call it: /auth/me treats a 401 as "logged
 * out", /auth/login as a wrong password, /auth/logout as already logged out.
 */
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

export class ApiError extends Error {
  readonly status: number;
  /**
   * One of the API's codes (see ARCHITECTURE.md "API conventions"):
   * validation_failed, unauthenticated, forbidden, not_found,
   * method_not_allowed, conflict, rate_limited, internal.
   * Or "unexpected_response" when the body was not the API's JSON shape
   * (a proxy error page, an empty body, a success body that was not JSON).
   */
  readonly code: string;
  readonly fields: Record<string, string>;

  constructor(
    status: number,
    code: string,
    message: string,
    fields: Record<string, string> = {},
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

export interface ApiFetchOptions extends Omit<RequestInit, "body"> {
  /** Sent as JSON. */
  body?: unknown;
}

/**
 * Calls the API at /api/v1 + path and returns the parsed JSON body.
 * Throws ApiError on any non 2xx response. A 401 also calls the handler from
 * setUnauthorizedHandler.
 */
export async function apiFetch<T>(
  path: string,
  options: ApiFetchOptions = {},
): Promise<T> {
  const { body, headers: extraHeaders, ...rest } = options;
  const headers = new Headers(extraHeaders);
  if (!headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const response = await fetch(API_BASE + path, {
    ...rest,
    credentials: "include",
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });

  const text = await response.text();

  if (!response.ok) {
    if (response.status === 401 && !path.startsWith("/auth/")) {
      unauthorizedHandler?.();
    }
    throw toApiError(response, text);
  }
  if (text === "") {
    // 204 No Content and other empty successes.
    return undefined as T;
  }
  try {
    return JSON.parse(text) as T;
  } catch {
    throw new ApiError(
      response.status,
      "unexpected_response",
      "The server sent a response that was not JSON.",
    );
  }
}

function toApiError(response: Response, text: string): ApiError {
  const parsed = parseErrorBody(text);
  if (parsed) {
    return new ApiError(
      response.status,
      parsed.code,
      parsed.message,
      parsed.fields,
    );
  }
  const statusText = response.statusText ? ` ${response.statusText}` : "";
  return new ApiError(
    response.status,
    "unexpected_response",
    `Request failed with status ${response.status}${statusText}.`,
  );
}

interface ErrorDetail {
  code: string;
  message: string;
  fields: Record<string, string>;
}

// Checks the body really is {"error": {"code", "message", "fields"?}} before
// trusting it, because a proxy or CDN can answer with anything.
function parseErrorBody(text: string): ErrorDetail | null {
  let value: unknown;
  try {
    value = JSON.parse(text);
  } catch {
    return null;
  }
  if (!isRecord(value) || !isRecord(value.error)) return null;

  const { code, message, fields } = value.error;
  if (typeof code !== "string" || typeof message !== "string") return null;

  const cleanFields: Record<string, string> = {};
  if (isRecord(fields)) {
    for (const [key, val] of Object.entries(fields)) {
      if (typeof val === "string") cleanFields[key] = val;
    }
  }
  return { code, message, fields: cleanFields };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
