# From a design tool to a database

Many people, and most AI agents, design a database as text before it exists: a
[dbdiagram.io](https://dbdiagram.io) diagram in DBML, a Mermaid `erDiagram` in a README,
a Prisma schema, a D2 diagram, a draw.io drawing, a PlantUML diagram, the schemas of an
OpenAPI document. [`generators/design`](../generators/design) reads these seven formats and writes the `CREATE TABLE`
DDL that builds the design on PostgreSQL,
MySQL/MariaDB, SQLite or Oracle, each with its own types. From there the usual dbEngine
flow takes over: create the database, then generate code from it.

```
shop.dbml ──design2ddl──▶ CREATE TABLE … ──▶ database ──generate_db──▶ Go, C#, Rust, Kotlin, C++, Python
```

| Format            | Tools that write it                                    | File                      |
|-------------------|--------------------------------------------------------|---------------------------|
| DBML              | dbdiagram.io, dbdocs.io, ChartDB, DrawDB (export)      | `.dbml`                   |
| Mermaid erDiagram | GitHub/GitLab Markdown, Notion, Obsidian, mermaid.live | `.mmd`, `.mermaid`, `.md` |
| Prisma schema     | Prisma ORM, `prisma db pull`                           | `.prisma`                 |
| D2 `sql_table`    | d2lang.com, Terrastruct                                | `.d2`                     |
| draw.io           | diagrams.net, draw.io desktop, Confluence/Jira draw.io | `.drawio`, `.xml`         |
| PlantUML IE       | PlantUML, IntelliJ/VS Code PlantUML plugins, Kroki     | `.puml`, `.plantuml`      |
| OpenAPI / Swagger | Swagger Editor, Stoplight, Postman, `openapi.yaml`     | `.yaml`, `.json`          |

Tools that export SQL (DrawSQL, MySQL Workbench, DBeaver, pgModeler, ChartDB) need no
import at all: `schema.FromDDL` and the migrations read their DDL as it is.

## Command

```sh
go install github.com/ruslanBik4/dbEngine/cmd/design2ddl@latest

design2ddl shop.dbml                         # DDL for the database the design names, else PostgreSQL
design2ddl -driver mysql shop.prisma > shop.sql
design2ddl -driver all -out ddl shop.mmd     # ddl/shop.postgres.sql, shop.mysql.sql, shop.sqlite.sql, shop.oracle.sql
design2ddl -migrations cfg/DB shop.dbml      # cfg/DB/types/*.ddl and cfg/DB/table/*.ddl
cat README.md | design2ddl -format mermaid - # the first ```mermaid block of a Markdown file
```

| Flag          | Meaning                                                                                                               |
|---------------|-----------------------------------------------------------------------------------------------------------------------|
| `-format`     | `dbml`, `mermaid`, `prisma`, `d2`, `drawio`, `plantuml`, `openapi`. Found from the file extension, then from the text |
| `-driver`     | `postgres`, `mysql` (also MariaDB), `sqlite`, `oracle` or `all`                                                       |
| `-out`        | output file; a folder with `-driver all`. Standard output by default                                                  |
| `-migrations` | write PostgreSQL files in the [migrations](migrations.md) layout instead of one script                                |

### Design to Python code in two commands (PostgreSQL)

```sh
design2ddl -migrations cfg/DB shop.dbml
generate_db -db_url "$DATABASE_URL" -src_path cfg -lang python -dst_path ./shop_db
```

`generate_db` applies `cfg/DB` to the database (creating every table, type and
reference) and then writes the code. Edit the design, run both commands again: the
migrations add the new columns and change the types, and the code follows.

### Other databases

```sh
design2ddl -driver sqlite -out shop.sql shop.mmd
sqlite3 shop.db < shop.sql
generate_db -driver sqlite -db_url file:shop.db -lang rust -dst_path ./src/db
```

## Go API

```go
src, _ := os.ReadFile("shop.dbml")
m, err := design.Parse(design.Detect("shop.dbml", string(src)), string(src))
if err != nil {
return err // line numbers point into the design
}
ddl, err := m.DDL(schema.MySQL) // one script
stmts, err := m.Statements(schema.Oracle) // []Statement{Kind, Table, SQL}, in order, without ';'
files, err := m.MigrationFiles() // "table/users.ddl" → PostgreSQL DDL
s, err := schema.FromDDL(ddl, schema.MySQL, "shop") // straight on to the code generators
```

`design.Model` is plain data (tables, columns, enums, references): build or change it
in code before writing the DDL.

## One design, four databases

The DDL is written for each database, not for the lowest common denominator:

| Design                   | PostgreSQL                | MySQL / MariaDB                   | SQLite                        | Oracle                                                |
|--------------------------|---------------------------|-----------------------------------|-------------------------------|-------------------------------------------------------|
| `int` + increment        | `serial` (`bigserial` …)  | `int NOT NULL AUTO_INCREMENT`     | `integer PRIMARY KEY` (rowid) | `NUMBER(10) GENERATED BY DEFAULT ON NULL AS IDENTITY` |
| `varchar(n)`             | `varchar(n)`              | `varchar(n)`                      | `varchar(n)`                  | `VARCHAR2(n)`                                         |
| `text`                   | `text`                    | `text`; `varchar(255)` in a key   | `text`                        | `VARCHAR2(4000)`; `VARCHAR2(255)` in a key            |
| `boolean`                | `boolean`                 | `boolean`                         | `boolean`                     | `BOOLEAN` (23ai)                                      |
| `decimal(p,s)`           | `numeric(p,s)`            | `decimal(p,s)`; bare: `(65,30)`   | `decimal(p,s)`                | `NUMBER(p,s)`                                         |
| `float` / `real`         | `double precision`/`real` | `double` / `float`                | `double` / `real`             | `BINARY_DOUBLE` / `BINARY_FLOAT`                      |
| `timestamp`              | `timestamp`               | `datetime`                        | `datetime`                    | `TIMESTAMP`                                           |
| `timestamptz`            | `timestamptz`             | `timestamp`                       | `datetime`                    | `TIMESTAMP WITH TIME ZONE`                            |
| `time`                   | `time`                    | `time`                            | `time`                        | `VARCHAR2(15)`                                        |
| `json`, `jsonb`          | `jsonb`                   | `json`                            | `json` (text)                 | `JSON`                                                |
| `uuid`                   | `uuid`                    | `char(36)`                        | `uuid` (text)                 | `VARCHAR2(36)`                                        |
| `bytes`, `blob`, `bytea` | `bytea`                   | `blob`; `varbinary(255)` in a key | `blob`                        | `BLOB`; `RAW(255)` in a key                           |
| enum                     | `CREATE TYPE … AS ENUM`   | `ENUM('a','b')`                   | `text CHECK (col IN …)`       | `VARCHAR2(n) CHECK (col IN …)`                        |
| `int[]` (array)          | `integer[]`               | `json`                            | `json`                        | `JSON`                                                |
| default `now()`          | `CURRENT_TIMESTAMP`       | `CURRENT_TIMESTAMP`               | `CURRENT_TIMESTAMP`           | `CURRENT_TIMESTAMP`                                   |
| default `uuid()`         | `gen_random_uuid()`       | `(uuid())`                        | — (the application)           | `SYS_GUID()` formatted as a UUID                      |
| table / column note      | `COMMENT ON`              | `COMMENT '…'`                     | `-- …` in the DDL             | `COMMENT ON`                                          |

Also:

- A reference column takes the integer type of the key it references (MySQL refuses
  `int` → `bigint`), and a `serial` key is referenced by a plain integer.
- Tables come in the order of their references. A cycle (`users.team_id → teams`,
  `teams.lead_id → users`) is closed with `ALTER TABLE … ADD CONSTRAINT` at the end;
  SQLite keeps every reference inline, because it checks them only when rows change.
- `ON DELETE`/`ON UPDATE` actions are kept where the database has them: Oracle has no
  `ON UPDATE` and only `CASCADE`/`SET NULL` on delete; InnoDB has no `SET DEFAULT`.
- Names are quoted only when they must be: reserved words (`user`, `order`, `group`),
  mixed case on PostgreSQL (Prisma's `User`), spaces. On Oracle a reserved word is
  quoted in upper case, as Oracle stores unquoted names.
- Generated names of constraints and indexes (`orders_user_id_fkey`,
  `products_category_id_title_idx`) are shortened with a hash to fit 63 (PostgreSQL),
  64 (MySQL) or 128 (Oracle) bytes. A name **you** wrote that is too long is an error,
  because PostgreSQL would cut it silently.
- An index that the primary key or a unique key already covers is not created again (Oracle refuses it).

## DBML

All of [DBML](https://dbml.dbdiagram.io/docs) that describes a schema:

```dbml
Project shop { database_type: 'PostgreSQL' }   // the default -driver

Enum order_status { new  paid  shipped [note: 'left the warehouse'] }

Table users as U [note: 'People who buy'] {
  id integer [pk, increment]
  email varchar(255) [not null, unique, note: 'login']
  created_at timestamptz [not null, default: `now()`]
}

Table orders {
  id bigint [pk, increment]
  user_id integer [not null, ref: > U.id]
  status order_status [not null, default: 'new']
  indexes {
    (user_id, created_at)
    status [name: 'orders_status_idx']
  }
}

Ref: orders.user_id > users.id [delete: cascade]
Ref: products.id <> categories.id                // a junction table products_categories
```

Column settings `pk`, `primary key`, `increment`, `not null`, `null`, `unique`,
`default` (string, number, `true`/`false`, `null`, `` `expression` ``), `note`, `ref`;
table aliases and notes; `indexes` with `pk`, `unique`, `name`; `TablePartial` and
`~partial`; references `>`, `<`, `-` (one-to-one) and `<>` (many-to-many, as dbdiagram
exports it) with `delete`/`update` actions and composite columns `t.(a, b)`; enums;
`'''multi-line'''` strings. Schema prefixes (`public.users`) are dropped. `TableGroup`,
`Note` and `Records` are skipped; indexes on expressions are skipped too, as they have
no portable form.

## Mermaid erDiagram

Mermaid draws relationships between entities, not between columns, so the foreign keys
are found by these rules:

```mermaid
erDiagram
  USERS ||--o{ ORDERS: places
  ORDERS ||--|{ ORDER_ITEMS: contains
  PRODUCTS }o--o{ TAGS: "tagged with"
  USERS {
    int id PK
    varchar(255) email UK "login"
  }
  ORDERS {
    bigint id PK
    int user_id FK
  }
```

- Entity names become snake_case table names (`ORDER_ITEMS` → `order_items`,
  `LineItem` → `line_item`); attributes are `type name PK, FK, UK "comment"`.
- The entity on the **many** side (`o{`, `|{`, `}o`, `}|`) holds the foreign key. In a
  one-to-one relationship it is the entity that has a matching column, else the right one,
  and the key column becomes `UNIQUE`.
- The key column is `<parent>_<pk>`, `<parent>_id` (also singular: `orders` → `order_id`),
  or the only unused `FK` column. When there is none, `<parent>_id` is added: `NOT NULL`
  when the parent side is exactly one (`||`), nullable with `ON DELETE SET NULL` when it is
  optional (`|o`).
- An entity without attributes gets `id int PK`; a single integer primary key named `id`
  is auto-increment; a many-to-many relationship (`}o--o{`) makes a junction table.
- Comments (`%%`), front matter, `direction` and styling lines are skipped. A Markdown
  file works: the first ```` ```mermaid ```` block is read.

## Prisma schema

```prisma
datasource db { provider = "postgresql" }        // the default -driver

model User {
  id        Int      @id @default(autoincrement())
  email     String   @unique @db.VarChar(255)
  createdAt DateTime @default(now()) @map("created_at") @db.Timestamptz(6)
  orders    Order[]
  @@map("users")
}
```

`@id`, `@unique`, `@default` (`autoincrement()`, `now()`, `uuid()`, `dbgenerated("…")`,
literals, enum values), `@map`/`@@map` (the database names are used everywhere),
`@db.*` native types, `?` (nullable), `[]` lists (arrays), `@@id`, `@@unique`,
`@@index`, `@relation(fields, references, onDelete, onUpdate, map)`, enums with
`@map`/`@@map`, `///` doc comments as notes, `@ignore`/`@@ignore`. Relation fields make
no columns. An implicit many-to-many relation (list fields on both sides, no
`@relation(fields)`) becomes a junction table `<a>_<b>`, not Prisma's `_AToB`.
`cuid()`, `nanoid()` and `@updatedAt` are made by Prisma Client, so the DDL has no
default for them.

## D2 sql_table

```d2
users: {
  shape: sql_table
  id: int {constraint: primary_key}
  email: varchar(255) {constraint: unique}
}
orders: {
  shape: sql_table
  id: bigint {constraint: primary_key}
  user_id: int {constraint: foreign_key}
}
orders.user_id -> users.id
```

Each child of a `sql_table` shape is a column, its label the type; constraints
`primary_key`, `unique`, `foreign_key`. A connection between two columns is a foreign
key from the source column (`<-` reverses it). Tables may sit inside containers
(`shop.orders.user_id -> shop.users.id`). Other shapes, styles, `vars`, `classes`,
globs and imports are skipped. As in Mermaid, a single integer key named `id` is
auto-increment.

## draw.io

Draw the tables with the shapes of the **Entity Relation** library:

- **Table** (`shape=table`): the title is the table name, each row a column. A row has a
  key cell (`PK`, `FK`, `UK`, `PK,FK`) and the name. The type is either in the same cell (`id int`,
  `email varchar(120) NOT NULL UNIQUE`) or in a cell of its own.
- **Entity** and other lists (`swimlane`): each line is a column: `+ id: integer PK`,
  `title varchar(200) NOT NULL`.

A column without a type is `text`; `id` alone is an integer primary key. A connector
between two rows is a foreign key from the row on the "many" end (`ERmany`,
`ERzeroToMany`, `ERoneToMany`). Without one, it goes from the row marked `FK`, else from
the source of the connector. A connector between two tables gets its key column by the
rules of Mermaid. Both a saved `.drawio` file (pages plain or compressed, several pages)
and a bare `<mxGraphModel>` (Extras > Edit Diagram) work; HTML labels are read as text.

## PlantUML IE

```plantuml
@startuml
entity "Customer" as customer {
  *id : int <<generated>>
  --
  *email : varchar(120) <<unique>>
}
entity order {
  *id : bigint
  --
  *customer_id : int <<FK>>
}
customer ||--o{ order
@enduml
```

Entities are `entity`, `class` or `table` (and the `table(name)` macro). The fields
above the first separator (`--`, `==`, `..`, `__`) are the primary key, unless a field
says `<<PK>>`. `*` makes a field NOT NULL. These mark fields: `<<PK>>`, `<<FK>>`,
`<<unique>>`, `<<generated>>`, and the macros `primary_key(x)`, `foreign_key(x)`,
`unique(x)`, `not_null(x)`, `column(x)`. Relationships use the crow's-foot ends of
Mermaid (`||--o{`) and get their keys by its rules; a plain `a --> b` means a references
b. Notes, packages, `skinparam`, `!define` and comments are skipped.

## OpenAPI / Swagger

The data model of an API document becomes the tables: `components.schemas` (OpenAPI 3.0,
3.1) or `definitions` (Swagger 2), YAML or JSON.

- An object schema is a table (`User` → `users`). Its properties become snake_case
  columns; `required` ones are NOT NULL; `allOf` joins the properties of its parts.
- A schema used only as a part of `allOf` (`BaseEntity`) gets no table of its own.
- `id` is the primary key (an integer `id` is auto-increment), and `x-primary-key: true`
  marks another column. A table without a key gets `id integer`.
- Types:
    - string formats `date`, `date-time`, `time`, `uuid`, `byte`/`binary`; `maxLength`
      makes `varchar(n)`
    - `int64` is `bigint`; `float` is `real`, `double` is `double precision`, any other
      number is `numeric`
    - an inline string `enum` becomes an enum type `<table>_<column>`; an enum schema is an
      enum type
    - an inline object, a map or an array of objects is `json`; an array of scalars is an
      array
- A `$ref` to another table (`customer: $ref Customer`) is the foreign key `customer_id`;
  `oneOf`/`allOf` of one `$ref`, nullable or not, counts too. An array of `$ref`
  (`orders: [Order]`) puts the key into the other table.

## How it is checked

The test designs in [generators/design/testdata](../generators/design/testdata) are
written to [golden DDL files](../generators/design/testdata/golden) for the four
databases, read back with `schema.FromDDL`, and were applied to live PostgreSQL 16,
MySQL 8, MariaDB 11, SQLite and Oracle 23ai: the tables, types, keys, nullability and
auto-increment columns read from each database matched the DDL. The PostgreSQL
migration files were applied twice with `dbEngine.NewDB`; the second run changes nothing.
On MariaDB `json` is an alias of `longtext`, so the code generators see those columns as text.
The draw.io, PlantUML and OpenAPI samples (`shop.drawio`, `shop.puml`, `shop.openapi.yaml`)
have golden files for the four databases, read back with `schema.FromDDL`. So far only
their PostgreSQL DDL has been applied to a live database (PostgreSQL 16).
