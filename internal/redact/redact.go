// Package redact masks secrets before context leaves the machine.
package redact

import "regexp"

type rule struct {
	re   *regexp.Regexp
	name string
}

var rules = []rule{
	{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY( BLOCK)?-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY( BLOCK)?-----`), "private-key"},
	{regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`), "aws-key"},
	{regexp.MustCompile(`\b(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36,}\b|\bgithub_pat_[A-Za-z0-9_]{60,}\b`), "github-token"},
	{regexp.MustCompile(`\bglpat-[A-Za-z0-9_\-]{20,}\b`), "gitlab-token"},
	{regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_\-]{32,}\b`), "anthropic-key"},
	{regexp.MustCompile(`\bsk-(proj-)?[A-Za-z0-9_\-]{32,}\b`), "openai-key"},
	{regexp.MustCompile(`\b(sk|rk)_live_[A-Za-z0-9]{20,}\b`), "stripe-key"},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_\-]{35}\b`), "google-key"},
	{regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}\b`), "slack-token"},
	{regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`), "npm-token"},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,}\b`), "jwt"},
}

// userinfo in connection strings: scheme://user:pass@host
var connPass = regexp.MustCompile(`(\b[a-z][a-z0-9+.\-]*://[^\s:/@]+:)[^\s@/]{3,}(@)`)

// generic assignments: password = "value"
var assign = regexp.MustCompile(`(?i)(\b[a-z0-9_.\-]*(password|passwd|secret|api[_\-]?key|access[_\-]?key|auth[_\-]?token|client[_\-]?secret|private[_\-]?key)\b\s*[:=]>?\s*["'])([^"'\s]{8,})(["'])`)

// String masks secrets and reports how many were replaced.
func String(s string) (string, int) {
	n := 0
	for _, r := range rules {
		s = r.re.ReplaceAllStringFunc(s, func(string) string { n++; return "[REDACTED:" + r.name + "]" })
	}
	s = connPass.ReplaceAllStringFunc(s, func(m string) string {
		n++
		return connPass.ReplaceAllString(m, "${1}[REDACTED]${2}")
	})
	s = assign.ReplaceAllStringFunc(s, func(m string) string {
		n++
		return assign.ReplaceAllString(m, "${1}[REDACTED]${4}")
	})
	return s, n
}
