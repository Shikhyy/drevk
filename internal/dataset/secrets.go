package dataset

import "regexp"

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
	regexp.MustCompile(`ghp_[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`sk-proj-[A-Za-z0-9]{16,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9]{16,}`),
	regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`),
	regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`),
	regexp.MustCompile(`(?i)authorization["']?\s*:\s*["']?bearer\s+[A-Za-z0-9._-]{12,}`),
	regexp.MustCompile(`(?i)(?:password|secret|api[_-]?key|access[_-]?token)\s*["']?\s*[:=]\s*["']?[A-Za-z0-9_\-]{4,}`),
}

// ContainsSecretPattern reports whether text matches a credential/secret
// pattern that must never appear in dataset prompts or completions.
func ContainsSecretPattern(text string) bool {
	for _, p := range secretPatterns {
		if p.MatchString(text) {
			return true
		}
	}
	return false
}
