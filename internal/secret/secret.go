// Package secret detects files that commonly contain credentials. It is a
// warning system, not a guarantee: matches are reported to the user and can
// optionally make the run fail, but content is never silently redacted.
package secret

import (
	"path/filepath"
	"regexp"
	"strings"
)

// reasons for name-based detection.
var sensitiveNames = map[string]bool{
	".env":             true,
	".git-credentials": true,
	".netrc":           true,
	".npmrc":           true,
	".pypirc":          true,
	"id_dsa":           true,
	"id_ecdsa":         true,
	"id_ed25519":       true,
	"id_rsa":           true,
}

var sensitiveSuffixes = []string{
	".jks", ".key", ".keystore", ".p12", ".pem", ".pfx", ".tfvars", ".tfstate",
}

var sensitivePrefixes = []string{
	"credentials", "credential", "secrets",
}

var sensitiveNameParts = []string{"_secret", "-secret", "_credentials", "-credentials"}

var (
	contentPatterns = []*regexp.Regexp{
		regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
		regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
		regexp.MustCompile(`\bASIA[0-9A-Z]{16}\b`),
		regexp.MustCompile(`\bghp_[A-Za-z0-9]{20,}\b`),
		regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
		regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`),
		regexp.MustCompile(`\bsk_(live|test)_[A-Za-z0-9]{10,}\b`),
	}
	contentMessages = []string{
		"private key block",
		"AWS access key",
		"AWS access key",
		"GitHub token",
		"GitHub token",
		"Slack token",
		"Stripe secret key",
	}
	// Content scanning is capped so that huge files do not dominate the run.
	contentSample = 64 * 1024
)

// Detect returns a short reason when path or content looks sensitive. An empty
// string means no risk was detected.
func Detect(path, content string) string {
	if reason := FromName(path); reason != "" {
		return reason
	}
	if len(content) > contentSample {
		content = content[:contentSample]
	}
	for i, re := range contentPatterns {
		if re.MatchString(content) {
			return contentMessages[i]
		}
	}
	return ""
}

// FromName reports a risk based only on the file name.
func FromName(path string) string {
	base := strings.ToLower(filepath.Base(path))
	if sensitiveNames[base] {
		return "credential file name"
	}
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return "environment file"
	}
	for _, suffix := range sensitiveSuffixes {
		if strings.HasSuffix(base, suffix) {
			return "credential file extension"
		}
	}
	for _, prefix := range sensitivePrefixes {
		if strings.HasPrefix(base, prefix) {
			return "credential file name"
		}
	}
	for _, part := range sensitiveNameParts {
		if strings.Contains(base, part) {
			return "credential file name"
		}
	}
	return ""
}
