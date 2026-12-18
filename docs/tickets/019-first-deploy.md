# 019: First production deploy and iPhone install [manual]

**Depends on:** 012, 018
**Phase:** AWS

## Goal

The app (login, accounts, categories) is live at `https://app.<domain>`, Douglas has a real user in prod, and the app is installed on his iPhone home screen. This is the midway milestone: everything after this ships to the phone on every merge.

Claude Code writes `docs/runbooks/first-deploy.md` and `docs/runbooks/operations.md`, and fixes anything found during the run. Douglas runs the steps.

## Runbook: first deploy

1. `cd infra/terraform/envs/prod && terraform apply` (everything from 014 to 018 if not applied yet).
2. Set GitHub repo variables from `terraform output` (list from 018). Create the `production` environment in repo settings.
3. Merge any PR (or run `deploy.yml` with "Run workflow") and watch it go green.
4. Create the prod user:
   ```
   aws ssm start-session --target <instance id> --profile lifemanager
   sudo docker run --rm -it --network lm --env-file /opt/lifemanager/app.env \
     --entrypoint /app/lmctl <ecr repo>:$(cat /opt/lifemanager/current_tag) \
     create-user --email <email> --name Douglas --household Ojeda
   ```
5. Log in on desktop at `https://app.<domain>`. Create your real accounts (Chase Checking, Amex, ...) and adjust subcategories.
6. iPhone: open `https://app.<domain>` in Safari, log in, Share → Add to Home Screen. Open from the icon; it should open full screen with no Safari bars. Note: on iOS, installed web apps keep their own cookies separate from Safari, so you may need to log in once more inside the installed app.

## Runbook: operations (`docs/runbooks/operations.md`)

Short recipes:
- Open a shell on the server; view app logs (`journalctl -u lifemanager -f` until 029 adds CloudWatch).
- Run `lmctl` in prod (as above), including `reset-password`.
- Connect to the prod DB from the laptop with the SSM port forward (015) and `psql`. Get the password with `aws secretsmanager get-secret-value`.
- Roll back to an earlier image.
- Stop everything to save money (stop EC2, stop RDS; RDS auto starts again after 7 days) and what that breaks.
- Rough monthly cost and where to see it (Billing → Cost Explorer).

## Notes from earlier tickets

- From 009: password autofill was checked on the iPhone over the LAN (`http://<lan-ip>:5173`), and Bitwarden offered to save and fill the login. Over plain http on a bare IP it only filled after a tap. Recheck on `https://app.<domain>`, both in Safari and in the installed PWA: save the login under the real domain and confirm the password manager suggests it on its own.
- From 018: step 2 (environment and variables) is written out with copy paste `gh` commands in `docs/runbooks/deploy.md`, "One time setup". Rollback is there too, so `operations.md` should link to it instead of repeating it. The environment URL in `deploy.yml` is hard coded to `https://app.rouglifemanager.com`; change it there if the domain ever changes.
- From 018: merging 018 itself triggers the first deploy, so apply and the GitHub setup must be done before that merge, or the deploy stops at "Check repository variables". If it does, set them and use Run workflow.
- From 016: on a fresh instance `lifemanager.service` is skipped until the first `deploy.sh` writes `/opt/lifemanager/current_tag`, so the API answers 502 through Caddy until then. That is expected. To create the first user, run `lmctl` from the deployed image with the app's env file; the command is in `infra/terraform/modules/compute/README.md` under "On the server".
- From 016: if 017 did not already, check the client IP once (see the 017 note): a failed login must log your public IP.
- From 017: in the browser console, one Content Security Policy message about `eval` is expected: zod probes whether it may compile validators and falls back when it may not (`infra/terraform/modules/frontend/README.md`). Any other CSP message means something is blocked; fix the policy or the app, never add `'unsafe-eval'`.
- From 017: the installed PWA serves `index.html` from the service worker's cache with the headers it had when cached. A CSP change in CloudFront reaches the phone only after the next web deploy.

## Acceptance criteria

- [ ] Douglas can log in on the installed iPhone app and see his accounts.
- [ ] The installed app opens standalone (no Safari UI) with the LM icon.
- [ ] A trivial UI change merged to `main` shows up on the phone after reopening the app (service worker auto update).
- [ ] Both runbooks committed and accurate (fix them during the run if a step was wrong).
