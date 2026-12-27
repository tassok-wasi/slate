package scan

import (
	"path/filepath"
	"strings"
)

type TestMode string

const (
	ExcludeTests TestMode = "exclude"

	IncludeTests TestMode = "include"

	OnlyTests TestMode = "only"
)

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

func IsTestDir(name string) bool {
	lower := strings.ToLower(filepath.Base(name))
	if testDirs[lower] {
		return true
	}
	return strings.HasPrefix(lower, "test_") || strings.HasSuffix(lower, "_tests")
}

func ShouldEnterDir(name string, mode TestMode) bool {
	if mode == IncludeTests || mode == OnlyTests {
		return true
	}
	return !IsTestDir(name)
}

func ShouldIncludeFile(name string, mode TestMode) bool {
	return ShouldIncludeFileInDir(name, false, mode)
}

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

func IsTestFile(name string) bool {
	base := filepath.Base(name)
	lower := strings.ToLower(base)
	trimmed := strings.TrimSuffix(base, filepath.Ext(base))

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

	for _, marker := range []string{".test.", ".spec.", ".cy."} {
		if strings.Contains(lower, marker) {
			return true
		}
	}

	for _, prefix := range []string{"test_", "spec_"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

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
