# Runbook: first production deploy

Takes the app from "Terraform written" to "installed on the iPhone with a real user". Do the steps in order. Each one ends with a check; do not go on until it passes.

Everything after this ships to the phone on every merge to `main`.

All commands assume the AWS CLI profile `lifemanager` (`aws sso login --profile lifemanager` if the session expired) and the Session Manager plugin (`brew install --cask session-manager-plugin`).

## 1. Apply Terraform

```
cd infra/terraform/envs/prod
terraform plan     # read it
terraform apply
```

This creates everything from tickets 014 to 018. Before the first apply, Porkbun must point at Route 53 (`dig +short NS rouglifemanager.com` lists `awsdns` servers), or neither Caddy nor the CloudFront certificate can be issued. RDS alone takes about 10 minutes.

**Check:** the apply checklists in `infra/terraform/modules/compute/README.md` (first boot finished, Caddy running, `api.` DNS) and `infra/terraform/modules/frontend/README.md`.

## 2. GitHub environment and variables

Follow "One time setup" in `docs/runbooks/deploy.md`: create the `production` environment limited to `main`, and set the five repository variables from `terraform output`.

**Check:** `gh variable list` shows all five, and `gh api repos/DouglasOjeda/LifeManager/environments/production --jq .deployment_branch_policy` shows `custom_branch_policies: true`.

## 3. First deploy

Merge any PR to `main`, or run it by hand:

```
gh workflow run deploy.yml --ref main
gh run watch
```

The three jobs (`ci`, `deploy-api`, `deploy-web`) must all go green. If it stops, the table at the end of `docs/runbooks/deploy.md` lists the usual failures.

**Check:**

```
curl -s https://app.rouglifemanager.com/api/v1/health     # {"status":"ok"}
curl -s https://app.rouglifemanager.com/ | grep -o 'assets/index-[^"]*\.js'
```

Until this first deploy, the API answers 502 through Caddy. That is expected: the app service only starts once `deploy.sh` has written `/opt/lifemanager/current_tag`.

## 4. Create your user

Users are only ever created with `lmctl` (there is no sign up). Open a shell on the server:

```
cd infra/terraform/envs/prod
aws ssm start-session --profile lifemanager --target $(terraform output -raw instance_id)
```

Then, in that shell, run `lmctl` from the deployed image with the app's env file. Use `sudo` to read `current_tag`: deploy.sh writes it readable by root only.

```
REPO=$(aws ssm get-parameter --region us-east-1 \
  --name /lifemanager/prod/ecr_repo_url \
  --query Parameter.Value --output text)
TAG=$(sudo cat /opt/lifemanager/current_tag)
IMAGE="$REPO:$TAG"
sudo docker run --rm -it --network lm --env-file /opt/lifemanager/app.env \
  --entrypoint /app/lmctl "$IMAGE" \
  create-user --email <your email> --name Douglas --household Ojeda
```

It asks for the password twice without echo. Generate it with your password manager: 12 to 128 characters.

**Check:**

```
sudo docker run --rm -it --network lm --env-file /opt/lifemanager/app.env \
  --entrypoint /app/lmctl "$IMAGE" list-users
```

shows your user, household `Ojeda`, role `owner`. Type `exit` to leave the session.

## 5. Desktop: log in and set up

1. Open `https://app.rouglifemanager.com`, open the browser's developer console, and log in once with a **wrong** password, then with the right one.
2. Create your real accounts in Settings → Accounts (Chase Checking, Amex, ...), and adjust subcategories in Settings → Categories.

**Check:**

- The console shows no Content Security Policy messages except one about `eval` from zod (expected, see `infra/terraform/modules/frontend/README.md`). It points at `index-<hash>.js` and Chrome may show only its last line, "Note that 'script-src' was not explicitly set, so 'default-src' is used as a fallback." Any other CSP message means something is blocked: fix the policy or the app, never add `'unsafe-eval'`.

  Also expected, and not a problem: a 401 on `api/v1/auth/me` (the session check before you log in), a 401 on `api/v1/auth/login` (the wrong password), Chrome's note that `apple-mobile-web-app-capable` is deprecated (iOS still uses it), and errors from password manager extensions such as `bootstrap-autofill-overlay.js` (Bitwarden).
- The failed login logged your real public IP, not a `10.x` address or a CloudFront one. On the server:
  ```
  sudo journalctl -u lifemanager --since "15 min ago" | grep '"login failed"'
  ```
  The `ip` field should match what `https://checkip.amazonaws.com` shows in your browser. CloudFront accepts IPv6, so it may instead be your IPv6 address; that is also correct. If it is a private or CloudFront address, the login rate limiter counts everyone as one client: see "Client IP" in `infra/terraform/modules/compute/README.md`.

## 6. iPhone: log in and install

1. Open `https://app.rouglifemanager.com` in **Safari** and log in. When your password manager offers to save the login, save it under `app.rouglifemanager.com`.
2. Share → **Add to Home Screen** → Add. The name is "Life".
3. Open it from the home screen icon. Installed web apps on iOS keep their own cookies, separate from Safari, so you will likely have to log in once more here.

**Check:**

- The icon on the home screen is the LM icon, not a screenshot of the page.
- It opens full screen: no Safari address bar or toolbar.
- Your accounts from step 5 are there.
- On the login screen, both in Safari and in the installed app, the password manager suggests the saved login on its own (over the LAN in 009 it only filled after a tap; on the real domain it should offer it without one).

## 7. Check that updates reach the phone

The app updates itself: on launch, the service worker checks for a new `sw.js`, downloads the new build and reloads the page (`registerType: "autoUpdate"`).

1. With the app installed, merge a PR that changes something visible in the web app. The ticket 019 PR does this: it changes the second line on the Budget screen to "Expenses, the yearly plan and the month view arrive in the next updates."
2. Wait for the deploy to go green, and check that the JS file name from step 3 changed.
3. On the phone, close the app fully (swipe it away in the app switcher, not just go home), then open it again and go to Budget.

**Check:** the new text shows. If not, close and reopen once more: iOS sometimes only checks for the new service worker on the first launch and applies it on the next.

If it never updates, check that `sw.js` is served with `cache-control: no-cache`:

```
curl -sI https://app.rouglifemanager.com/sw.js | grep -i cache-control
```

## Done

Day to day recipes (logs, `lmctl`, the database, stopping things, cost) are in `docs/runbooks/operations.md`. Deploys and rollback are in `docs/runbooks/deploy.md`.
