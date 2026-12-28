// Package scan lists the files of a repository that are worth sharing.
package scan

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// File is a candidate file.
type File struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Lang    string `json:"language"`
	Changed bool   `json:"changed,omitempty"`
}

// Skipped records why a file was left out.
type Skipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Options control which files are listed.
type Options struct {
	Repo      string
	Include   []string // globs; if set, only matching files are kept
	Exclude   []string // globs to drop
	MaxBytes  int64    // per file size cap
	Changed   bool     // only files changed vs Base plus uncommitted changes
	Base      string   // base ref for Changed, e.g. main
	Untracked bool     // include untracked, non ignored files
}

// DefaultExcludes are noisy files that rarely help an agent.
var DefaultExcludes = []string{
	"**/package-lock.json", "**/yarn.lock", "**/pnpm-lock.yaml", "**/bun.lockb", "**/Cargo.lock",
	"**/go.sum", "**/poetry.lock", "**/Pipfile.lock", "**/composer.lock", "**/Gemfile.lock",
	"**/*.min.js", "**/*.min.css", "**/*.map", "**/*.snap",
	"**/node_modules/**", "**/vendor/**", "**/dist/**", "**/build/**", "**/.next/**", "**/target/**",
	"**/__pycache__/**", "**/.venv/**", "**/coverage/**",
	"**/*.png", "**/*.jpg", "**/*.jpeg", "**/*.gif", "**/*.webp", "**/*.ico", "**/*.pdf", "**/*.zip",
	"**/*.gz", "**/*.tar", "**/*.mp4", "**/*.mov", "**/*.mp3", "**/*.wav", "**/*.woff", "**/*.woff2",
	"**/*.ttf", "**/*.otf", "**/*.eot", "**/*.exe", "**/*.dll", "**/*.so", "**/*.dylib", "**/*.bin",
	"**/*.jar", "**/*.class", "**/*.pyc", "**/*.sqlite", "**/*.db",
	"**/gitcontext.md", "**/gitcontext.xml", "**/gitcontext.json",
}

// Root returns the top level of the repository containing dir.
func Root(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("%s is not inside a git repository", dir)
	}
	return strings.TrimSpace(string(out)), nil
}

// List returns candidate files and the ones skipped, sorted by path.
func List(o Options) ([]File, []Skipped, error) {
	paths, err := gitFiles(o)
	if err != nil {
		return nil, nil, err
	}
	changed := map[string]bool{}
	if o.Changed {
		if changed, err = changedFiles(o.Repo, o.Base); err != nil {
			return nil, nil, err
		}
	}

	excludes := append([]string{}, DefaultExcludes...)
	excludes = append(excludes, readIgnoreFile(filepath.Join(o.Repo, ".gitcontextignore"))...)
	excludes = append(excludes, o.Exclude...)
	exRe := compileAll(excludes)
	inRe := compileAll(o.Include)

	var files []File
	var skipped []Skipped
	for _, p := range paths {
		if o.Changed && !changed[p] {
			continue
		}
		if len(inRe) > 0 && !matchAny(inRe, p) {
			continue
		}
		if matchAny(exRe, p) {
			skipped = append(skipped, Skipped{p, "excluded"})
			continue
		}
		full := filepath.Join(o.Repo, filepath.FromSlash(p))
		st, err := os.Lstat(full)
		if err != nil || !st.Mode().IsRegular() {
			continue // deleted in the work tree, symlink or submodule
		}
		if o.MaxBytes > 0 && st.Size() > o.MaxBytes {
			skipped = append(skipped, Skipped{p, fmt.Sprintf("too large (%d KB)", st.Size()/1024)})
			continue
		}
		if isBinary(full) {
			skipped = append(skipped, Skipped{p, "binary"})
			continue
		}
		files = append(files, File{Path: p, Size: st.Size(), Lang: Language(p), Changed: changed[p]})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, skipped, nil
}

func gitFiles(o Options) ([]string, error) {
	args := []string{"-C", o.Repo, "ls-files", "-z", "--cached", "--exclude-standard"}
	if o.Untracked {
		args = append(args, "--others")
	}
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	seen := map[string]bool{}
	var paths []string
	for _, p := range bytes.Split(out, []byte{0}) {
		if s := string(p); s != "" && !seen[s] {
			seen[s] = true
			paths = append(paths, s)
		}
	}
	return paths, nil
}

// changedFiles is base...HEAD plus staged, unstaged and untracked changes.
func changedFiles(repo, base string) (map[string]bool, error) {
	set := map[string]bool{}
	add := func(args ...string) error {
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
		if err != nil {
			return err
		}
		for _, p := range bytes.Split(out, []byte{0}) {
			if len(p) > 0 {
				set[string(p)] = true
			}
		}
		return nil
	}
	if base != "" {
		if err := add("diff", "-z", "--name-only", base+"...HEAD"); err != nil {
			return nil, fmt.Errorf("cannot diff against %q: is it a valid ref?", base)
		}
	}
	if err := add("diff", "-z", "--name-only", "HEAD"); err != nil {
		return nil, err
	}
	if err := add("ls-files", "-z", "--others", "--exclude-standard"); err != nil {
		return nil, err
	}
	return set, nil
}

func isBinary(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return true
	}
	defer f.Close()
	buf := make([]byte, 8000)
	n, _ := f.Read(buf)
	return bytes.IndexByte(buf[:n], 0) >= 0
}

