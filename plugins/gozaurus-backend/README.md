# gozaurus backend generator plugin

A Go backend from a database design, without leaving Claude. You get a REST API of every table,
passkey sign-in, admin pages, PostgreSQL scripts and Docker files, as source code or hosted at
`<name>.gomc.dev`.

```text
/plugin marketplace add ruslanBik4/dbEngine
/plugin install gozaurus-backend@dbengine
```

| Part                                               | What it gives Claude                                                |
|----------------------------------------------------|---------------------------------------------------------------------|
| MCP server `gozaurus-backend` (hosted, no sign-in) | `backend_preview` at `https://gomc.dev/api/backend/mcp`, free       |
| skill `backend-generator`                          | the request, the base tables, paying with x402, running and hosting |
| `/gozaurus-backend:preview <file> [name]`          | what the generator makes of a design: tables, DDL, endpoints, price |
| `/gozaurus-backend:source <file> [name] [module]`  | the project as a zip (paid)                                         |
| `/gozaurus-backend:deploy <file> <name>`           | a hosted backend for 30 days (paid)                                 |
| `/gozaurus-backend:manage <name> [action]`         | status, renew (paid), rebuild, admin, export                        |

Designs:

- DBML (dbdiagram.io), Mermaid erDiagram, Prisma, D2, draw.io, PlantUML
- OpenAPI / Swagger schemas
- PostgreSQL DDL
- Excel workbooks, where every sheet becomes a table with its rows

## Paying

The generation is paid per call with [x402](https://www.x402.org): USDC on Base, no account,
no API key. Claude never pays and never sees a key. It shows the price from the free preview,
then gives you a command to run in your own terminal with
[`x402-call`](../../x402pay/cmd/x402-call) and your wallet:

```sh
cd dbEngine/x402pay
read -rs BUYER_PRIVATE_KEY && export BUYER_PRIVATE_KEY
go run ./cmd/x402-call -url https://gomc.dev/api/backend/v1/source -body shop.request.json -o shop.zip
go run ./cmd/x402-call -url https://gomc.dev/api/backend/v1/deploy -body shop.request.json -max '$3' -o shop.deploy.json
```

Use a separate wallet with a small balance. A request that fails (400 and above) is not charged.

A deploy answers with a **manage token**, shown once. You need it to deploy a new design to the
same name, to make a user an admin and to export the data; keep it in a password manager. Anyone
may renew a deploy. Unpaid, it stops after its days and is deleted 14 days later; export the data
before that.

## Data

- The MCP tool and the paid routes receive only the request: the design, DDL or workbook, and
  the names.
- The server cannot read your files or databases.
- A deploy keeps the request to rebuild it.
- The service is run by Guild of Modern Crafts (gomc.dev); contact gomc.official@gmail.com.

License: GPL-3.0.
