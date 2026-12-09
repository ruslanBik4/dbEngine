#!/usr/bin/env bash
# Regenerates the code of every language example from the SQLite shop schema of
# examples/codegen-sqlite. Run from this folder: ./generate.sh
set -euo pipefail
cd "$(dirname "$0")"
root=../..
db="$PWD/shop.db"
rm -f "$db"
(cd ../codegen-sqlite && go run ./initdb -db "$db")

gen() { # lang dst package
  (cd "$root" && go run ./cmd/generate_db -driver sqlite -db_url "file:$db" -src_path examples/languages \
    -lang "$1" -dst_path "examples/languages/$2" -package "$3")
}
gen csharp csharp/Data Shop.Data
gen rust rust/src/db db
gen kotlin kotlin/src/main/kotlin/shop/db shop.db
gen cpp cpp/db shop
gen python python/shop_db shop_db
