# gitcontext 📦

**Package the relevant parts of a repository into one shareable file for AI coding agents.**

One command turns a repo (or just your branch's changes) into a single Markdown, XML or JSON bundle: overview, file tree, recent commits, diff and the most important files, ranked and trimmed to a token budget, with secrets masked. Paste it into any chat, attach it to an issue, or pipe it straight into `claude`, `codex`, `gemini` or `aider`.

```text
$ gitcontext --copy
✔ gitcontext → clipboard · 42 files · ~38211 tokens · 7 omitted · 1 secrets redacted
```

Go standard library + bash. No dependencies, no network calls.

---

## Install

```bash
git clone https://github.com/amaan-bhati/gitcontext.git
cd gitcontext && ./install.sh          # installs gitcontext + gctx to ~/.local/bin
```

Or with Go only: `go install github.com/amaan-bhati/gitcontext@latest` (Go 1.24+).

---

## Usage

```bash
gitcontext                                  # writes gitcontext.md in the repo root
gitcontext --copy                           # to the clipboard
gitcontext -o - --format xml                # to stdout as XML (best for Claude)
gitcontext --changed --base main --diff     # only your branch's files + the diff
gitcontext --focus src/auth,api/            # push these paths to the top
gitcontext --max-tokens 50000               # fit a smaller context window
gitcontext --include '**/*.go' --exclude '**/*_test.go'
gitcontext --task "Why does login fail on Safari?"   # puts the task at the top
gitcontext --list                           # dry run: ranked files, tokens, skip reasons
```

### The `gctx` shortcuts (bash)

| Command | Does |
| --- | --- |
| `gctx copy` | Whole repo to the clipboard |
| `gctx pr [base]` | Branch changes vs `main`/`master` + diff, to the clipboard |
| `gctx wip` | Uncommitted changes + diff, to the clipboard |
| `gctx ask "question"` | Pipes the bundle into the first agent CLI found (`claude`, `codex`, `gemini`, `aider`, or `$GCTX_AGENT`) |
| `gctx file` | Writes `gitcontext.md` |

Extra flags pass through: `gctx pr main --focus src/api`.

### Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-o` | `gitcontext.<ext>` | Output file, `-` for stdout |
| `--format` | `md` | `md`, `xml` or `json` |
| `--copy` | `false` | Copy to the clipboard (pbcopy, wl-copy, xclip, xsel, clip) |
| `--max-tokens` | `120000` | Budget for the whole bundle, `0` = unlimited |
| `--max-file-kb` | `256` | Skip files larger than this |
| `--include` / `--exclude` | | Globs, repeatable or comma separated (`*`, `**`, `?`) |
| `--focus` | | Paths ranked first |
| `--changed` | `false` | Only files changed vs `--base` plus uncommitted and untracked ones |
| `--base` | | Base ref for `--changed` and `--diff` |
| `--diff` | `false` | Include the diff (vs `--base`, else uncommitted) |
| `--commits` | `10` | Recent commits to include |
| `--task` | | Instruction placed at the top of the bundle |
| `--untracked` | `true` | Include untracked, non ignored files |
| `--no-redact` | `false` | Keep secret-looking values as they are |
| `--list` | `false` | Print the ranking and exit |
| `-q` | `false` | No summary line |

### `.gitcontextignore`

Same syntax as `.gitignore`, for files you want in git but not in agent context:

```gitignore
docs/legacy/
**/*.generated.ts
fixtures/
```

---

## How it works

```mermaid
flowchart LR
    A[git ls-files<br/>respects .gitignore] --> B[filter<br/>defaults, .gitcontextignore,<br/>--include/--exclude,<br/>size, binary, --changed]
    B --> C[rank<br/>score every file]
    C --> D[fit<br/>greedy fill to --max-tokens]
    D --> E[read + redact secrets]
    G[git metadata<br/>branch, remote, commits, diff] --> F
    E --> F[render<br/>md / xml / json]
    F --> O{output}
    O --> O1[file]
    O --> O2[stdout / agent CLI]
    O --> O3[clipboard]
```

**Ranking.** Each file gets a score, highest first:

| Signal | Effect |
| --- | --- |
| `AGENTS.md`, `CLAUDE.md`, `.cursorrules` | 100 |
| Root `README` | 95 |
| Manifests: `go.mod`, `package.json`, `Cargo.toml`, `pyproject.toml`... | 90 |
| Build files: `Makefile`, `Dockerfile`, compose, `.env.example` | 75 |
| Entry points: `main.*`, `index.*`, `app.*`, `server.*`, `page.*`... | 70 |
| Changed on this branch / in the work tree | +60 |
| Matches `--focus` | +80 |
| Tests, fixtures, docs, scripts, deep paths, unknown types | penalties |

**Budget.** Tokens are estimated as `bytes / 4`. The header, tree, commits and diff are reserved first, then files are added in rank order until the budget is full. Everything left out is still listed in the tree as `(omitted)` and in the omitted section with the reason, so the agent knows it exists.

**Safety.** Lockfiles, build output, media and binaries are skipped by default. AWS, GitHub, GitLab, OpenAI, Anthropic, Stripe, Google, Slack, npm tokens, JWTs, private keys, passwords in connection strings and `password = "..."` style assignments are replaced with `[REDACTED:<kind>]`. Credentials in the remote URL are stripped. Always review a bundle before sharing it publicly.

### Layout

```text
main.go                       # CLI and orchestration
install.sh                    # bash installer
scripts/gctx.sh               # bash shortcuts: copy, pr, wip, ask, file
internal/scan/scan.go         # file listing, globs, filters, language detection
internal/rank/rank.go         # scoring and token budget
internal/redact/redact.go     # secret masking
internal/gitinfo/gitinfo.go   # branch, remote, commits, diff
internal/render/render.go     # tree + markdown / xml / json writers
```
