#!/bin/sh
# Checks the tools needed to build the academy and says how to get the missing ones.
# Usage: scripts/check-tools.sh [path-to-go]
GO="${1:-go}"
missing=0
need() { echo "missing: $1" >&2; echo "   $2" >&2; missing=1; }

# version_ge A B: true when version A >= version B
version_ge() { [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n 1)" = "$2" ]; }

want_go=$(sed -n 's/^go \([0-9.]*\)$/\1/p' "$(dirname "$0")/../go.mod")
if ! command -v "$GO" >/dev/null 2>&1; then
  need "Go $want_go or newer" "https://go.dev/dl/ or: sudo apt install golang"
else
  have_go=$("$GO" env GOVERSION | sed 's/^go//')
  version_ge "$have_go" "$want_go" || need "Go $want_go or newer (found $have_go)" "https://go.dev/dl/"
  # SQLite is C code: without a compiler Go would build a binary that stops at start
  cc=$("$GO" env CC); cc=${cc%% *}
  command -v "${CC:-$cc}" >/dev/null 2>&1 || need "a C compiler (${CC:-$cc})" "sudo apt install build-essential"
fi

if ! command -v node >/dev/null 2>&1 || ! command -v npm >/dev/null 2>&1; then
  need "Node.js 20.19 or newer, with npm" "https://nodejs.org/ or: sudo apt install nodejs npm"
else
  have_node=$(node --version | sed 's/^v//')
  version_ge "$have_node" 20.19 || need "Node.js 20.19 or newer (found $have_node)" "https://nodejs.org/"
fi

[ "$missing" = 0 ] || { echo "Install the tools above, then run make again." >&2; exit 1; }
