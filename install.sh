#!/usr/bin/env bash
# install.sh: build gitcontext and the gctx helper into ~/.local/bin
#
#   ./install.sh               install
#   ./install.sh --uninstall   remove
set -euo pipefail

BIN_DIR="${GITCONTEXT_BIN_DIR:-$HOME/.local/bin}"
say() { printf '\033[1m==>\033[0m %s\n' "$*"; }

if [[ "${1:-}" == "--uninstall" ]]; then
  rm -f "$BIN_DIR/gitcontext" "$BIN_DIR/gctx"
  say "removed gitcontext and gctx from $BIN_DIR"
  exit 0
fi

command -v git >/dev/null || { echo "git is required" >&2; exit 1; }
command -v go  >/dev/null || { echo "Go 1.24+ is required: https://go.dev/dl/" >&2; exit 1; }

cd "$(dirname "$0")"
mkdir -p "$BIN_DIR"
say "building gitcontext"
go build -trimpath -ldflags "-s -w" -o "$BIN_DIR/gitcontext" .
install -m 0755 scripts/gctx.sh "$BIN_DIR/gctx"
say "installed $BIN_DIR/gitcontext and $BIN_DIR/gctx"
case ":$PATH:" in *":$BIN_DIR:"*) ;; *) say "add this to your shell rc: export PATH=\"$BIN_DIR:\$PATH\"" ;; esac
"$BIN_DIR/gitcontext" version
