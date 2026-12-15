---
name: backend-generator
description: "Make a Go backend (REST API of every table, passkey sign-in, admin pages, PostgreSQL, Docker) from a database design with the gozaurus backend generator at gomc.dev, as source code or hosted at <name>.gomc.dev. Use when the user wants a backend, an API or an admin panel for a schema, has a DBML (dbdiagram.io), Mermaid erDiagram, Prisma, D2, draw.io, PlantUML or OpenAPI design, PostgreSQL DDL or an Excel workbook, or manages a backend deployed there (status, renew, admin, export)."
---

# Backends from a design (gozaurus, gomc.dev)

The generator turns a database design into a Go service on httpgo:

- a REST API of every table: `/table/<t>/list|get|put|update|browse|form|export|import`, with
  OpenAPI at `/apis?json` and docs at `/swagger.io`
- passkey sign-in and sign-up (no passwords), plus social sign-in
- admin pages with a menu of the tables, lists and forms
- PostgreSQL scripts (`init_db/00_base.sql` with users, roles, languages, themes;
  `init_db/10_schema.sql` with the tables of the design)
- a Dockerfile, a docker-compose file and a development certificate

Every project gets the base tables: `users`, `roles`, `languages`, `themes`, `dictionary`,
`patterns_list`. A table of the design with one of these names is **merged**, not created: its
extra columns are added and its own primary key becomes a unique key. The preview lists them in
`merged`. A workbook sheet with such a name is refused.

## Tools (MCP server `gozaurus-backend`, hosted, free)

| Tool              | Use it to                                                                                                            |
|-------------------|----------------------------------------------------------------------------------------------------------------------|
| `backend_preview` | check a request before anyone pays: tables, PostgreSQL DDL, merged base tables, skipped statements, endpoints, price |

Its instructions (and `GET https://gomc.dev/api/backend/`) list the paid routes the server
offers now, with their prices and network. Read them, do not guess. A route that is not listed
is off on that server (the source zip may be): say so and offer what is there.

## The request

The same JSON for the preview and the paid routes. Write it into a file in the project, such as
`backend/<name>.request.json`:

```json
{ "design": "<the text of the design>", "format": "dbml",
  "name": "shop", "module": "github.com/you/shop", "title": "Shop" }
```

- Send one of `design` (with `format`: dbml, mermaid, prisma, d2, drawio, plantuml, openapi;
  found from the text when omitted), `ddl` (PostgreSQL `CREATE TABLE` only, e.g. `pg_dump -s`), or
  `xlsx` (an Excel workbook in base64, every sheet a table with its rows, at most 3 MB).
- `name`: lower case letters, digits, `-`. It names the binary and the subdomain of a deploy, and
  is required for a deploy.
- `module`: the Go module path. `title`: the name passkey managers show.
- For `xlsx`, encode the file with a command (`base64 < data.xlsx | tr -d '\n'`); do not paste
  the binary.

Always call `backend_preview` with the request first, and show the user:

- the tables
- what was merged or skipped
- the price

Fix the design if the preview complains; errors name the line.

## Paying (x402: USDC on Base, no account)

Paid calls are HTTP POSTs that an x402 client pays for:

- `/api/backend/v1/source` gives the zip, when the server offers it
- `/api/backend/v1/deploy` gives a hosted backend for 30 days

On `eip155:8453` (Base) the payment is real money; `eip155:84532` (Base Sepolia) is the test
network.

**You do not pay and you never handle the key.**

1. Tell the user what it costs (the price from the preview) and get an explicit yes for that
   call in this conversation.
2. Give the user the command to run in **their own terminal**. Never ask for a private key,
   never print one, never write one into a file or the request.

The command uses `x402-call` from the dbEngine repository. It needs Go 1.27+ and a wallet with a
little USDC, best a separate one kept for this:

```sh
git clone https://github.com/ruslanBik4/dbEngine && cd dbEngine/x402pay
read -rs BUYER_PRIVATE_KEY && export BUYER_PRIVATE_KEY    # typed, not shown, not saved
go run ./cmd/x402-call -url https://gomc.dev/api/backend/v1/source \
   -body /path/to/backend/shop.request.json -o /path/to/backend/shop.zip
```

A user who has another x402 client, or a wallet tool in Claude, can POST the same JSON to the
same URL with it.

- Prices above $1 need `-max`, such as `-max '$3'` for a deploy: x402 clients refuse more than
  $1 by default.
- An answer of 400 or more is **not charged**: a bad design, a name that is taken, a busy
  server. Read the error, fix the request, and try again.

## Source (zip)

Unzip it into the project, then:

```sh
cd shop && docker compose up --build      # https://localhost:8443
```

Before deploying it elsewhere, set `RP_ID` and `RP_ORIGINS` to the real domain, because passkeys
are bound to it. Put the domain's certificate into `certs/<domain>/`. The first user to sign up
is not an admin: the README of the project shows the SQL that makes one.

## Hosted (deploy)

Pay the deploy with `-max '$3' -o backend/shop.deploy.json`. The answer (202) has:

- `url`: `https://shop.gomc.dev`
- `status_url`, `log_url`
- `expires_at`
- **`manage_token`**, shown only once

`shop.deploy.json` holds the token:

- add it to `.gitignore`
- tell the user to keep the token in a password manager
- never paste it into chat or commit it

To deploy a new design to the same name later, send the same paid request with the token:
`-H "Authorization: Bearer $TOKEN"`.

| Task                   | How                                                                                                                                            | Cost     |
|------------------------|------------------------------------------------------------------------------------------------------------------------------------------------|----------|
| status                 | `curl https://gomc.dev/api/backend/v1/deploys/shop` (`build` is build → run, or stop when the build failed)                                    | free     |
| rebuild a failed build | `curl -X POST https://gomc.dev/api/backend/v1/deploy/shop/rebuild`                                                                             | free     |
| make a user an admin   | they sign up on the site with a passkey first; then `curl -X POST -H "Authorization: Bearer $TOKEN" -d '{"email":"…"}' …/v1/deploy/shop/admin` | free     |
| keep it running        | `x402-call -url https://gomc.dev/api/backend/v1/deploy/shop/renew -body /dev/null -max '$3'`: 30 more days; anyone may pay                     | about $3 |
| take the data out      | `curl -H "Authorization: Bearer $TOKEN" -o shop-export.zip …/v1/deploys/shop/export` (pg_dump + design)                                        | free     |

When the paid days are over, the backend stops and its data is kept. A renew within 14 days
starts it again. After that it is deleted and the name is free for anyone. Tell the user the
`expires_at` date.

For commands with the token, let the user put it into `TOKEN` in their terminal, or read it from
`shop.deploy.json` with a command (`TOKEN=$(jq -r .manage_token backend/shop.deploy.json)`)
without showing it.
