// Package filter implements the test-file and test-directory filters exposed
// by the --tests flag.
package filter

import (
	"path/filepath"
	"strings"
)

// TestMode controls whether tests are excluded, included, or exclusively
// scanned.
type TestMode string

const (
	// ExcludeTests skips test files and test directories. This is the default.
	ExcludeTests TestMode = "exclude"
	// IncludeTests treats test files and directories like any other source.
	IncludeTests TestMode = "include"
	// OnlyTests scans only files recognized as tests.
	OnlyTests TestMode = "only"
)

// ParseTestMode validates a CLI value.
func ParseTestMode(value string) (TestMode, bool) {
	switch TestMode(strings.ToLower(value)) {
	case ExcludeTests:
		return ExcludeTests, true
	case IncludeTests:
		return IncludeTests, true
	case OnlyTests:
		return OnlyTests, true
	default:
		return ExcludeTests, false
	}
}

var testDirs = map[string]bool{
	"test":       true,
	"tests":      true,
	"testing":    true,
	"testdata":   true,
	"__tests__":  true,
	"__test__":   true,
	"spec":       true,
	"specs":      true,
	"e2e":        true,
	"cypress":    true,
	"playwright": true,
}

// IsTestDir reports whether a directory name conventionally contains tests.
// Comparison is case-insensitive.
func IsTestDir(name string) bool {
	lower := strings.ToLower(filepath.Base(name))
	if testDirs[lower] {
		return true
	}
	return strings.HasPrefix(lower, "test_") || strings.HasSuffix(lower, "_tests")
}

// ShouldEnterDir reports whether a directory should be traversed for the
// selected test mode. Test directories are always entered in "only" mode so
// that tests nested inside them can be found.
func ShouldEnterDir(name string, mode TestMode) bool {
	if mode == IncludeTests || mode == OnlyTests {
		return true
	}
	return !IsTestDir(name)
}

// ShouldIncludeFile reports whether a file should be included for the selected
// test mode.
func ShouldIncludeFile(name string, mode TestMode) bool {
	return ShouldIncludeFileInDir(name, false, mode)
}

// ShouldIncludeFileInDir is like ShouldIncludeFile but also accounts for files
// inside a recognized test directory. In "only" mode every file in such a
// directory is considered a test.
func ShouldIncludeFileInDir(name string, inTestDir bool, mode TestMode) bool {
	isTest := IsTestFile(name)
	switch mode {
	case IncludeTests:
		return true
	case OnlyTests:
		return isTest || inTestDir
	default:
		return !isTest
	}
}

// IsTestFile reports whether a file name matches common test naming
// conventions across languages.
func IsTestFile(name string) bool {
	base := filepath.Base(name)
	lower := strings.ToLower(base)
	trimmed := strings.TrimSuffix(base, filepath.Ext(base))

	// Go, Rust, Python, Ruby, C/C++, Dart, etc.
	for _, suffix := range []string{
		"_test.go", "_test.py", "_test.rs", "_test.c", "_test.cc",
		"_test.cpp", "_test.cxx", "_test.dart", "_test.rb", "_test.js",
		"_test.ts", "_test.tsx", "_test.jsx", "_test.mjs", "_test.cjs",
		"_test.sh", "_test.ps1", "_test.php", "_test.kt", "_test.swift",
		"_test.exs", "_test.ex", "_test.jl", "_test.m", "_test.mm",
		"_spec.rb", "_spec.js", "_spec.ts", "_spec.tsx", "_spec.jsx",
		"_spec.py", "_spec.go", "_spec.mjs", "_spec.cjs",
	} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}

	// JavaScript/TypeScript/Angular style: foo.test.ts, bar.spec.js, app.cy.ts.
	for _, marker := range []string{".test.", ".spec.", ".cy."} {
		if strings.Contains(lower, marker) {
			return true
		}
	}

	// Python/Ruby/Shell style: test_foo.py, test_bar.rb.
	for _, prefix := range []string{"test_", "spec_"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

	// Java/Kotlin/Scala/Swift/PHP class-style tests. Restrict the suffix
	// match to the original casing to avoid flagging e.g. "contest.java".
	switch {
	case strings.HasSuffix(trimmed, "Test"),
		strings.HasSuffix(trimmed, "Tests"),
		strings.HasSuffix(trimmed, "Spec"),
		strings.HasSuffix(trimmed, "Specs"):
		return true
	case strings.HasPrefix(trimmed, "Test") || strings.HasPrefix(trimmed, "Spec"):
		rest := trimmed[4:]
		return rest != "" && (rest[0] >= 'A' && rest[0] <= 'Z' || rest[0] >= '0' && rest[0] <= '9')
	}

	switch lower {
	case "conftest.py", "test.py", "tests.py", "spec_helper.rb", "rails_helper.rb":
		return true
	}
	return false
}
