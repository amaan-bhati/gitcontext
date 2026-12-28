// Command gitcontext packages the relevant parts of a repository into one
// shareable file for AI coding agents.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/amaan-bhati/gitcontext/internal/gitinfo"
	"github.com/amaan-bhati/gitcontext/internal/rank"
	"github.com/amaan-bhati/gitcontext/internal/redact"
	"github.com/amaan-bhati/gitcontext/internal/render"
	"github.com/amaan-bhati/gitcontext/internal/scan"
)

var version = "0.1.0"

const usage = `gitcontext: package repository context into one file for AI coding agents

Usage:
  gitcontext [flags] [path]

Examples:
  gitcontext                              write gitcontext.md for the whole repo
  gitcontext --copy                       copy it to the clipboard instead
  gitcontext --changed --base main --diff only what your branch touches, plus the diff
  gitcontext --focus src/auth --max-tokens 50000
  gitcontext --format xml -o - | claude -p "review this"
  gitcontext --list                       show what would be included and why

Flags:
`

type list []string

func (l *list) String() string { return strings.Join(*l, ",") }
func (l *list) Set(v string) error {
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			*l = append(*l, p)
		}
	}
	return nil
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) > 0 && (args[0] == "version" || args[0] == "--version") {
		fmt.Println("gitcontext", version)
		return 0
	}
	var include, exclude, focus list
	fs := flag.NewFlagSet("gitcontext", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage); fs.PrintDefaults() }
	out := fs.String("o", "", "output file, - for stdout (default gitcontext.<ext> in the repo root)")
	format := fs.String("format", "md", "output format: md, xml or json")
	toClip := fs.Bool("copy", false, "copy to the clipboard instead of writing a file")
	maxTokens := fs.Int("max-tokens", 120000, "token budget for the whole bundle (0 = unlimited)")
	maxKB := fs.Int("max-file-kb", 256, "skip files larger than this")
	fs.Var(&include, "include", "only files matching these globs (repeatable, comma separated)")
	fs.Var(&exclude, "exclude", "drop files matching these globs (repeatable, comma separated)")
	fs.Var(&focus, "focus", "boost these paths to the top (repeatable, comma separated)")
	changed := fs.Bool("changed", false, "only files changed on this branch and in the work tree")
	base := fs.String("base", "", "base ref for --changed and --diff, e.g. main")
	diff := fs.Bool("diff", false, "include the diff (vs --base, or uncommitted changes)")
	commits := fs.Int("commits", 10, "number of recent commits to include")
	task := fs.String("task", "", "task or question for the agent, placed at the top")
	untracked := fs.Bool("untracked", true, "include untracked files that are not ignored")
	noRedact := fs.Bool("no-redact", false, "do not mask secret-looking values")
	listOnly := fs.Bool("list", false, "print the ranked file list and exit")
	quiet := fs.Bool("q", false, "no summary on stderr")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	dir := "."
	if fs.NArg() > 0 {
		dir = fs.Arg(0)
	}
	if _, err := exec.LookPath("git"); err != nil {
		return fail(errors.New("git binary not found in PATH"))
	}
	root, err := scan.Root(dir)
	if err != nil {
		return fail(err)
	}
	ext := map[string]string{"md": "md", "markdown": "md", "xml": "xml", "json": "json"}[*format]
	if ext == "" {
		return fail(fmt.Errorf("unknown format %q (use md, xml or json)", *format))
	}

	files, skipped, err := scan.List(scan.Options{
		Repo: root, Include: include, Exclude: exclude, MaxBytes: int64(*maxKB) * 1024,
		Changed: *changed, Base: *base, Untracked: *untracked,
	})
	if err != nil {
		return fail(err)
	}

	diffBase := ""
	if *diff {
		diffBase = "HEAD"
		if *base != "" {
			diffBase = *base
		}
	}
	info := gitinfo.Collect(root, *commits, diffBase, 200_000)

	all := make([]string, 0, len(files))
	for _, f := range files {
		all = append(all, f.Path)
	}
	header := render.Tree(info.Name, all, nil)
	reserved := rank.Tokens(int64(len(header)+len(info.Diff)+len(strings.Join(info.Commits, "\n"))+len(*task))) + 400
	kept, dropped := rank.Fit(files, focus, *maxTokens, reserved)

	if *listOnly {
		fmt.Printf("%-6s %-7s %s\n", "SCORE", "TOKENS", "PATH")
		for _, e := range kept {
			fmt.Printf("%-6d %-7d %s\n", e.Score, e.Tokens, e.Path)
		}
		for _, e := range dropped {
			fmt.Printf("%-6d %-7d %s  (over budget)\n", e.Score, e.Tokens, e.Path)
		}
		for _, s := range skipped {
			fmt.Printf("%-6s %-7s %s  (%s)\n", "-", "-", s.Path, s.Reason)
		}
		return 0
	}

	doc := render.Doc{Generated: time.Now().UTC().Truncate(time.Second), Task: *task, Repo: info}
	omitted := map[string]bool{}
	var langs []string
	for _, e := range kept {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.Path)))
		if err != nil {
			doc.Omitted = append(doc.Omitted, render.Omitted{Path: e.Path, Reason: "unreadable"})
			continue
		}
		content := string(b)
		if !*noRedact {
			var n int
			content, n = redact.String(content)
			doc.Redacted += n
		}
		doc.Files = append(doc.Files, render.File{Path: e.Path, Lang: e.Lang, Tokens: rank.Tokens(int64(len(content))), Changed: e.Changed, Content: content})
		langs = append(langs, e.Lang)
	}
	if !*noRedact && doc.Repo.Diff != "" {
		var n int
		doc.Repo.Diff, n = redact.String(doc.Repo.Diff)
		doc.Redacted += n
	}
	for _, e := range dropped {
		omitted[e.Path] = true
		doc.Omitted = append(doc.Omitted, render.Omitted{Path: e.Path, Reason: "over token budget"})
		langs = append(langs, e.Lang)
	}
	for _, s := range skipped {
		doc.Omitted = append(doc.Omitted, render.Omitted{Path: s.Path, Reason: s.Reason})
	}
	doc.Languages = render.Languages(langs)
	doc.Tree = render.Tree(info.Name, all, omitted)

	var buf bytes.Buffer
	switch ext {
	case "md":
		err = render.Markdown(&buf, doc)
	case "xml":
		err = render.XML(&buf, doc)
	case "json":
		err = render.JSON(&buf, doc)
	}
	if err != nil {
		return fail(err)
	}
	doc.Tokens = rank.Tokens(int64(buf.Len()))
	if ext != "json" {
		// re-render so the header shows the final estimate
		buf.Reset()
		if ext == "md" {
			_ = render.Markdown(&buf, doc)
		} else {
			_ = render.XML(&buf, doc)
		}
	} else {
		buf.Reset()
		_ = render.JSON(&buf, doc)
	}

	dest := ""
	switch {
	case *toClip:
		if err := copyToClipboard(buf.Bytes()); err != nil {
			return fail(err)
		}
		dest = "clipboard"
	case *out == "-":
		if _, err := io.Copy(os.Stdout, &buf); err != nil {
			return fail(err)
		}
		dest = "stdout"
	default:
		path := *out
		if path == "" {
			path = filepath.Join(root, "gitcontext."+ext)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			return fail(err)
		}
		dest = path
	}
	if !*quiet {
		fmt.Fprintf(os.Stderr, "✔ gitcontext → %s · %d files · ~%d tokens · %d omitted", dest, len(doc.Files), doc.Tokens, len(doc.Omitted))
		if doc.Redacted > 0 {
			fmt.Fprintf(os.Stderr, " · %d secrets redacted", doc.Redacted)
		}
		fmt.Fprintln(os.Stderr)
	}
	return 0
}

func copyToClipboard(b []byte) error {
	var candidates [][]string
	switch runtime.GOOS {
	case "darwin":
		candidates = [][]string{{"pbcopy"}}
	case "windows":
		candidates = [][]string{{"clip"}}
	default:
		candidates = [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}, {"clip.exe"}}
	}
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Stdin = bytes.NewReader(b)
		return cmd.Run()
	}
	return errors.New("no clipboard tool found (pbcopy, wl-copy, xclip, xsel or clip)")
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "gitcontext:", err)
	return 2
}
