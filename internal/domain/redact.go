package domain

import (
	"regexp"
	"strings"
)

var redactPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{8,}`),
	regexp.MustCompile(`\bdp_[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`(?i)\bt=[A-Za-z0-9._~+/=%-]{12,}`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`),
}

// RedactSecrets masks credential-like substrings before surfacing errors in UI or logs.
func RedactSecrets(input string) string {
	out := strings.TrimSpace(input)
	if out == "" {
		return ""
	}
	for _, re := range redactPatterns {
		out = re.ReplaceAllString(out, "[REDACTED]")
	}
	return out
}
