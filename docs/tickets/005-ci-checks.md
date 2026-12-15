# 005: CI checks in GitHub Actions

**Depends on:** 003, 004
**Phase:** Foundation

## Goal

Every PR runs lint and tests for the API and web app automatically. Merging to `main` should only happen when CI is green.

## Scope

1. `.github/workflows/ci.yml`, triggers: `pull_request` and `push` to `main`.
2. Job `api` (ubuntu-latest):
   - Service container `postgres:17` on port 5433 with `lifemanager_test` db, health options.
   - `actions/setup-go` with `go-version-file: api/go.mod` and cache.
   - Steps: `go mod download`, `go tool sqlc diff` (fails if generated code is out of date with queries, which catches forgetting `make sqlc`), `go vet ./...`, `go tool golangci-lint run ./...`, `go test -race ./...` with `TEST_DATABASE_URL` set.
3. Job `web`: `actions/setup-node` with `node-version-file: .nvmrc` and npm cache, `npm ci`, `npm run lint`, `npx tsc -b`, `npm test -- --run`, `npm run build`.
4. Job `terraform` (added now, does little until ticket 014): `hashicorp/setup-terraform`, `terraform fmt -check -recursive infra/terraform`. Skip if the folder has no `.tf` files.
5. Concurrency group per branch so a new push cancels the old run.
6. Add `golangci-lint` config `api/.golangci.yml` with a sensible set: `errcheck`, `govet`, `staticcheck`, `unused`, `ineffassign`, `gosec`, `bodyclose`, `errorlint`, `revive`, `sqlclosecheck`.
7. README badge for CI.

## Notes from earlier tickets

- Type check with `npx tsc -b`, not `npx tsc --noEmit`: with the Vite template's project references, `--noEmit` on the root config checks nothing (see ticket 004 notes).
- From 004: `make lint-web` also runs `npx prettier --check .`, so the `web` job should run it too (or just run `make lint-web` and `make test-web`). Prettier uses its defaults (`web/.prettierrc.json` is `{}`); `npm run format` fixes everything.
- From 004: `.nvmrc` says Node 26, but 004 was built and tested locally on Node 22.18. If the `web` job fails only on Node 26, that is the first thing to check.

## Manual step for Douglas

In GitHub repo settings, add a branch protection rule (or ruleset) on `main`: require the `api`, `web` and `terraform` checks to pass before merging. Claude Code should describe these clicks in the PR description.

## Out of scope

Deploys (018).

## Acceptance criteria

- [ ] A PR shows three green checks.
- [ ] Changing a query in `db/queries` without running `make sqlc` makes CI fail on `sqlc diff`.
- [ ] A failing Go test or a TS type error fails CI.
- [ ] Runs finish in under 5 minutes.

## Test steps

Open the PR and watch the checks. Push a deliberate type error on a throwaway commit to confirm it fails, then revert it.
