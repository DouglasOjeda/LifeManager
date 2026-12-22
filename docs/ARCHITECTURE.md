# Life Manager Architecture

This is the source of truth for how the app is built. `docs/DESIGN.md` covers what the budget module looks like and how it behaves. Tickets in `docs/tickets/` refer back to this file. If a ticket and this file disagree, this file wins unless the ticket says it is changing a rule here (and then the ticket must update this file too).

## What the app is

A personal life management app for one household (Douglas and Rayna). It is a "mother" shell that hosts modules:

| Module | Status | What it does |
| --- | --- | --- |
| Budget | Iteration 1 | Hand entered expenses and income, yearly plan, month and year views, recurring expenses |
| Investments | Later | Holdings, contributions, performance |
| Assets | Later | House, car and other assets, maintenance schedules and history |

Douglas enters all data. Rayna may get a read only view later. The data model supports this from day one with households and roles.

## Stack

| Layer | Choice | Notes |
| --- | --- | --- |
| Backend | Go (current stable, pinned in `go.mod`) | `net/http` + `chi` router. No web framework. |
| DB access | `pgx/v5` + `sqlc` | Write SQL by hand, sqlc generates typed Go. No ORM. |
| Migrations | `goose` | Plain `.sql` migrations, embedded into the Go binary. |
| Database | PostgreSQL 17 | Local via docker compose, prod via AWS RDS. |
| Frontend | React + Vite + TypeScript | Strict TS. |
| Data fetching | TanStack Query | All server state goes through it. No Redux. |
| Routing | React Router (data router) | |
| Styling | Tailwind CSS | Mobile first. The main device is an iPhone. |
| PWA | `vite-plugin-pwa` | Installable to the iPhone home screen. No App Store. |
| Auth | Email + password, server side sessions in a cookie | argon2id hashes. No JWT. |
| Infra | Terraform on AWS | See "Deployment" below. |
| CI/CD | GitHub Actions | OIDC into AWS, no long lived AWS keys in GitHub. |

Go tools (`sqlc`, `goose`, `golangci-lint`) are pinned with the `tool` directive in `api/go.mod` and run with `go tool <name>`. Nobody should need a global install other than Go, Node, Docker and Terraform.

## Repository layout

```
/
├── CLAUDE.md                  Conventions for Claude Code (read first)
├── Makefile                   One entry point for common commands
├── docker-compose.yml         Local Postgres (and test Postgres)
├── docs/
│   ├── ARCHITECTURE.md        This file
│   ├── DESIGN.md              Budget screens and rules
│   └── tickets/               Iteration plans, one file per ticket
├── api/                       Go backend (module: github.com/DouglasOjeda/LifeManager/api)
│   ├── cmd/
│   │   ├── server/            HTTP server entry point (also `server migrate`)
│   │   └── lmctl/             Admin CLI (create user, household, add member)
│   ├── db/
│   │   ├── migrations/        goose SQL files: 00001_init.sql ...
│   │   ├── queries/           sqlc query files, one per table group
│   │   └── embed.go           embeds migrations into the binary
│   ├── internal/
│   │   ├── platform/          Cross cutting: config, logging, db pool, httpx helpers, clock, testutil
│   │   ├── store/             sqlc generated code (do not edit by hand)
│   │   ├── core/              Shared by all modules
│   │   │   ├── auth/          users, sessions, login, middleware
│   │   │   ├── household/     households, members, roles
│   │   │   ├── accounts/      accounts as labels (checking, credit card, cash)
│   │   │   └── categories/    fixed parents + user subcategories
│   │   └── modules/
│   │       └── budget/
│   │           ├── transactions/  expenses and income
│   │           ├── plan/          yearly plan amounts
│   │           ├── overview/      month and year aggregates
│   │           └── recurring/     recurring rules and occurrences
│   ├── sqlc.yaml
│   └── Dockerfile
├── web/                       React frontend
│   ├── src/
│   │   ├── app/               Shell: layout, nav, router, module registry
│   │   ├── core/              api client, auth, accounts, categories, shared UI
│   │   ├── modules/budget/    Budget screens and hooks
│   │   └── lib/               money formatting, dates, small utils
│   └── public/                PWA icons
└── infra/terraform/
    ├── bootstrap/             One time: state bucket, budget, hosted zone (local state)
    ├── modules/               network, database, compute, frontend, github_oidc, monitoring, backups
    └── envs/prod/             Wires modules together for the one real environment
```

