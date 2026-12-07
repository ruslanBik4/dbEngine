# Declarative migrations

The schema is described by DDL files. On start `dbEngine.NewDB` compares them
with the database and changes only what differs.

```
v1/DB                         v2/DB (edited copy)
├── types/order_status.ddl    + enum value 'shipped'
├── table/customers.ddl       (unchanged)
├── table/orders.ddl          total integer -> numeric(12,2), notes jsonb[] -> jsonb,
│                             labels text[] -> text (refused), + paid_at, + comment, + index
├── view/customer_totals.ddl  + orders column
└── func/order_count.ddl      (unchanged)
```

```sh
cd examples/migrations
go run .                         # drop the demo objects, apply v1, then v2
go run . -keep -versions v2      # apply v2 again: nothing changes
```

What happens on the v2 step:

- `ALTER TYPE order_status ADD VALUE 'shipped' AFTER 'paid'`.
- `total` changes type. Postgres refuses because the view `customer_totals`
  uses the column, so dbEngine drops the view, retries, and the `view/`
  folder recreates it afterwards. The `DEFAULT 0` is set again after the
  type change.
- `notes jsonb[]` becomes `jsonb` with `USING to_jsonb(notes)`: every array
  element is kept inside a JSON array.
- `meta jsonb DEFAULT '[]'` is the same in both versions and is not touched:
  brackets inside a default value don't make a column an array.
- `labels text[]` to `text` is **refused** with `ErrArrayToScalar`, because only
  the first element could survive. Convert such a column by hand, for example:

  ```sql
  ALTER TABLE orders ALTER labels DROP DEFAULT,
      ALTER labels TYPE text USING array_to_string(labels, ','),
      ALTER labels SET DEFAULT '';
  ```
- `paid_at` is added; `comment ... NOT NULL DEFAULT ''` is added, filled with
  the default and then made NOT NULL.
- The `CREATE INDEX` is executed because the index does not exist yet.

Columns that disappear from a file are never dropped automatically.
