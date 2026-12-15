# 009: Login screen and protected routes

**Depends on:** 004, 007
**Phase:** Core

## Goal

A login page, a logged in state that the whole app can read, protected routes, and logout. After this ticket Douglas can log in locally on his phone browser (via LAN) and see the shell.

## Context

ARCHITECTURE.md: "Frontend conventions". API from ticket 007.

## Scope

1. `src/core/auth/api.ts`:
   - `useMe()` query on `GET /auth/me`, key `["auth","me"]`. A 401 means "not logged in" and should resolve to `null`, not throw.
   - `useLogin()` mutation: on success, set the `["auth","me"]` query data from the response and navigate to the `?next=` param or `/`.
   - `useLogout()` mutation: on success, `queryClient.clear()` (drop all cached financial data) and go to `/login`.
2. `src/core/auth/LoginPage.tsx`: email + password with React Hook Form + Zod, show API error message under the form, disable the button while pending, `autoComplete="username"` and `"current-password"` so iPhone password autofill works. Centered card, works at 390px.
3. Route guard: a `RequireAuth` layout route (or loader) that wraps every route except `/login`. While `useMe` loads, show a full screen spinner. If `null`, redirect to `/login?next=<current path>`. If logged in and on `/login`, redirect to `/`.
4. `apiFetch` 401 handling: on 401 from any request other than `/auth/me` and `/auth/login`, clear the query cache and redirect to `/login`.
5. Show the user's display name and household name in Settings, with a Logout button. Viewer role: show a small "Read only" badge in the top bar.
6. `src/core/auth/usePermissions.ts`: `const { canWrite } = usePermissions()` from the `me` role. Later tickets hide add/edit buttons with it. The API still enforces it; this is just UX.
7. For testing on the phone locally: Vite `server.host: true` so it is reachable on the LAN. Note: cookies on `http://<lan-ip>:5173` work because `Secure` is only set for https origins, but `APP_ORIGIN` must match. Document in README: set `APP_ORIGIN=http://<lan-ip>:5173` in `.env` to test from the phone.

## Notes from earlier tickets

- From 004: all routes live in `web/src/app/routes.tsx`, with one root route that renders `Layout` and holds Home, the enabled modules, Settings and `*`. Wrap that root route with `RequireAuth` and add `/login` as a sibling outside `Layout`.
- From 004: `web/src/app/Layout.test.tsx` renders `createMemoryRouter(routes)` with no API. Once the guard is in, those tests need `fetch` stubbed so `/auth/me` returns a user, or they will all redirect to `/login`.
- From 004: `apiFetch` throws `ApiError` with `code: "unexpected_response"` when the body is not the API's JSON error shape (proxy error page, empty body). A network failure is not wrapped: `fetch` rejects with a `TypeError`. The 401 redirect in step 4 can check `err.status === 401`.
- **From 007, API behavior the UI sees.** Login and `/me` return the same body: `{"user":{"id","email","display_name"},"household":{"id","name","role"}}`. Failed login: 401 `unauthenticated`, message "invalid email or password" (show it). Too many failures: 429 `rate_limited`, message "too many failed login attempts, try again later". A user with no household: 403 `forbidden`. Empty email or password: 400 `validation_failed` with `fields`.
- **From 007:** `POST /auth/logout` requires a live session, so it answers 401 when the session already expired. Treat a 401 from logout as logged out (clear the cache and go to `/login`), not as an error.
- **From 007:** the login limit counts failures per email and per IP (10 per 15 minutes each). On the LAN phone setup every request comes from the phone's IP, so fat fingering the password ten times locks that phone out for 15 minutes; restart the API to clear it (the limiter is in memory).

## Out of scope

Password reset UI, signup UI, household switcher.

## Acceptance criteria

- [ ] Visiting `/budget` logged out redirects to `/login?next=/budget`, and after login lands on `/budget`.
- [ ] Wrong password shows "invalid email or password".
- [ ] Logout clears cached data (check React Query devtools) and returns to `/login`.
- [ ] Refreshing the page while logged in stays logged in.
- [ ] Vitest tests for the login form (validation and error display) and the route guard redirect.
- [ ] iPhone Safari offers to fill the saved password.

## Test steps

```
make dev
# Log in with the user created by lmctl, refresh, navigate, log out.
make test-web
```
