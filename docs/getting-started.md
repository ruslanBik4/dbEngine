# Getting started

## Requirements

- Go 1.27 or newer
- PostgreSQL (CI tests 16, 17 and 18; CSV `COPY` import needs 17 or newer), or MySQL/MariaDB,
  SQLite or Oracle: see [Databases](databases.md). This guide uses PostgreSQL, the only one
  with DDL-file migrations; the query code is the same for all of them.

```sh
go get github.com/ruslanBik4/dbEngine
```

For a local database, use the `docker-compose.yml` in the repository root:

```sh
docker compose up -d
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable"
```

## 1. Describe the schema

Create one file per table under `cfg/DB/table`. The file name must be the table name.

```sql
-- cfg/DB/table/users.ddl
CREATE TABLE users
(
    id         SERIAL            NOT NULL,
    name       character varying NOT NULL,
    email      character varying NOT NULL,
    age        integer,
    created_at timestamptz       NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id)
);

COMMENT ON TABLE users IS 'Registered users';
CREATE UNIQUE INDEX IF NOT EXISTS users_email_idx ON users (email);
```

The schema folder is optional: dbEngine works with an existing database too.
Leave `PathCfg` empty and it only reads the schema.

## 2. Open the database

```go
cfg := dbEngine.CfgDB{
	Url:       os.Getenv("DATABASE_URL"),
	GetSchema: &struct{}{}, // read tables, columns, indexes, types, functions
	PathCfg:   new("cfg/DB"),
}
ctx := context.WithValue(context.Background(), dbEngine.DB_SETTING, cfg)

db, err := dbEngine.NewDB(ctx, psql.NewConn(nil, nil, nil))
if err != nil {
	log.Fatal(err)
}
```

`NewDB` connects, applies the DDL folder (see [Migrations](migrations.md)) and fills:

| Field                  | Content                                                          |
|------------------------|------------------------------------------------------------------|
| `db.Tables`            | `map[string]dbEngine.Table`: tables and views by name            |
| `db.Routines`          | `map[string]dbEngine.Routine`: PL/pgSQL functions and procedures |
| `db.Types`             | `map[string]dbEngine.Types`: enums and composite types           |
| `db.Conn`              | the `dbEngine.Connection` for raw SQL                            |
| `db.Name`, `db.Schema` | current database and schema                                      |

## 3. Write and read rows

```go
users := db.Tables["users"]

// INSERT ... RETURNING id: tables with a serial primary key return the new id
id, err := users.Insert(ctx,
	dbEngine.Columns("name", "email", "age"),
	dbEngine.Values("Ann", "ann@example.com", 34))

// UPDATE users SET age=$1 WHERE id=$2
n, err := users.Update(ctx,
	dbEngine.Columns("age"),
	dbEngine.Where("id"),
	dbEngine.Values(35, id))

// SELECT id,name FROM users WHERE age >= $1 order by name
err = users.SelectAndRunEach(ctx,
	func(values []any, columns []dbEngine.Column) error {
		fmt.Println(values...)
		return nil
	},
	dbEngine.ColumnsForSelect("id", "name"),
	dbEngine.WhereForSelect(">=age"),
	dbEngine.ArgsForSelect(18),
	dbEngine.OrderBy("name"))
```

To scan into your own struct, implement `dbEngine.RowScanner`:

```go
type User struct {
	ID   int32
	Name string
}

func (u *User) GetFields(columns []dbEngine.Column) []any {
	fields := make([]any, len(columns))
	for i, col := range columns {
		switch col.Name() {
		case "id":
			fields[i] = &u.ID
		case "name":
			fields[i] = &u.Name
		}
	}
	return fields
}

u := &User{}
err = users.SelectOneAndScan(ctx, u,
	dbEngine.ColumnsForSelect("id", "name"),
	dbEngine.WhereForSelect("email"),
	dbEngine.ArgsForSelect("ann@example.com"))
```

Hand-written SQL goes through the connection:

```go
rows, err := db.Conn.SelectToMaps(ctx,
	"SELECT name, count(*) AS n FROM users GROUP BY name HAVING count(*) > $1", 1)
```

## Next

- [Query builder](query-builder.md): every option and operator
- [Migrations](migrations.md): how the DDL files are applied
- [Code generation](code-generation.md): typed structs instead of `[]any`
- [examples/](../examples): complete programs