func readIgnoreFile(p string) []string {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if strings.HasSuffix(l, "/") {
			l += "**"
		}
		if !strings.Contains(l, "/") {
			l = "**/" + l
		}
		out = append(out, strings.TrimPrefix(l, "/"))
	}
	return out
}

// Glob compiles a gitignore style glob: * within a segment, ** across segments.
func Glob(g string) *regexp.Regexp {
	g = strings.TrimPrefix(g, "./")
	if !strings.Contains(g, "/") {
		g = "**/" + g
	}
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(g); i++ {
		c := g[i]
		switch {
		case c == '*' && i+1 < len(g) && g[i+1] == '*':
			i++
			if i+1 < len(g) && g[i+1] == '/' {
				i++
				b.WriteString("(?:.*/)?")
			} else {
				b.WriteString(".*")
			}
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}

func compileAll(globs []string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(globs))
	for _, g := range globs {
		if g = strings.TrimSpace(g); g != "" {
			out = append(out, Glob(g))
		}
	}
	return out
}

func matchAny(res []*regexp.Regexp, p string) bool {
	for _, r := range res {
		if r.MatchString(p) {
			return true
		}
	}
	return false
}

var langs = map[string]string{
	".go": "go", ".rs": "rust", ".py": "python", ".js": "javascript", ".jsx": "jsx", ".ts": "typescript",
	".tsx": "tsx", ".mjs": "javascript", ".cjs": "javascript", ".java": "java", ".kt": "kotlin", ".swift": "swift",
	".rb": "ruby", ".php": "php", ".c": "c", ".h": "c", ".cc": "cpp", ".cpp": "cpp", ".hpp": "cpp", ".cs": "csharp",
	".scala": "scala", ".sh": "bash", ".bash": "bash", ".zsh": "zsh", ".fish": "fish", ".ps1": "powershell",
	".sql": "sql", ".html": "html", ".css": "css", ".scss": "scss", ".vue": "vue", ".svelte": "svelte",
	".json": "json", ".yaml": "yaml", ".yml": "yaml", ".toml": "toml", ".xml": "xml", ".md": "markdown",
	".mdx": "mdx", ".proto": "protobuf", ".graphql": "graphql", ".tf": "hcl", ".lua": "lua", ".dart": "dart",
	".ex": "elixir", ".exs": "elixir", ".erl": "erlang", ".hs": "haskell", ".ml": "ocaml", ".r": "r", ".zig": "zig",
}

// Language guesses a code fence language from the file name.
func Language(p string) string {
	base := strings.ToLower(path.Base(p))
	switch base {
	case "dockerfile", "containerfile":
		return "dockerfile"
	case "makefile", "gnumakefile":
		return "makefile"
	case "go.mod", "go.work":
		return "go"
	}
	if strings.HasPrefix(base, "dockerfile.") {
		return "dockerfile"
	}
	return langs[strings.ToLower(path.Ext(base))]
}
