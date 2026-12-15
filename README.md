# LifeManager

[![CI](https://github.com/DouglasOjeda/LifeManager/actions/workflows/ci.yml/badge.svg)](https://github.com/DouglasOjeda/LifeManager/actions/workflows/ci.yml)

Life Manager is a personal app for running a household's money and stuff. The first module is a budget: expenses and income entered by hand in a few taps, a yearly plan by category, and month and year views against that plan. Investments and asset maintenance come later. It is a Go API with a React PWA (installed on an iPhone home screen), backed by Postgres and deployed to AWS with Terraform.

## Prerequisites

- Go (the version pinned in `api/go.mod`; Go downloads it for you if yours is older)
- Node, the LTS version in `.nvmrc`
- Docker (for local Postgres)
- Terraform (for `infra/`)

Go tools (`sqlc`, `goose`, `golangci-lint`) are pinned in `api/go.mod` and run with `go tool <name>`, so they need no global install.

## Getting started

```
make help   # list every command
make dev    # API on :8080, web on :5173
```

See `CLAUDE.md` and `docs/` (`ARCHITECTURE.md`, `DESIGN.md`, `tickets/`) for how the app is built and planned.
