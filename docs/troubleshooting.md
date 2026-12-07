# Troubleshooting

## Migrations

### `cannot cast type jsonb[] to jsonb` on start

```
ALTER TABLE users ALTER COLUMN creds DROP default, ALTER COLUMN creds TYPE jsonb USING array[creds::jsonb]::jsonb
ERROR: cannot cast type jsonb[] to jsonb (SQLSTATE 42846)
```

Up to v1.2.20 the `[]` in a default value such as `jsonb NOT NULL DEFAULT '[]'`
was taken as an array type, and an unchanged column was "converted" to an array.
Upgrade dbEngine. The type is now read only from the part of the definition
before `NOT NULL` / `DEFAULT` / ...

### `array->scalar type conversion is declined (data may be lost)`

The DDL file changes an array column (`text[]`) to a scalar type (`text`).
Only conversions to `json`/`jsonb` are automatic, because they keep every
element. Convert the column once by hand, choosing how the elements are
combined:

```sql
ALTER TABLE orders ALTER labels DROP DEFAULT,
    ALTER labels TYPE text USING array_to_string(labels, ','),
    ALTER labels SET DEFAULT '';
```

### `cannot alter type of a column used by a view or rule`

dbEngine handles this itself: it drops the dependent view with `CASCADE`,
retries the change, and `view/` recreates the view. If the view is not in
`cfg/DB/view`, it will not come back, so keep every view there.

### A column was removed from the file but still exists

By design: columns are never dropped automatically. Drop it by hand or add
`ALTER TABLE t DROP COLUMN IF EXISTS col;` to the table file.

### `unknow sql ... for DB migration`

A table file contains a statement dbEngine does not handle (see the table in
[Migrations](migrations.md#other-statements-in-a-table-file)). The rest of the
file is still applied. Move the statement to a file in `func/`, which is
executed as is, or rewrite it as one of the supported forms.

### A new `NOT NULL` column was added as nullable

The column has no `DEFAULT`, so existing rows would violate `NOT NULL`.
Add a default to the definition, or fill the column and run
`ALTER TABLE t ALTER col SET NOT NULL` yourself.

### A table that references another one is not created

Tables with a foreign key wait for the parent table. Check the log for
`wait for parent:` and make sure the parent's `.ddl` exists and has no errors.

## Queries

### `Not field 'x' for table 'y' in schema`

`*dbEngine.ErrNotFoundColumn`: a name in `ColumnsForSelect`, `Columns` or
`Where` is not a column of the table. If you added the column outside
dbEngine while the program runs, call `table.ReReadColumn(ctx, "x")` or
restart so the schema is read again.

### `Wrong argument len N (expect M)`

`*dbEngine.ErrWrongArgsLen`: the number of `Args`/`Values` does not match. For
update, one value is needed per column in `Columns` plus one per placeholder in
`Where`. A `nil`, `"is null"` or `"is not null"` argument still takes a slot.

### `COPY ... ON_ERROR` syntax error

`CopyFromCSV` needs PostgreSQL 17 or newer.

## Logging

| Prefix                      | Meaning                                               |
|-----------------------------|-------------------------------------------------------|
| `[DB_CONFIG]`               | a migration statement was executed                    |
| `[ERROR_DB_CONFIG]`         | a migration statement failed; file and line are shown |
| `[[PGX]]` / `[[PGX_ERROR]]` | pgx query log; the level is set by `PGX_LOG`          |

`PGX_LOG=info` shows every statement, which helps to see what a migration actually sent.
