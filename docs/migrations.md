# Migrations from DDL files

dbEngine uses *declarative* migrations. You keep the desired schema as plain
SQL files, and on every start `dbEngine.NewDB` brings the database to match
them. There are no numbered migration files and no down scripts. History
lives in git, as with any other source file.

Turn it on by pointing `CfgDB.PathCfg` at the folder:

```go
cfg := dbEngine.CfgDB{Url: url, GetSchema: &struct{}{}, PathCfg: new("cfg/DB")}
```

No files yet? `design2ddl -migrations cfg/DB design.dbml` writes them from a DBML, Mermaid, Prisma
or D2 design: see [From a design](design-import.md).

## Folder layout and order

```
cfg/DB/
├── roles/   *.ddl, *.sql, *.role
├── types/   <type name>.ddl
├── table/   <table name>.ddl
├── view/    <view name>.ddl
└── func/    <any name>.ddl
```

The folders are processed in exactly this order, each walked recursively in
file-name order. Missing folders are skipped. After the last folder the schema
is read again, so `db.Tables`, `db.Types` and `db.Routines` describe the result.

## roles/

Each statement is executed. `CREATE ROLE | USER | GROUP` runs only when the role
does not exist yet, so it is safe to keep the file unchanged forever.

```sql
CREATE ROLE public_api NOLOGIN;
GRANT USAGE ON SCHEMA public TO public_api;
```

## types/

The file name is the type name: `types/order_status.ddl`.

- A new type is created as written.
- **Enum:** values that are missing from the database are added with
  `ALTER TYPE ... ADD VALUE ... BEFORE/AFTER` at the position they have in the
  file. Values removed from the file stay in the database, because Postgres
  cannot drop enum values.
- **Composite type:** new attributes are added and changed ones are altered.

```sql
CREATE TYPE order_status AS ENUM ('new', 'paid', 'shipped');
```

## table/

The file name is the table name: `table/orders.ddl`. The file starts with
`CREATE TABLE` and may continue with any statements about that table.

### New table

The whole file is executed. If the table has a foreign key to a table that does
not exist yet, it waits and is created right after its parent. File order does
not matter.

### Existing table

The `CREATE TABLE` is not executed. It is parsed, and every column is compared
with the live one:

| Change in the file                 | Statement                                                                                                                                                                                                |
|------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| new column                         | `ADD COLUMN`. A new `NOT NULL` column with a default is added as nullable, filled with `UPDATE ... SET col=DEFAULT`, then made `NOT NULL`. Without a default it stays nullable, and a warning is logged. |
| other type, length or precision    | `ALTER COLUMN col TYPE new USING col::new`, and the default is set again                                                                                                                                 |
| `varchar` → number                 | `USING (CASE WHEN trim(col)='' THEN 0 ELSE col::type END)`                                                                                                                                               |
| scalar → array (`text` → `text[]`) | `USING array[col::text]::text[]`                                                                                                                                                                         |
| array → `json` / `jsonb`           | `USING to_json(col)` / `to_jsonb(col)`: the whole array becomes a JSON array                                                                                                                             |
| array → any other scalar           | **refused**: `ErrArrayToScalar` is logged and the column is skipped                                                                                                                                      |
| other default                      | `SET DEFAULT`                                                                                                                                                                                            |
| `NOT NULL` added / removed         | `SET NOT NULL` / `DROP NOT NULL`                                                                                                                                                                         |
| column removed from the file       | nothing                                                                                                                                                                                                  |

All changes of one table go into one `ALTER TABLE`, so they succeed or fail
together. Brackets inside a default value (`jsonb DEFAULT '[]'`) are not taken
as an array type.

If Postgres refuses a type change because a view depends on the column, the
view is dropped with `CASCADE` and the `ALTER TABLE` is retried. Views are
recreated from `view/`, which runs after `table/`. Keep every view in `view/`
so that nothing is lost.

### Other statements in a table file

| Statement                                           | Behaviour                                                                                                                      |
|-----------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------|
| `CREATE [UNIQUE] INDEX`                             | created when missing; recreated when its definition differs from the live index                                                |
| `ALTER TABLE ... ADD CONSTRAINT ... CHECK / UNIQUE` | created when missing; dropped and added again in one statement when the definition changed                                     |
| `ALTER TABLE ... ADD CONSTRAINT ... FOREIGN KEY`    | created when missing                                                                                                           |
| `COMMENT ON TABLE / COLUMN`                         | updated when the text differs                                                                                                  |
| `INSERT`                                            | executed with `ON CONFLICT DO NOTHING` appended (when the statement has no ON CONFLICT clause), so seed rows are inserted once |
| `UPDATE`, other `ALTER TABLE`, `GRANT`              | executed on every start: write them to be idempotent                                                                           |
| `CREATE EXTENSION`                                  | created when missing, `ALTER EXTENSION ... UPDATE` when a different `VERSION` is given                                         |
| `CREATE MATERIALIZED VIEW`                          | executed; dropped first when `CfgCreator.RecreateMaterView` is set                                                             |
| `CREATE TABLE ... PARTITION OF`                     | created when the partition is missing                                                                                          |

A statement dbEngine does not recognise is reported as `ErrUnknownSql` with its
file and line, and processing continues with the next statement.

### Not done automatically

These changes need a manual statement, on purpose:

- dropping or renaming a column (a rename looks like "drop + add");
- array → scalar conversions other than to json/jsonb;
- changing a primary key.

Run such a change once by hand, or put an idempotent statement in the file,
for example `ALTER TABLE t DROP COLUMN IF EXISTS old_col;`.

## view/

The file name is the view name. Use `CREATE OR REPLACE VIEW`. When Postgres
cannot replace the view (for example a column was removed or retyped), it is
dropped with `CASCADE` and created again.

## func/

Every file is executed on each start, so use `CREATE OR REPLACE FUNCTION`
(or `PROCEDURE`). If Postgres refuses because the return type or a parameter
name changed, the old function is dropped and the new one created.
A file may hold several functions.

## Example

[examples/migrations](../examples/migrations) applies a `v1` schema, then an
edited `v2` copy, and prints the table after each step. It covers an enum
value, a type change under a view, `jsonb[]` → `jsonb`, a refused
`text[]` → `text`, new columns and a partial index.

## Logging

Every executed statement is logged with its file and line (`[DB_CONFIG] orders.ddl:17: ...`),
and errors are logged as `[ERROR_DB_CONFIG]`. Set `PGX_LOG=info` to see all
SQL sent by pgx.
