// Package rank orders files by how useful they are to an AI agent and fits
// them into a token budget.
package rank

import (
	"path"
	"sort"
	"strings"

	"github.com/amaan-bhati/gitcontext/internal/scan"
)

// Entry is a ranked file with its estimated token cost.
type Entry struct {
	scan.File
	Score  int `json:"score"`
	Tokens int `json:"tokens"`
}

var (
	agentDocs = map[string]bool{"agents.md": true, "claude.md": true, ".cursorrules": true, "copilot-instructions.md": true, "gemini.md": true, ".windsurfrules": true, "conventions.md": true}
	manifests = map[string]bool{
		"go.mod": true, "package.json": true, "cargo.toml": true, "pyproject.toml": true, "requirements.txt": true,
		"setup.py": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "gemfile": true,
		"composer.json": true, "mix.exs": true, "deno.json": true, "tsconfig.json": true, "pubspec.yaml": true,
	}
	buildFiles = map[string]bool{"makefile": true, "dockerfile": true, "docker-compose.yml": true, "docker-compose.yaml": true, "compose.yaml": true, "justfile": true, "taskfile.yml": true, ".env.example": true}
	entryNames = map[string]bool{"main": true, "index": true, "app": true, "server": true, "cli": true, "lib": true, "mod": true, "__main__": true, "page": true, "layout": true, "routes": true, "router": true}
	lowDirs    = []string{"test/", "tests/", "__tests__/", "spec/", "e2e/", "fixtures/", "testdata/", "mocks/", "examples/", "docs/", "scripts/", ".github/"}
)

// Score rates a single path. Higher is more important.
func Score(f scan.File, focus []string) int {
	p := strings.ToLower(f.Path)
	base := path.Base(p)
	stem := strings.TrimSuffix(base, path.Ext(base))
	depth := strings.Count(p, "/")

	s := 40
	switch {
	case agentDocs[base]:
		s = 100
	case depth == 0 && strings.HasPrefix(base, "readme"):
		s = 95
	case manifests[base] && depth <= 1:
		s = 90
	case buildFiles[base] && depth <= 1:
		s = 75
	case entryNames[stem] && f.Lang != "" && f.Lang != "markdown" && f.Lang != "json":
		s = 70
	case strings.HasPrefix(base, "readme"), base == "contributing.md", base == "architecture.md":
		s = 65
	}
	if f.Lang == "" {
		s -= 15
	}
	if f.Lang == "json" || f.Lang == "yaml" || f.Lang == "toml" {
		s -= 5
	}
	if isTest(p) {
		s -= 20
	}
	for _, d := range lowDirs {
		if strings.HasPrefix(p, d) || strings.Contains(p, "/"+d) {
			s -= 10
			break
		}
	}
	s -= min(depth*3, 15)
	if f.Changed {
		s += 60
	}
	for _, fp := range focus {
		fp = strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(fp, "./"), "/"))
		if fp != "" && (p == fp || strings.HasPrefix(p, fp+"/")) {
			s += 80
		}
	}
	return s
}

func isTest(p string) bool {
	base := path.Base(p)
	return strings.HasSuffix(strings.TrimSuffix(base, path.Ext(base)), "_test") ||
		strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") || strings.HasPrefix(base, "test_")
}

// Tokens estimates tokens with the common 4 characters per token rule.
func Tokens(bytes int64) int { return int((bytes + 3) / 4) }

// Fit ranks files and keeps the best ones within budget (0 = unlimited).
// reserved is the budget already used by the header, tree and diff.
func Fit(files []scan.File, focus []string, budget, reserved int) (kept, dropped []Entry) {
	all := make([]Entry, len(files))
	for i, f := range files {
		all[i] = Entry{File: f, Score: Score(f, focus), Tokens: Tokens(f.Size) + 20}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Score != all[j].Score {
			return all[i].Score > all[j].Score
		}
		return all[i].Path < all[j].Path
	})
	used := reserved
	for _, e := range all {
		if budget > 0 && used+e.Tokens > budget {
			dropped = append(dropped, e)
			continue
		}
		used += e.Tokens
		kept = append(kept, e)
	}
	return kept, dropped
}