## Core vs modules

Anything more than one module will need lives in `core`. Today that is: users, auth, households, roles, financial accounts, categories. Later it will include attachments (receipts, documents) and notifications.

Rules:

1. `core` never imports from `modules`.
2. A module may import from `core` and `platform`, never from another module. If two modules need the same thing, move it to `core`.
3. Each backend module exposes one function that returns its routes:
   ```go
   // internal/modules/budget/routes.go
   func Routes(d Deps) chi.Router
   ```
   `cmd/server` mounts it at `/api/v1/budget`. Core routes live at `/api/v1/...` directly (`/api/v1/auth`, `/api/v1/accounts`, `/api/v1/categories`).
4. Each frontend module exports a `ModuleDefinition` (see `web/src/app/modules.ts`) with id, display name, icon, base path, routes and nav items. The shell builds nav and routes from the registry. Adding a module is: write the module folder, add one line to the registry.
5. Database tables owned by a module are prefixed with nothing special, but their migrations are named with the module, for example `00012_budget_transactions.sql`, so ownership is clear.

## Data rules

**Money.** Always integer cents in a `BIGINT` column named `*_cents`. Never `float`, never `numeric` in Go structs, never JS `number` math on dollars. In Go use `int64`. In TypeScript use `number` holding cents (safe up to 9 quadrillion cents) and only convert to dollars for display with `formatCents()` in `web/src/lib/money.ts`. Parsing user input goes through `parseDollarsToCents()`, which works on the string, not on a float.

**Sign convention.** On transactions, negative means money left the account (spending, payment out), positive means money came in (paycheck, refund). This holds for every account type, including credit cards: a purchase on a credit card is negative, a payment to the card is positive.

**Currency.** USD only in iteration 1. `financial_accounts.currency` is `CHAR(3) DEFAULT 'USD'` so we are not boxed in later.

**IDs.** `UUID` primary keys with `DEFAULT gen_random_uuid()`. Never expose sequential integers. In Go, sqlc maps `uuid` to `github.com/google/uuid.UUID` and a nullable `uuid` to `uuid.NullUUID` (overrides in `api/sqlc.yaml`). Not `pgtype.UUID`.

**Time.** Timestamps are `TIMESTAMPTZ`, stored in UTC. Calendar dates with no time (expense date, recurring due date) are `DATE`. Plans are stored by `year` + `month` numbers. "Today" is computed in `APP_TIMEZONE` (default `America/Chicago`) through an injectable clock so tests can fix the date.

**Tenancy.** Every row of user data has a `household_id UUID NOT NULL REFERENCES households(id)`. Every query that reads or writes user data filters by `household_id`, and the household id comes from the session, never from the request body or URL. This is the single most important security rule in the app. Tests must cover it (see "Testing").

**Audit columns.** Every user data table has `created_at TIMESTAMPTZ NOT NULL DEFAULT now()` and `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`. `updated_at` is set by the query on update (no triggers). Tables where it matters also have `created_by UUID REFERENCES users(id)`.

**Categories.** Two levels only. Parents are seeded and fixed (renamable, never created or deleted by users); every expense, plan amount and recurring rule points at a subcategory. See DESIGN.md.

**Accounts.** Labels only in iteration 1: no balances. See DESIGN.md "Accounts: labels only, on purpose".

**Deletes.** Accounts and categories are archived (`archived_at TIMESTAMPTZ NULL`), not deleted, because transactions point at them. Transactions are hard deleted.

**Household foreign keys.** Tables that only control access (`household_members`, `sessions`) use `ON DELETE CASCADE` on `household_id`. Tables that hold user data (accounts, categories, transactions, plans, recurring) do not, so deleting a household fails instead of silently wiping financial history.

**Same household references.** A user data row that points at another user data row (a transaction at its category and account, a plan at its subcategory) uses a composite foreign key, `FOREIGN KEY (household_id, category_id) REFERENCES categories(household_id, id)`, so the database itself refuses a reference into another household. The target table needs `UNIQUE (household_id, id)`; `categories`, `financial_accounts`, `transactions`, `recurring_rules` and `recurring_occurrences` have it. When such a key uses `ON DELETE SET NULL`, give it the column list (`ON DELETE SET NULL (transaction_id)`) so Postgres does not also try to null `household_id`.

