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
cp .env.example .env
make db-up && make migrate
make lmctl args="create-user --email you@example.com --name Douglas --household Ojeda"
make dev    # API on :8080, web on :5173
```

`create-user` asks for the password twice (12 to 128 characters) and creates the household with you as its owner. There is no signup page: users, households, roles, password resets and disabling a user all go through `lmctl`. Run `make lmctl args=help` for every command, and `make help` for every make target.

Open http://localhost:5173 and log in with that email and password.

## Testing on your phone

The dev server also listens on your LAN (Vite prints a `Network:` address when it starts), so the app can be tried on a phone on the same Wi-Fi.

1. In `.env`, set `APP_ORIGIN=http://<lan-ip>:5173`, using the address Vite printed.
2. Restart `make dev` (the API reads `APP_ORIGIN` at startup).
3. On the phone, open `http://<lan-ip>:5173` and log in.

The session cookie works over plain http because the API only marks it `Secure` when `APP_ORIGIN` is https. `APP_ORIGIN` must match the address in the browser exactly: while it holds the LAN address, logging in from `http://localhost:5173` on the laptop fails the CSRF check, so switch it back when you are done.

Ten wrong passwords in 15 minutes lock out that email and that phone's IP. The limit lives in memory, so restarting the API clears it.

See `CLAUDE.md` and `docs/` (`ARCHITECTURE.md`, `DESIGN.md`, `tickets/`) for how the app is built and planned.
