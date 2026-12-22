# CLAUDE.md

Personal life management app (budget first, investments and asset maintenance later). Go API, React PWA, Postgres, deployed to AWS with Terraform.

## Read before working

1. `docs/ARCHITECTURE.md` is the source of truth for structure and rules.
   `docs/DESIGN.md` is the source of truth for budget screens and behavior (what the user sees).
2. Work is planned as tickets in `docs/tickets/`. `docs/tickets/README.md` lists them in order with dependencies. When asked to "do ticket N", read that ticket file fully and do only what it says.
3. If a ticket conflicts with ARCHITECTURE.md, stop and ask, unless the ticket explicitly says it changes the architecture (then update ARCHITECTURE.md in the same PR).

## Ticket workflow

- One ticket = one branch = one PR. Branch name `ticket/NNN-short-name`.
- Check that the ticket's dependencies are done before starting (look for their code, not just the index).
- Respect "Out of scope". Do not add features, refactors or libraries the ticket did not ask for. Note good ideas in the PR description instead.
- Every acceptance criterion must be true before the PR is opened. Run the ticket's test steps and paste the results in the PR description.
- When done, tick the ticket's box in `docs/tickets/README.md` in the same PR.
- Follow ups found along the way (review feedback, gaps a later ticket must handle) go into that later ticket's md file under "Notes from earlier tickets", in the same PR. If no ticket fits, add them to `docs/BACKLOG.md`. Do not keep them in Claude's memory; the ticket files and the backlog are the record. Before starting a ticket, read its notes section.

## Hard rules

- Money is integer cents (`int64` / `BIGINT` `*_cents`). Never floats for money. Negative = money out, positive = money in.
- Every query on user data filters by `household_id` taken from the session. Every new endpoint gets a cross household test.
- No ORM. SQL lives in `api/db/queries/*.sql`, then run `make sqlc`. Never edit `api/internal/store/` by hand.
- Schema changes only through new goose migrations in `api/db/migrations/`. Never edit a migration that has been merged.
- `core` never imports `modules`. Modules never import each other.
- No secrets in the repo. Add new config to `.env.example` and `platform/config`.
- The service worker never caches `/api/*`.
- Fast expense entry is the top UX priority. Do not add steps or required fields to quick add.
- Parent categories are fixed. Never add an API or UI path that creates or deletes a parent.
- Terraform: never run `terraform apply` yourself. Run `fmt`, `validate` and `plan`, and leave apply to Douglas.

## Commands

```
make help         list every target with a description
make db-up        start local Postgres (docker compose)
make migrate      apply migrations to local DB
make dev          API on :8080, web on :5173
make sqlc         regenerate api/internal/store
make migration name=foo   new goose migration (sequential number)
make test         all tests (needs make db-up)
make lint         golangci-lint, oxlint, tsc, terraform fmt check
```

## Style

- Go: `gofmt`, small packages, errors wrapped with `fmt.Errorf("doing x: %w", err)`, `log/slog` for logs, context first argument.
- TS: strict mode, no `any`, function components, hooks for data.
- Writing for Douglas (PR descriptions, docs): plain and direct. Avoid hyphens and dashes in prose where a plain word works.