## Households and roles

```
users ──< household_members >── households
              role: owner | editor | viewer
```

| Role | Can read | Can write | Can manage members |
| --- | --- | --- | --- |
| owner | yes | yes | yes |
| editor | yes | yes | no |
| viewer | yes | no | no |

Douglas is `owner`. Rayna, when added, will be `viewer` (or `editor` if that changes). A user belongs to exactly one household in iteration 1. The schema allows many, but the session simply picks the first membership. Do not build household switching yet.

There is no public signup. Users and households are created with the `lmctl` admin CLI. This removes a whole class of security problems for a two person app.

## API conventions

- Base path `/api/v1`. JSON in and out. JSON field names are `snake_case`.
- Success: return the resource directly (`{...}`) or for lists `{"items": [...], "next_cursor": "..."}`.
- Errors always look like:
  ```json
  {"error": {"code": "validation_failed", "message": "amount_cents is required", "fields": {"amount_cents": "required"}}}
  ```
  Codes: `validation_failed` (400), `unauthenticated` (401), `forbidden` (403), `not_found` (404), `method_not_allowed` (405), `conflict` (409), `rate_limited` (429), `internal` (500). Never leak SQL errors or stack traces to the client; log them.
- Not found vs forbidden: a resource in another household returns `404`, not `403`, so ids cannot be probed.
- Pagination: keyset (cursor) for transactions. `limit` defaults to 50, max 200. Cursor is an opaque base64 string.
- Handlers are thin: decode, validate, call a service function, encode. Business logic lives in a service struct per package, which takes `*store.Queries` (or a tx) and is unit testable.
- Validation lives in the service layer and returns a typed `ValidationError` that `httpx` turns into a 400.
- Every write endpoint requires role `owner` or `editor` via middleware `RequireRole(...)`.

## Auth and security

- Passwords: argon2id (`golang.org/x/crypto/argon2`) with a random 16 byte salt, stored in PHC string format. Minimum length 12.
- Sessions: 32 random bytes, base64url, sent in cookie `lm_session` (`HttpOnly`, `Secure` in prod, `SameSite=Lax`, `Path=/`). The DB stores only `sha256(token)`. 30 day lifetime, sliding: extend on use when less than 15 days remain.
- CSRF: every non GET request must have an `Origin` header matching `APP_ORIGIN`. Combined with `SameSite=Lax` this is enough for this app.
- Login rate limit: in memory, per IP and per email, 10 attempts per 15 minutes. Fine because there is one server. An IPv4 address counts on its own; an IPv6 address counts as its /64 (`ipLimitKey`), because one network gets a whole /64 and phones and laptops rotate addresses inside it. In prod the client IP is the second entry from the right in `X-Forwarded-For` (CloudFront appends the viewer, Caddy appends the CloudFront edge); locally it is the TCP peer. Never trust the leftmost entry, which the client controls.
- Same origin in prod: CloudFront serves the web app and forwards `/api/*` to the Go server, so no CORS is needed in prod. Locally Vite proxies `/api` to `localhost:8080`, so no CORS there either.
- Security headers set by the Go server on API responses: `X-Content-Type-Options: nosniff`, `Cache-Control: no-store`.
- Secrets never go in the repo. Local uses `.env` (gitignored, with `.env.example` committed). Prod uses AWS Secrets Manager.

## Frontend conventions

- Folder per feature with `api.ts` (TanStack Query hooks), `components/`, and route components.
- One API client in `web/src/core/api/client.ts`: `fetch` wrapper that sends `credentials: "include"`, parses the error shape above into an `ApiError`, and on 401 sends the user to `/login`.
- Query keys are built from helpers in each feature's `api.ts`, for example `transactionKeys.list(filters)`. Mutations invalidate the right keys.
- Forms: React Hook Form + Zod. Zod schemas mirror the API validation.
- Mobile first. Every screen must be usable one handed on an iPhone. Tap targets at least 44px. Test at 390px wide.
- The service worker caches the app shell only. It must never cache `/api/*` responses (financial data should not sit in a cache, and stale balances are worse than a spinner).

## Testing

