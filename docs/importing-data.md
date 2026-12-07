# Importing data

## CSV with COPY

`csv.NewCsvRows` reads the header of a CSV stream and checks every column
against the target table. `psql.Conn.CopyFromCSV` then streams the rows with
`COPY ... FROM STDIN`, the fastest way to load rows into PostgreSQL.

```go
f, err := os.Open("users.csv") // name,email,age
if err != nil {
	return err
}
defer f.Close()

rows, err := csv.NewCsvRows(f, db.Tables["users"])
if err != nil {
	return err // csv.ErrWrongColumnName, csv.ErrInvalidColumnCount
}

conn := db.Conn.(*psql.Conn)
tag, err := conn.CopyFromCSV(ctx, rows)
fmt.Println(tag) // COPY 2
```

- The delimiter is `,`. If the header has fewer columns than the table and
  splits better on `;`, then `;` is used.
- Empty fields are `NULL`.
- Rows that fail to convert are skipped (`ON_ERROR 'ignore'`), and each one is
  reported as a notice (`LOG_VERBOSITY verbose`). This needs **PostgreSQL 17 or newer**.
- In a fasthttp handler, `conn.CopyCSV(requestCtx, rows)` does the same.

A CSV file can also be opened as a read-only `dbEngine.Table`. Its columns come
from the header row, which is handy for checking a file before import or for
generating a struct for it:

```go
table, err := csv.NewTable("users.csv")
```

## Bulk copy from Go values

`(*psql.Table).DoCopy` wraps pgx `CopyFrom` for any `pgx.CopyFromSource`:

```go
users := db.Tables["users"].(*psql.Table)
n, err := users.DoCopy(ctx, pgx.CopyFromRows([][]any{
	{"Ann", "ann@example.com"},
	{"Bob", "bob@example.com"},
}), "name", "email")
```

Generated table types add a buffered version: `InitPoolCopy`, `AddToPoolCopy`
and `FlashPoolAndReset` (see [Code generation](code-generation.md)).

## Excel workbooks

Package `excel` imports a worksheet into an existing table. It reads `.xlsx`,
`.xlsm`, `.xltx`, `.xltm`, legacy `.xls` (BIFF8) and password-protected files.

```go
data, err := os.ReadFile("price.xlsx")
if err != nil {
	return err
}

pc, err := db.Conn.(*psql.Conn).Acquire(ctx)
if err != nil {
	return err
}
defer pc.Release()

res, err := excel.Import(ctx, pc.Conn(), db.Tables["products"], data, excel.Options{
	ImageDir:        "static/img/products", // pictures from the sheet are saved here
	ImagePathPrefix: "/img/products",       // and stored in the table with this prefix
})
if err != nil {
	return err
}
fmt.Println(res.Summary())
// sheet "Price": 120 rows imported, 6 columns matched, categories: 4 found, 2 created
```

What it handles:

- **Header detection:** the header may start below a title block and span two rows.
- **Column matching:** by column name, by the original caption kept in the
  column comment, or by a converted name (snake_case, transliterated). Renamed
  or reordered columns in a new version of the file still match.
- **Foreign keys:** "category" rows (one filled, differently styled cell) and
  columns matched to a foreign key column are looked up by name in the parent
  table and inserted there when missing, keeping `parent_id` hierarchies.
- **Pictures:** saved as files. EMF/WMF, BMP and TIFF are converted to PNG (vector-only metafiles with LibreOffice when
  it is installed).
- **One transaction:** either every row is imported or none.

`excel.Result` lists matched, unmatched and missing columns, parent table
statistics and warnings. `excel.IsWorkbook(data)` tells a workbook from other
uploads.
