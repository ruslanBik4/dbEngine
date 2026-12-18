#!/bin/sh
# Starts the dbEngine MCP server for the Gemini CLI extension.
#
# The server binary is taken, in this order, from:
#   1. $DBENGINE_MCP — a binary you built or installed yourself (an extension setting);
#   2. a copy already downloaded for this extension version;
#   3. the GitHub release of that version (checked against its SHA256SUMS);
#   4. `go install`, when Go is installed (the first build takes about a minute:
#      if Gemini CLI gives up waiting, restart it once the build is done).
# Everything except the MCP messages goes to stderr.
set -eu

VERSION="v1.2.39"
REPO="ruslanBik4/dbEngine"
HOME_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/dbengine-mcp"
BIN_DIR="$HOME_DIR/bin"

if [ -n "${DBENGINE_MCP:-}" ]; then
  exec "$DBENGINE_MCP" "$@"
fi

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  darwin | linux) ;;
  mingw* | msys* | cygwin*) os=windows ;;
  *) echo "dbengine extension: no release build for $os; set DBENGINE_MCP to a dbengine-mcp binary" >&2; exit 1 ;;
esac
arch=$(uname -m)
case "$arch" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "dbengine extension: no release build for $arch; set DBENGINE_MCP to a dbengine-mcp binary" >&2; exit 1 ;;
esac
ext=""
[ "$os" = windows ] && ext=".exe"

BIN="$BIN_DIR/dbengine-mcp-$VERSION$ext"
if [ -x "$BIN" ]; then
  exec "$BIN" "$@"
fi
mkdir -p "$BIN_DIR"

fetch() { # url file
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 2 -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1"
  else
    return 1
  fi
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1
  elif command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

asset="dbengine-mcp_${os}_${arch}$ext"
base="${DBENGINE_MCP_BASE_URL:-https://github.com/$REPO/releases/download/$VERSION}"
tmp="$BIN.$$.tmp"
if fetch "$base/$asset" "$tmp" 2>/dev/null && fetch "$base/SHA256SUMS" "$tmp.sums" 2>/dev/null; then
  want=$(grep " $asset\$" "$tmp.sums" | cut -d' ' -f1)
  got=$(sha256 "$tmp")
  rm -f "$tmp.sums"
  if [ -n "$want" ] && [ "$want" = "$got" ]; then
    chmod +x "$tmp" && mv -f "$tmp" "$BIN"
    echo "dbengine extension: downloaded dbengine-mcp $VERSION" >&2
    exec "$BIN" "$@"
  fi
  echo "dbengine extension: the checksum of $asset does not match SHA256SUMS; not using it" >&2
fi
rm -f "$tmp" "$tmp.sums"

if command -v go >/dev/null 2>&1; then
  echo "dbengine extension: building dbengine-mcp $VERSION with go install (about a minute, once)" >&2
  GOBIN="$BIN_DIR" go install "github.com/$REPO/cmd/dbengine-mcp@$VERSION" >&2
  mv -f "$BIN_DIR/dbengine-mcp$ext" "$BIN"
  exec "$BIN" "$@"
fi

echo "dbengine extension: cannot get dbengine-mcp $VERSION: no release download and no Go." >&2
echo "Install Go 1.27+ (https://go.dev/dl) or build it and set DBENGINE_MCP to its path." >&2
exit 1