- Go unit tests next to the code (`*_test.go`), table driven.
- Go integration tests hit a real Postgres (the `db_test` service in docker compose, port 5433). `platform/testutil` gives each test a fresh schema with migrations applied, and helpers to create a household + user + session. Never mock the database. Because test schemas come and go, Postgres extensions are always created `WITH SCHEMA public` (for example `CREATE EXTENSION IF NOT EXISTS citext WITH SCHEMA public;`), and test connections use `search_path = test_<id>, public`.
- Every endpoint that touches user data gets a test proving a user in household A cannot read or change household B's data.
- Web: Vitest + Testing Library for components and utilities. `money.ts` must have thorough tests.
- `make test` runs everything. CI (`.github/workflows/ci.yml`) runs the same checks as `make lint test`, plus `sqlc diff` (generated code matches the queries) and Go tests with `-race`.

## Local development

```
make db-up        # start Postgres in docker
make migrate      # apply migrations
make dev          # run API (8080) and web (5173) with hot reload
make sqlc         # regenerate store/ after editing queries/
make test         # all tests
make lint         # all linters
```

`lmctl` creates the first user: `make lmctl args="create-user --email you@example.com --name Douglas --household Ojeda"` (role defaults to `owner`).

## Deployment (AWS)

```
               iPhone / browser
                     │  https://app.<domain>
                     ▼
              ┌─────────────┐
              │ CloudFront  │  TLS cert from ACM, one distribution
              └──┬───────┬──┘
     default (/*)│       │ /api/*
                 ▼       ▼
         ┌────────┐   ┌──────────────────────────┐
         │   S3   │   │ EC2 (public subnet)      │
         │ (web)  │   │  Caddy :443 (Let's Encrypt for api.<domain>)
         └────────┘   │  └─> Go container :8080  │
                      └────────────┬─────────────┘
                                   │ 5432, SG to SG only
                                   ▼
                      ┌──────────────────────────┐
                      │ RDS Postgres (private)   │
                      └──────────────────────────┘
   ECR (images) · Secrets Manager (DB creds) · SSM (deploys, shell access)
   AWS Budgets (billing alarm) · GitHub Actions via OIDC
   CloudWatch Logs + alarms → SNS email · weekly pg_dump → S3 (backups bucket)
```

Key choices and why:

- **One EC2 instance, no load balancer.** An ALB costs around $16+/month before traffic. One `t4g.small` is plenty for two users. Fargate + ALB is a planned later learning step.
- **No NAT gateway.** A NAT gateway costs around $32+/month. EC2 sits in a public subnet with a locked down security group, so it can reach ECR and Secrets Manager directly. RDS sits in private subnets and never needs the internet.
- **CloudFront in front of both.** Gives one origin (`app.<domain>`) for the web and the API, so cookies are simple and there is no CORS. CloudFront adds a secret header (`X-Origin-Verify`) when forwarding to EC2, and the Go server rejects `/api` requests without it, so people cannot skip CloudFront.
- **No SSH.** No key pairs, port 22 closed. Shell access and deploys go through SSM.
- **Port 443 on EC2 accepts CloudFront only** (AWS managed prefix list), with the `X-Origin-Verify` header as the second layer.
- **Ops.** Container logs go to CloudWatch Logs (30 days). Alarms on EC2, RDS, app errors, background job failures and an external health check email through SNS. Data has two copies: RDS automated backups (7 days, point in time) and a weekly `pg_dump` to a versioned S3 bucket (1 year). See `docs/runbooks/operations.md`.
- **Terraform state** in an S3 bucket with native S3 locking (`use_lockfile = true`), created once by `infra/terraform/bootstrap`.
- **A domain is required** (registered at Porkbun, roughly $11 to $15/year for a `.com`; DNS is a Route 53 hosted zone created by `bootstrap`, and Porkbun points to its name servers). HTTPS is required for secure cookies and for the PWA install on iPhone.

Rough monthly cost once running: EC2 t4g.small ~$12, RDS db.t4g.micro ~$12 to $15, public IPv4 ~$4, Route 53 zone $0.50, the rest pennies. Expect roughly $30/month. Check the AWS Pricing Calculator before applying because prices change.

## Out of scope for iteration 1

CSV import and bank sync (manual entry is the point), account balances and transfers, budget rollover, split transactions, weekly/biweekly recurring, multi currency, attachments/receipts, text search, charts, household switching, invites by email, password reset by email (reset with `lmctl` instead), offline writes.
