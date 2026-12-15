---
description: "Host the backend of a design at <name>.gomc.dev for 30 days (paid with x402)"
argument-hint: "<design, .sql or .xlsx file> <name>"
---

Deploy the backend of `$1` as `$2` with the gozaurus backend generator (backend-generator skill).

1. Write `backend/$2.request.json` with `name` `$2`. Call `backend_preview` and show the tables,
   the price of the deploy and its terms (30 days; renewable; stopped when unpaid, deleted 14 days
   later).
2. Make sure `backend/*.deploy.json` is in `.gitignore`.
3. Ask the user to confirm the price. Then give them the command for their own terminal:
   `x402-call -url https://gomc.dev/api/backend/v1/deploy -body backend/$2.request.json
   -max '$3' -o backend/$2.deploy.json`. The `-max` value is the price of the deploy; x402
   clients refuse more than $1 without it. A taken name answers 409 and is not charged: choose
   another.
4. Read `backend/$2.deploy.json` without showing the `manage_token`. Tell the user:
    - the `url` and the `expires_at` date
    - to keep the token in a password manager: it is shown only once, and it is needed to
      redeploy, add an admin or export the data
5. Check `status_url` until `build` is `run` (or `stop`: then offer the free rebuild). Then tell
   them to sign up on the site with a passkey and to run `/gozaurus-backend:manage $2 admin
   <their e-mail>`.
