package filter

import "testing"

func TestIsTestFile(t *testing.T) {
	tests := map[string]bool{
		"main.go":            false,
		"main_test.go":       true,
		"test_main.go":       true,
		"app.test.ts":        true,
		"app.spec.ts":        true,
		"app.cy.ts":          true,
		"component.test.jsx": true,
		"foo_spec.rb":        true,
		"tests.py":           true,
		"conftest.py":        true,
		"MainTest.java":      true,
		"MainTests.java":     true,
		"MainSpec.scala":     true,
		"TestWidget.java":    true,
		"latest.java":        false,
		"contest.java":       false,
		"attest.go":          false,
		"README.md":          false,
	}
	for name, want := range tests {
		if got := IsTestFile(name); got != want {
			t.Errorf("IsTestFile(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestIsTestDir(t *testing.T) {
	for _, dir := range []string{"test", "tests", "__tests__", "testdata", "spec", "integration_tests", "test_support"} {
		if !IsTestDir(dir) {
			t.Errorf("IsTestDir(%q) = false, want true", dir)
		}
	}
	for _, dir := range []string{"src", "internal", "contest", "latest"} {
		if IsTestDir(dir) {
			t.Errorf("IsTestDir(%q) = true, want false", dir)
		}
	}
}

func TestTestModes(t *testing.T) {
	if !ShouldIncludeFile("main.go", ExcludeTests) || ShouldIncludeFile("main_test.go", ExcludeTests) {
		t.Error("exclude mode did not filter test files")
	}
	if !ShouldIncludeFile("main_test.go", IncludeTests) || !ShouldIncludeFile("main.go", IncludeTests) {
		t.Error("include mode filtered a file")
	}
	if ShouldIncludeFile("main.go", OnlyTests) || !ShouldIncludeFile("main_test.go", OnlyTests) {
		t.Error("only mode did not restrict files to tests")
	}
	if !ShouldIncludeFileInDir("helper.go", true, OnlyTests) {
		t.Error("only mode should include all files inside a test directory")
	}
	if ShouldIncludeFileInDir("main_test.go", true, ExcludeTests) {
		t.Error("exclude mode should reject test files")
	}
	if !ShouldEnterDir("tests", OnlyTests) {
		t.Error("only mode must enter test directories")
	}
}
