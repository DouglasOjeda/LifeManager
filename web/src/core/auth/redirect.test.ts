import { describe, expect, it } from "vitest";
import { loginPath, safeNext } from "./redirect";

describe("loginPath", () => {
  it.each([
    [undefined, "/login"],
    ["", "/login"],
    ["/", "/login"],
    ["/budget", "/login?next=/budget"],
    ["/budget/2026/12", "/login?next=/budget/2026/12"],
    [
      "/budget?month=2026-12&x=1",
      "/login?next=/budget%3Fmonth%3D2026-12%26x%3D1",
    ],
  ])("loginPath(%j) is %s", (next, want) => {
    expect(loginPath(next)).toBe(want);
  });

  it("round trips through safeNext", () => {
    const next = "/budget?month=2026-12&x=1";
    const params = new URLSearchParams(loginPath(next).split("?")[1]);
    expect(safeNext(params.get("next"))).toBe(next);
  });
});

describe("safeNext", () => {
  it.each([
    ["/budget", "/budget"],
    ["/budget?month=2026-12", "/budget?month=2026-12"],
    ["/settings", "/settings"],
    ["/loginx", "/loginx"],
  ])("keeps the app path %s", (next, want) => {
    expect(safeNext(next)).toBe(want);
  });

  it.each([
    [null],
    [""],
    ["budget"],
    ["https://evil.example"],
    ["//evil.example"],
    ["/\\evil.example"],
    ["javascript:alert(1)"],
    ["/login"],
    ["/login?next=/budget"],
  ])("falls back to / for %j", (next) => {
    expect(safeNext(next)).toBe("/");
  });
});
