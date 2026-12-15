---
description: "Get the Go backend of a design as a zip (paid with x402)"
argument-hint: "<design, .sql or .xlsx file> [name] [go module]"
---

Get the source of the backend of `$1` from the gozaurus backend generator (backend-generator
skill).

1. Check that the server offers the source route: the instructions of the MCP server, or
   `GET https://gomc.dev/api/backend/` (its `endpoints`). If `/v1/source` is not there, tell the
   user that the zip is not available on this server now, and offer `/gozaurus-backend:deploy`.
2. Write the request JSON into `backend/<name>.request.json`, as for the preview. `name` is `$2`
   or the file name; `module` is `$3` or `example.com/<name>`. Call `backend_preview` with it and
   show the tables and the price.
3. Ask the user to confirm the price. Then give them the `x402-call` command for
   `https://gomc.dev/api/backend/v1/source` with `-body` set to that file and
   `-o backend/<name>.zip`, to run in their own terminal with their wallet key. Never ask for the
   key, never handle it.
4. When they say it is done, unzip `backend/<name>.zip` into `backend/`. Show the README's run
   steps (`docker compose up --build`, https://localhost:8443) and the folders: httpgo, api, db,
   auth, views, init_db.
