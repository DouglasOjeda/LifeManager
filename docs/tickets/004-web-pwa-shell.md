# 004: React PWA shell with module registry

**Depends on:** 001
**Phase:** Foundation

## Goal

Turn the Vite template into the Life Manager shell: layout with navigation built from a module registry, a placeholder Budget module, TanStack Query, Tailwind, an API client, and installable PWA basics. Can be done in parallel with 002 and 003.

## Context

ARCHITECTURE.md: "Core vs modules" (rule 4), "Frontend conventions", "Data rules" (money). The main device is an iPhone, so design mobile first.

## Scope

1. **Dependencies:** `react-router` (v7, data router mode via `createBrowserRouter`), `@tanstack/react-query` (+ devtools in dev only), `tailwindcss` (v4 with `@tailwindcss/vite`), `react-hook-form`, `zod`, `@hookform/resolvers`, `vite-plugin-pwa`. Dev: `vitest`, `@testing-library/react`, `@testing-library/user-event`, `jsdom`, `oxlint` (already in the Vite template; keep `.oxlintrc.json` with the `react`, `typescript` and `oxc` plugins and add `"typescript/no-explicit-any": "error"`), `prettier`. We use oxlint, not ESLint, because typescript-eslint does not support TypeScript 7 yet (decided in ticket 001).
2. **TS config:** `strict: true`, `noUncheckedIndexedAccess: true`, path alias `@/` to `src/`.
3. **Vite config:** dev server proxy `/api` to `http://localhost:8080`. Set `changeOrigin: false` so the Origin header stays `http://localhost:5173` (matches `APP_ORIGIN`).
4. **Module registry** `src/app/modules.ts`:
   ```ts
   export interface ModuleDefinition {
     id: string;            // "budget"
     name: string;          // "Budget"
     icon: ReactNode;       // simple inline SVG
     basePath: string;      // "/budget"
     routes: RouteObject[]; // children under basePath
     nav: { label: string; path: string }[]; // sub nav inside the module
     enabled: boolean;
   }
   export const modules: ModuleDefinition[] = [budgetModule];
   ```
   Investments and Assets are listed with `enabled: false` and show as "Coming soon" in the nav (greyed out). This makes the modular design visible from day one.
5. **Layout** `src/app/Layout.tsx`:
   - Mobile: bottom tab bar with Home + one tab per enabled module + Settings. Respect iPhone safe areas (`env(safe-area-inset-bottom)`).
   - Desktop (>= 768px): left sidebar with the same items.
   - Top bar with the current page title.
6. **Routes:** `/` Home (placeholder "Welcome"), `/budget/*` from the budget module (one placeholder page "Budget coming soon"), `/settings` placeholder, `*` not found page.
7. **API client** `src/core/api/client.ts`: `apiFetch<T>(path, options)` that prefixes `/api/v1`, sends `credentials: "include"` and `Content-Type: application/json`, parses JSON, throws `ApiError { status, code, message, fields }` on non 2xx using the error shape from ARCHITECTURE.md. Unit test it with a mocked `fetch`.
8. **Query client** `src/app/queryClient.ts`: `staleTime` 30s, `retry` 1 for queries and 0 for mutations, no retry on 4xx.
9. **Money utilities** `src/lib/money.ts` (needed early, many tickets use it):
   - `formatCents(cents: number): string` returns `$1,234.56`, `-$12.00`. Uses `Intl.NumberFormat("en-US", {style: "currency", currency: "USD"})` on `cents / 100` (division for display only is fine).
   - `parseDollarsToCents(input: string): number | null`. Accepts `12`, `12.5`, `12.50`, `$1,234.56`, `-4.20`, `(4.20)` as negative. Rejects more than 2 decimals, letters, empty. Must work on the string (split on `.`), never `parseFloat(x) * 100` (that gives `1.15 * 100 = 114.99999`).
   - Thorough Vitest tests, including `0.1`, `1.15`, `19.99`, `1000000`, negatives, junk.
10. **PWA:**
    - `vite-plugin-pwa` with `registerType: "autoUpdate"`, manifest name "Life Manager", short name "Life", `display: "standalone"`, theme and background colors, `start_url: "/"`.
    - Workbox `navigateFallback: "/index.html"` and `navigateFallbackDenylist: [/^\/api\//]`. Runtime caching: none for `/api`. Precache app assets only.
    - Icons: generate simple placeholder PNGs (192, 512, maskable 512, and `apple-touch-icon.png` 180x180) into `public/`. A plain colored square with "LM" is fine.
    - `index.html`: `<meta name="apple-mobile-web-app-capable" content="yes">`, `apple-mobile-web-app-status-bar-style`, `apple-touch-icon` link, `viewport-fit=cover`.
11. Makefile: `web` runs `npm run dev`, `test-web` runs `npm test -- --run`, `lint-web` runs `oxlint` (via `npm run lint`) + `tsc -b` + `prettier --check`.
12. Delete `web/README.md` (leftover Vite template text).

## Notes from earlier tickets

- **Type check with `tsc -b`, never `tsc --noEmit`** (found in the 001 review). The Vite template's root `tsconfig.json` has `"files": []` and only project references, so plain `tsc --noEmit` checks nothing: a deliberate type error exited 0. `tsc -b` follows the references and catches it, and both `tsconfig.app.json` and `tsconfig.node.json` already set `noEmit: true`. Step 11 above and ticket 005 are already updated.
- The linter is oxlint, not ESLint (decided in 001): typescript-eslint does not support TypeScript 7 yet.

## Out of scope

Login (009). Real budget screens. Dark mode (nice later, not now).

## Acceptance criteria

- [ ] `make web` shows the shell with Home, Budget, Settings and greyed out Investments/Assets.
- [ ] At 390px width the bottom tab bar shows and nothing overflows horizontally. At 1024px the sidebar shows.
- [ ] Adding a new module means creating a folder and one line in `modules.ts`, nothing else.
- [ ] `money.ts` tests pass, including `parseDollarsToCents("1.15") === 115` and `parseDollarsToCents("1.155") === null`.
- [ ] `apiFetch` tests cover success, error JSON shape, and a non JSON error body.
- [ ] `npm run build` produces `dist/manifest.webmanifest` and a service worker, and the service worker config denies `/api/`.
- [ ] Lighthouse (Chrome devtools) PWA "installable" check passes on `npm run preview`.

## Test steps

```
cd web && npm ci && npm test -- --run && npm run lint && npm run build && npm run preview
```
