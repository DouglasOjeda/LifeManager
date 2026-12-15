# 001: Repo scaffold and tooling

**Depends on:** none
**Phase:** Foundation

## Goal

Create the empty folder structure, tool pinning and Makefile so every later ticket has a place to put code and one way to run things.

## Context

Read `docs/ARCHITECTURE.md` sections "Stack" and "Repository layout". The repo currently has only `README.md`, `CLAUDE.md` and `docs/`.

## Scope

1. Create `api/` as a Go module `github.com/DouglasOjeda/LifeManager/api` using the current stable Go version. Check https://go.dev/dl for the latest and pin it with the `go` and `toolchain` lines in `go.mod`.
2. Add Go tools with the `tool` directive (Go 1.24+): `go get -tool github.com/sqlc-dev/sqlc/cmd/sqlc@latest`, `go get -tool github.com/pressly/goose/v3/cmd/goose@latest`, `go get -tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`. Verify each works with `go tool <name> --version` (or `version`).
3. Create `api/cmd/server/main.go` that prints "lifemanager api" and exits. Just enough to compile.
4. Create `web/` with `npm create vite@latest web -- --template react-ts`. Keep the default page for now. Use the current Node LTS and write it to `.nvmrc` at the repo root.
5. Create empty folders with a `.gitkeep`: `infra/terraform/bootstrap`, `infra/terraform/modules`, `infra/terraform/envs/prod`.
6. Root files:
   - `.gitignore` covering Go binaries, `node_modules`, `dist`, `.env`, `*.tfstate*`, `.terraform/`, `.DS_Store`, coverage output.
   - `.editorconfig` (2 spaces default, tabs for Go and Makefile, LF line endings).
   - `.env.example` (empty for now except a comment explaining copy to `.env`).
   - `Makefile` with these targets, each with a `## description` comment and a `help` target that prints them:
     - `help`, `dev`, `api`, `web`, `test`, `test-api`, `test-web`, `lint`, `lint-api`, `lint-web`, `build`.
     - Targets that depend on later tickets (`db-up`, `migrate`, `sqlc`) can be stubs that print "added in ticket 002".
     - `dev` runs `api` and `web` together (use `make -j2 api web`).
7. Update `README.md`: one paragraph on what the app is, prerequisites (Go, Node, Docker, Terraform), and "see CLAUDE.md and docs/".

## Out of scope

Any real API or UI code, Docker, database, CI.

## Files

```
.gitignore  .editorconfig  .env.example  .nvmrc  Makefile  README.md
api/go.mod  api/go.sum  api/cmd/server/main.go
web/ (Vite template)
infra/terraform/{bootstrap,modules,envs/prod}/.gitkeep
```

## Acceptance criteria

- [ ] `cd api && go build ./...` succeeds.
- [ ] `cd api && go tool sqlc version`, `go tool goose --version` and `go tool golangci-lint --version` all work without any global install.
- [ ] `cd web && npm ci && npm run build` succeeds.
- [ ] `make help` lists every target with a description.
- [ ] `make web` starts Vite on port 5173.
- [ ] No secrets or `.env` committed.

## Test steps

```
make help
cd api && go build ./... && go tool sqlc version
cd ../web && npm ci && npm run build
```
