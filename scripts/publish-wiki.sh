#!/usr/bin/env bash
# Publishes docs/*.md to the GitHub wiki of the repository.
#
# The wiki git repository exists only after its first page was created in the
# web UI (Wiki tab -> "Create the first page" -> Save). Then run:
#
#   scripts/publish-wiki.sh            # commit and push
#   DRY_RUN=1 scripts/publish-wiki.sh  # only build the pages into ./.wiki-build
set -euo pipefail

REPO="${REPO:-ruslanBik4/dbEngine}"
BRANCH="${BRANCH:-master}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WIKI_DIR="${WIKI_DIR:-$ROOT/.wiki-build}"
BLOB="https://github.com/$REPO/blob/$BRANCH"
TREE="https://github.com/$REPO/tree/$BRANCH"

# docs file -> wiki page name
pages=(
  "README.md:Home"
  "getting-started.md:Getting-Started"
  "databases.md:Databases"
  "migrations.md:Migrations"
  "query-builder.md:Query-Builder"
  "code-generation.md:Code-Generation"
  "other-languages.md:Other-Languages"
  "design-import.md:From-a-Design"
  "claude-plugin.md:Claude-Plugin"
  "desktop-app.md:Desktop-App"
  "x402-service.md:Paid-Codegen-API"
  "configuration.md:Configuration"
  "importing-data.md:Importing-Data"
  "troubleshooting.md:Troubleshooting"
)

if [[ -z "${DRY_RUN:-}" ]]; then
  if ! git ls-remote "https://github.com/$REPO.wiki.git" HEAD >/dev/null 2>&1; then
    echo "The wiki of $REPO does not exist yet. Open https://github.com/$REPO/wiki," >&2
    echo "click \"Create the first page\", save it, and run this script again." >&2
    echo "(If there is no Wiki tab: Settings -> General -> Features -> Wikis.)" >&2
    exit 1
  fi
  rm -rf "$WIKI_DIR"
  git clone --depth 1 "https://github.com/$REPO.wiki.git" "$WIKI_DIR"
else
  mkdir -p "$WIKI_DIR"
fi

sed_args=()
for p in "${pages[@]}"; do
  file="${p%%:*}" page="${p##*:}"
  # (file.md) and (file.md#anchor) -> (Page) and (Page#anchor)
  sed_args+=(-e "s#(${file})#(${page})#g" -e "s#(${file}\##(${page}\##g")
done
# links out of docs/ -> absolute GitHub links
sed_args+=(
  -e "s#(\.\./examples/\{0,1\}\([^)]*\))#(${TREE}/examples/\1)#g"
  -e "s#(\.\./\([^)]*\.[a-z]*\))#(${BLOB}/\1)#g"
  -e "s#(\.\./\([^)]*\))#(${TREE}/\1)#g"
)

for p in "${pages[@]}"; do
  file="${p%%:*}" page="${p##*:}"
  {
    sed "${sed_args[@]}" "$ROOT/docs/$file"
    printf '\n---\n_This page is generated from [docs/%s](%s/docs/%s). Edit it there._\n' "$file" "$BLOB" "$file"
  } > "$WIKI_DIR/$page.md"
done

{
  echo "**[Home](Home)**"
  echo
  for p in "${pages[@]:1}"; do
    page="${p##*:}"
    echo "- [${page//-/ }]($page)"
  done
  echo
  echo "[Examples]($TREE/examples) · [API reference](https://pkg.go.dev/github.com/$REPO/dbEngine)"
} > "$WIKI_DIR/_Sidebar.md"

if [[ -n "${DRY_RUN:-}" ]]; then
  echo "pages written to $WIKI_DIR"
  exit 0
fi

cd "$WIKI_DIR"
git add -A
if git diff --cached --quiet; then
  echo "wiki is up to date"
  exit 0
fi
git commit -m "Sync wiki from docs/ ($(git -C "$ROOT" rev-parse --short HEAD))"
git push
