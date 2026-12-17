#!/usr/bin/env bash
# Publishes plugins/dbengine-gemini to its own repository, where Gemini CLI and
# its extension gallery expect gemini-extension.json: at the repository root.
#
# Create the empty public repository once (github.com/new, name dbengine-gemini,
# no README), add the topic gemini-cli-extension under About, then run:
#
#   scripts/publish-gemini.sh            # commit, tag v<version> and push
#   DRY_RUN=1 scripts/publish-gemini.sh  # only build the tree into ./.gemini-build
#
# The version is the "version" of gemini-extension.json (make patch keeps it in
# step with the dbEngine tag). The gallery indexes tagged repositories daily.
set -euo pipefail

REPO="${REPO:-ruslanBik4/dbengine-gemini}"
REMOTE="${REMOTE:-https://github.com/$REPO.git}"
SOURCE_REPO="${SOURCE_REPO:-ruslanBik4/dbEngine}"
BRANCH="${BRANCH:-main}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SRC="$ROOT/plugins/dbengine-gemini"
OUT="${OUT:-$ROOT/.gemini-build}"
BLOB="https://github.com/$SOURCE_REPO/blob/master"

version=$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]+)".*/\1/p' "$SRC/gemini-extension.json" | head -n 1)
if [[ -z "$version" ]]; then
  echo "no \"version\" in $SRC/gemini-extension.json" >&2
  exit 1
fi
tag="v$version"

if [[ -z "${DRY_RUN:-}" ]]; then
  if ! git ls-remote "$REMOTE" >/dev/null 2>&1; then
    echo "$REMOTE does not exist yet: create the empty public repository $REPO" >&2
    echo "(github.com/new, no README) and add the topic gemini-cli-extension." >&2
    exit 1
  fi
  if git ls-remote --tags "$REMOTE" "refs/tags/$tag" | grep -q .; then
    echo "$REPO already has $tag: run make patch (or bump the version) first" >&2
    exit 1
  fi
  rm -rf "$OUT"
  git clone --quiet "$REMOTE" "$OUT"
  git -C "$OUT" checkout --quiet -B "$BRANCH"
else
  mkdir -p "$OUT"
fi

# replace the tree, keeping the clone's .git
find "$OUT" -mindepth 1 -maxdepth 1 ! -name .git -exec rm -rf {} +
cp -R "$SRC"/. "$OUT"/
cp "$ROOT/LICENSE" "$OUT/LICENSE"
chmod +x "$OUT/scripts/dbengine-mcp.sh"
# links back into the dbEngine repository become absolute
sed -i.bak -e "s#(\.\./\.\./\([^)]*\))#(${BLOB}/\1)#g" "$OUT/README.md" && rm -f "$OUT/README.md.bak"

if [[ -n "${DRY_RUN:-}" ]]; then
  echo "dbengine-gemini $tag written to $OUT"
  exit 0
fi

cd "$OUT"
git add -A
if ! git diff --cached --quiet; then
  git commit --quiet -m "dbengine-gemini $tag (dbEngine $(git -C "$ROOT" rev-parse --short HEAD))"
fi
git tag -a "$tag" -m "dbengine-gemini $tag"
git push --quiet -u origin "$BRANCH"
git push --quiet origin "$tag"
echo "published $REPO $tag: gemini extensions install https://github.com/$REPO"
