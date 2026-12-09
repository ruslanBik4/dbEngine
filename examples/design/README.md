# From a design to code

[shop.dbml](shop.dbml) is a shop designed on [dbdiagram.io](https://dbdiagram.io): users, categories,
products, orders and order items, an `order_status` enum and a many-to-many reference between
products and categories. Paste it there to see the diagram.

Turn it into DDL for the database you use:

```sh
go run github.com/ruslanBik4/dbEngine/cmd/design2ddl shop.dbml                 # PostgreSQL (the design says so)
go run github.com/ruslanBik4/dbEngine/cmd/design2ddl -driver mysql shop.dbml   # or sqlite | oracle
go run github.com/ruslanBik4/dbEngine/cmd/design2ddl -driver all -out ddl shop.dbml
```

Or build the PostgreSQL database and generate code from it in two commands:

```sh
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/dbengine?sslmode=disable"
go run github.com/ruslanBik4/dbEngine/cmd/design2ddl -migrations cfg/DB shop.dbml
go run github.com/ruslanBik4/dbEngine/cmd/generate_db -db_url "$DATABASE_URL" -src_path cfg \
    -lang python -dst_path ./shop_db       # or go | csharp | rust | kotlin | cpp
```

Change the design and run both commands again: dbEngine migrations add the new columns and change
the types, and the code follows. The same works with a Mermaid `erDiagram`, a Prisma schema or a D2
diagram: see [docs/design-import.md](../../docs/design-import.md) and the designs in
[generators/design/testdata](../../generators/design/testdata).
