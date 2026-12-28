#!/usr/bin/env bash
# gctx: one word shortcuts around gitcontext for everyday agent work.
#
#   gctx copy  [flags]          whole repo context to the clipboard
#   gctx pr    [base] [flags]   only what this branch changed vs base (default: main/master), with diff
#   gctx wip   [flags]          only uncommitted changes, with diff
#   gctx ask   "question" [flags]   pipe context into an agent CLI (claude, codex, gemini or aider)
#   gctx file  [flags]          write gitcontext.md in the repo root
#
# Any extra flags are passed to gitcontext, e.g. gctx copy --focus src/api --max-tokens 60000
set -euo pipefail

GC="${GITCONTEXT_BIN:-gitcontext}"
command -v "$GC" >/dev/null || { echo "gctx: gitcontext not found in PATH" >&2; exit 1; }
git rev-parse --is-inside-work-tree >/dev/null 2>&1 || { echo "gctx: not inside a git repository" >&2; exit 1; }

default_base() {
  local b
  for b in main master trunk develop; do
    if git show-ref --verify --quiet "refs/heads/$b" || git show-ref --verify --quiet "refs/remotes/origin/$b"; then
      echo "$b"; return
    fi
  done
  echo "HEAD~1"
}

pick_agent() {
  local a
  for a in ${GCTX_AGENT:-} claude codex gemini aider; do
    command -v "$a" >/dev/null && { echo "$a"; return; }
  done
  return 1
}

cmd="${1:-copy}"; [[ $# -gt 0 ]] && shift

case "$cmd" in
  copy)
    exec "$GC" --copy "$@"
    ;;
  file)
    exec "$GC" "$@"
    ;;
  pr)
    base="$(default_base)"
    if [[ $# -gt 0 && "$1" != -* ]]; then base="$1"; shift; fi
    exec "$GC" --changed --base "$base" --diff --copy "$@"
    ;;
  wip)
    exec "$GC" --changed --diff --copy "$@"
    ;;
  ask)
    [[ $# -gt 0 ]] || { echo 'usage: gctx ask "question" [flags]' >&2; exit 2; }
    question="$1"; shift
    agent="$(pick_agent)" || { echo "gctx: no agent CLI found (set GCTX_AGENT)" >&2; exit 1; }
    ctx="$("$GC" --format xml -o - -q --task "$question" "$@")"
    case "$agent" in
      claude) printf '%s' "$ctx" | claude -p "$question" ;;
      codex)  printf '%s' "$ctx" | codex exec "$question" ;;
      gemini) printf '%s' "$ctx" | gemini -p "$question" ;;
      aider)  tmp="$(mktemp)"; printf '%s' "$ctx" > "$tmp"; aider --read "$tmp" --message "$question"; rm -f "$tmp" ;;
    esac
    ;;
  -h|--help|help)
    sed -n '2,11p' "$0" | sed 's/^# \{0,1\}//'
    ;;
  *)
    echo "gctx: unknown command '$cmd' (copy, pr, wip, ask, file)" >&2
    exit 2
    ;;
esac
