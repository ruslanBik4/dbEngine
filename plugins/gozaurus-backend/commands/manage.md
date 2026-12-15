---
description: "Status, renew, rebuild, admin or export of a backend hosted at gomc.dev"
argument-hint: "<name> [status|renew|rebuild|admin <email>|export]"
---

Manage the hosted backend `$1` (backend-generator skill). The default action is `status`.

- `status`: GET `https://gomc.dev/api/backend/v1/deploys/$1` and explain:
    - `state` (active, expired)
    - `build` (build, run, stop)
    - `expires_at`, and `deleted_after` for an expired one
- `rebuild`: free; only when the status shows `build: stop` on an active deploy:
  `curl -X POST https://gomc.dev/api/backend/v1/deploy/$1/rebuild`.
- `renew`: paid, about $3 for 30 more days, by anyone. Confirm the price. Then give the user the
  command for their own terminal:
  `x402-call -url https://gomc.dev/api/backend/v1/deploy/$1/renew -body /dev/null -max '$3'`.
- `admin <email>`: the user must have signed up on the site with a passkey first. POST
  `{"email": "<email>"}` to `https://gomc.dev/api/backend/v1/deploy/$1/admin`, with
  `Authorization: Bearer` set to the manage token. Read the token from `backend/$1.deploy.json`
  with `jq` (or let the user put it into `TOKEN`); never show it.
- `export`: GET `https://gomc.dev/api/backend/v1/deploys/$1/export` with the token, into
  `backend/$1-export.zip` (dump.sql and design.json). Remind the user that it holds their data.
