# 008: lmctl admin CLI

**Depends on:** 007
**Phase:** Core

## Goal

A small admin command line tool to create users and households, add members, reset passwords and disable users. This replaces signup, invites and password reset emails for iteration 1. The same binary will run in prod over SSM (ticket 019).

## Scope

1. `api/cmd/lmctl/main.go` using only the standard `flag` package (subcommands via `os.Args[1]`). Reads `DATABASE_URL` from env.
2. Subcommands:
   | Command | Flags | Does |
   | --- | --- | --- |
   | `create-user` | `--email`, `--name`, `--household` (name, creates new) or `--household-id` (existing), `--role` (default `owner`) | Creates user + membership. Prompts for the password twice on the terminal without echo (`golang.org/x/term`). If stdin is not a terminal, reads one line from stdin (for scripting). Enforces the password policy from 007. |
   | `add-member` | `--email`, `--household-id`, `--role` | Adds an existing user to a household. |
   | `set-role` | `--email`, `--household-id`, `--role` | Changes role. Refuses to demote the last owner. |
   | `reset-password` | `--email` | Prompts for new password, updates hash, deletes all that user's sessions. |
   | `disable-user` | `--email` | Sets `disabled_at`, deletes sessions. |
   | `list-users` | none | Table of email, name, household, role, disabled. |
3. Business logic lives in `internal/core/household` and `internal/core/auth` service functions, not in `main.go`, so it is testable. The CLI is a thin wrapper.
4. Both `cmd/server` and `cmd/lmctl` end up in the Docker image later (ticket 016), so keep `lmctl` free of dev only dependencies.
5. Makefile target `lmctl` that runs `go run ./cmd/lmctl $(args)`.
6. Update README "Getting started" with: `make db-up && make migrate && make lmctl args="create-user --email ... --name Douglas --household Ojeda"`.

## Notes from earlier tickets

- **From 006:** `set-role` needs queries that do not exist yet: lock a household's owners and update a member's role. Add them to `api/db/queries/households.sql` and run `make sqlc`. A transaction alone does not stop the race: two runs demoting two different owners can each count two owners under the default isolation and both commit, leaving zero. Inside one transaction, first lock the owner rows with `SELECT user_id FROM household_members WHERE household_id = $1 AND role = 'owner' FOR UPDATE` (Postgres does not allow `FOR UPDATE` with `count(*)`, so count the returned rows in Go), then refuse if the target is the only owner, then update. A second run waits on the lock and sees the first run's change.
- **From 006:** `DisableUser` only touches users that are not already disabled, so running `disable-user` twice keeps the first `disabled_at`. It still has to delete sessions with `DeleteSessionsForUser`.
- **From 006:** `ListHouseholdMembers` takes one household. `list-users` across all households needs its own query.
- **From 007:** use `auth.ValidatePasswordPolicy` (returns `auth.PasswordPolicyError` with a message safe to print) and `auth.HashPassword`. Do not write a second hashing path.
- **From 007:** `auth.Service` has only `Login`, `Authenticate`, `Logout`, `DeleteExpiredSessions` and `RunSessionCleanup`. Reset password and disable user are new service functions for this ticket.
- **From 007:** login refuses a user with no household membership (403 `forbidden`, "this account is not in a household"), so `create-user` must always create the membership in the same transaction as the user.

## Out of scope

Any web UI for these actions.

## Acceptance criteria

- [ ] Creating a user then logging in via the API (ticket 007) works.
- [ ] `set-role` refuses to leave a household with zero owners.
- [ ] `reset-password` logs out every existing session for that user.
- [ ] Unit tests for the service functions (not the terminal prompt).
- [ ] Passwords never printed or logged.

## Test steps

```
make lmctl args="create-user --email douglas@example.com --name Douglas --household Ojeda"
make lmctl args="list-users"
# then the curl login from ticket 007
```
