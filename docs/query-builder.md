# Query builder

Every `dbEngine.Table` (and every `Routine`) takes a list of functional
options and builds parameterised SQL from them. Column names are checked
against the schema, so a misspelled name returns `ErrNotFoundColumn` before
anything is sent to the server.

All the SQL on this page is produced by the runnable examples in
[`dbEngine/example_test.go`](../dbEngine/example_test.go). You can also see them on
[pkg.go.dev](https://pkg.go.dev/github.com/ruslanBik4/dbEngine/dbEngine#pkg-examples).

## Options

| Option                                                       | Used by                | Effect                                          |
|--------------------------------------------------------------|------------------------|-------------------------------------------------|
| `ColumnsForSelect(cols...)`                                  | select                 | columns of the result; all columns when omitted |
| `Columns(cols...)`                                           | insert, update, upsert | columns to write                                |
| `WhereForSelect(conds...)`, `Where(conds...)`                | select, update, delete | `WHERE` conditions joined with `AND`            |
| `ArgsForSelect(args...)`, `Args(args...)`, `Values(args...)` | all                    | placeholder values, in order                    |
| `OrderBy(cols...)`                                           | select                 | `order by`, a column may end with `" desc"`     |
| `Offset(n)`                                                  | select                 | `offset n`                                      |
| `FetchOnlyRows(n)`                                           | select                 | `fetch first n rows only`                       |
| `InsertOnConflict(target)`                                   | insert, upsert         | `ON CONFLICT (target)`                          |
| `InsertOnConflictDoNothing()`                                | insert                 | `ON CONFLICT DO NOTHING`                        |

The option names are aliases of each other: `Args` = `ArgsForSelect` = `Values`,
and `Where` = `WhereForSelect`. Pick whichever reads better.

## Methods

| Method                                     | Returns                                                                                               |
|--------------------------------------------|-------------------------------------------------------------------------------------------------------|
| `Insert(ctx, opts...)`                     | new id for a table with a serial primary key, otherwise rows affected                                 |
| `Update(ctx, opts...)`                     | rows affected                                                                                         |
| `Upsert(ctx, opts...)`                     | like `Insert`; the conflict target is the primary key among `Columns`, or else the first unique index |
| `Delete(ctx, opts...)`                     | rows affected                                                                                         |
| `SelectAndRunEach(ctx, fn, opts...)`       | calls `fn(values []any, columns []Column)` for each row                                               |
| `SelectAndScanEach(ctx, fn, row, opts...)` | scans each row into `row` (a `RowScanner`), then calls `fn()`                                         |
| `SelectOneAndScan(ctx, dest, opts...)`     | scans the first row into `dest`: a `RowScanner`, a pointer, a slice or a map                          |

For update, `Values` holds the `Columns` values first and the `Where` values after them:

```go
// UPDATE users SET name=$1, age=$2 WHERE id=$3
users.Update(ctx,
	dbEngine.Columns("name", "age"),
	dbEngine.Where("id"),
	dbEngine.Values("Bob", 42, 7))
```

## Conditions

A plain column name means equality: `Where("email")` → `email=$1`.

### Operator prefix

| Where                                               | SQL                                                      |
|-----------------------------------------------------|----------------------------------------------------------|
| `">age"`, `"<age"`, `">=age"`, `"<=age"`, `"<>age"` | `age > $1`, ...                                          |
| `"~name"`                                           | `name ~ $1` (regular expression)                         |
| `"~*name"`                                          | `name ~* $1` (case-insensitive regular expression)       |
| `"$email"`                                          | `email ~ concat('.*', $1, '$')` (ends with)              |
| `"^name"`                                           | `name ~ concat('^.*', $1)` (contains)                    |
| `"*name"`                                           | `name ~* concat('^.*', $1)` (contains, case-insensitive) |
| `"@>tags"`, `"&&tags"`                              | `tags @> $1`, `tags && $1`                               |

The argument is a regular expression for `~`, `$`, `^` and `*`, so escape
special characters when you match user input literally (`regexp.QuoteMeta`).

### Argument type

| Argument                               | SQL                                                                |
|----------------------------------------|--------------------------------------------------------------------|
| `nil`                                  | `col is null` (no placeholder)                                     |
| `"is null"`, `"is not null"`           | written into the SQL as is                                         |
| slice (`[]int`, `[]string`, ...)       | `col=ANY($1)`; for an array column `col@>$1`                       |
| `pgtype.Range[any]` with numbers       | `col::numeric<@($1::numrange)`                                     |
| `pgtype.Range[any]` with `pgtype.Date` | `col<@($1::daterange)` for a date column, `tsrange` for timestamps |

### Templates

A condition with `%s` is a template. `%s` becomes the placeholder of its
argument, and `%[1]s` repeats the same placeholder:

```go
dbEngine.Where("(age >= %s OR name = %[1]s)", "email")
dbEngine.Args(18, "ann@example.com")
// WHERE (age >= $1 OR name = $1) AND email=$2
```

Column names inside a template are checked too. For anything more complex,
write the SQL yourself and use `db.Conn.SelectToMaps`, `SelectAndRunEach` and
the other `Connection` methods.

## Raw SQL

`dbEngine.Connection` runs any SQL and still returns column metadata:

| Method                                          | Result                                                  |
|-------------------------------------------------|---------------------------------------------------------|
| `SelectToMap(ctx, sql, args...)`                | first row as `map[string]any`                           |
| `SelectToMaps(ctx, sql, args...)`               | all rows as `[]map[string]any`                          |
| `SelectToMultiDimension(ctx, sql, args...)`     | `[][]any` plus `[]Column`                               |
| `SelectAndRunEach(ctx, fn, sql, args...)`       | callback per row with values and columns                |
| `SelectAndScanEach(ctx, fn, row, sql, args...)` | scan into a `RowScanner` per row                        |
| `SelectOneAndScan(ctx, dest, sql, args...)`     | scan the first row                                      |
| `SelectAndPerformRaw(ctx, fn, sql, args...)`    | callback with raw `[][]byte` values, no decoding        |
| `ExecDDL(ctx, sql, args...)`                    | execute without results; `LastRowAffected()` afterwards |

## Errors

Check them with `errors.As`:

```go
var notFound *dbEngine.ErrNotFoundColumn
if errors.As(err, &notFound) {
	log.Printf("no column %s in %s", notFound.Column, notFound.Table)
}
```

| Error                | Cause                                                             |
|----------------------|-------------------------------------------------------------------|
| `*ErrNotFoundColumn` | a column in an option does not exist in the table                 |
| `*ErrWrongArgsLen`   | the number of arguments does not match the columns and conditions |
| `ErrNotFoundTable`   | a table name is not in the schema                                 |
