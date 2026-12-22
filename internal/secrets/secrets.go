// Package secrets recognises real credentials (not placeholders) and redacts them.
package secrets

import (
	"regexp"
	"strings"
)

var credentials = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----\s*\n?[A-Za-z0-9+/=]{20,}`),
	regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`),
	regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`),
	regexp.MustCompile(`\bgithub_pat_\w{60,}\b`),
	regexp.MustCompile(`\bsk-ant-[\w-]{40,}`),
	regexp.MustCompile(`\bsk-(?:proj-)?[A-Za-z0-9_-]{40,}`),
	regexp.MustCompile(`\b[sr]k_live_[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`\bxox[abprs]-[\w-]{20,}`),
	regexp.MustCompile(`\bAIza[\w-]{35}\b`),
}

// Contains reports whether text has a real-looking credential. AWS's documented example key does not count.
func Contains(text string) bool {
	for _, re := range credentials {
		for _, m := range re.FindAllString(text, -1) {
			if !strings.Contains(m, "EXAMPLE") {
				return true
			}
		}
	}
	return false
}

var extra = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(bearer|token|authorization)\s*[:=]?\s+[A-Za-z0-9._~+/-]{20,}=*`),
	regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret)\s*[:=]\s*["']?[^\s"',;]{6,}`),
	regexp.MustCompile(`(?i)\b(postgres(?:ql)?|mysql|mongodb(?:\+srv)?|redis|amqp)://[^:/\s]+:[^@\s]+@`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`),
}

// Redact replaces credentials, tokens, passwords and connection-string passwords with [REDACTED].
func Redact(text string) string {
	for _, re := range append(append([]*regexp.Regexp{}, credentials...), extra...) {
		text = re.ReplaceAllStringFunc(text, func(m string) string {
			if strings.Contains(m, "EXAMPLE") {
				return m
			}
			if i := strings.Index(m, "://"); i >= 0 && strings.Contains(m[i:], "@") {
				user := m[i+3 : i+3+strings.Index(m[i+3:], ":")]
				return m[:i+3] + user + ":[REDACTED]@"
			}
			for _, sep := range []string{"=", ":"} {
				if j := strings.Index(m, sep); j > 0 && j < 40 && !strings.HasPrefix(m, "-----") {
					return m[:j+1] + "[REDACTED]"
				}
			}
			if k := strings.IndexAny(m, " \t"); k > 0 && k < 20 {
				return m[:k+1] + "[REDACTED]"
			}
			return "[REDACTED]"
		})
	}
	return text
}
