// Package gitinfo collects repository metadata for the context header.
package gitinfo

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Info describes the repository state.
type Info struct {
	Name    string   `json:"name"`
	Branch  string   `json:"branch"`
	Commit  string   `json:"commit"`
	Remote  string   `json:"remote,omitempty"`
	Dirty   bool     `json:"dirty"`
	Commits []string `json:"recent_commits,omitempty"`
	Diff    string   `json:"diff,omitempty"`
}

func git(repo string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}

var credsInURL = regexp.MustCompile(`://[^/@]+@`)

// Collect reads branch, commit, remote and recent history.
// diffBase: "" for no diff, "HEAD" for uncommitted changes, or a ref like main.
func Collect(repo string, recent int, diffBase string, diffMax int) Info {
	in := Info{
		Name:   filepath.Base(repo),
		Branch: git(repo, "rev-parse", "--abbrev-ref", "HEAD"),
		Commit: git(repo, "rev-parse", "--short", "HEAD"),
		Remote: credsInURL.ReplaceAllString(git(repo, "remote", "get-url", "origin"), "://"),
		Dirty:  git(repo, "status", "--porcelain") != "",
	}
	if recent > 0 {
		if log := git(repo, "log", "-n", itoa(recent), "--date=short", "--format=%h %ad %an: %s"); log != "" {
			in.Commits = strings.Split(log, "\n")
		}
	}
	if diffBase != "" {
		args := []string{"diff", "--no-color", "--no-ext-diff", "--stat", "-p"}
		if diffBase == "HEAD" {
			args = append(args, "HEAD")
		} else {
			args = append(args, diffBase+"...HEAD")
		}
		d := git(repo, args...)
		if diffMax > 0 && len(d) > diffMax {
			d = d[:diffMax] + "\n... diff truncated ..."
		}
		in.Diff = d
	}
	return in
}

func itoa(n int) string {
	if n <= 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
