package scanner

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/tassok-wasi/slate/internal/filter"
	"github.com/tassok-wasi/slate/internal/generated"
	"github.com/tassok-wasi/slate/internal/license"
	"github.com/tassok-wasi/slate/internal/pathx"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func markGit(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func scan(t *testing.T, root string, edit func(*Options)) *Result {
	t.Helper()
	opts := Options{
		Start:        root,
		WorkDir:      root,
		Depth:        -1,
		UseGitignore: true,
		TestMode:     filter.ExcludeTests,
		LicenseMode:  license.Keep,
	}
	if edit != nil {
		edit(&opts)
	}
	result, err := Run(opts)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return result
}

func relPaths(result *Result) []string {
	out := make([]string, len(result.Files))
	for i, f := range result.Files {
		out[i] = f.RelPath
	}
	return out
}

func sortedRelPaths(result *Result) []string {
	out := relPaths(result)
	sort.Strings(out)
	return out
}

func TestRelativeToWorkingDirectoryWithoutGit(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"src/main.go": "package main\n",
		"README.md":   "# hi\n",
	})
	result := scan(t, root, nil)
	if result.InGit {
		t.Fatal("unexpected Git repository")
	}
	if result.BaseKind != "working directory" {
		t.Errorf("BaseKind = %q", result.BaseKind)
	}
	want := []string{"README.md", "src/main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestRelativeToGitRootFromNestedDirectory(t *testing.T) {
	root := t.TempDir()
	markGit(t, root)
	nested := filepath.Join(root, "pkg", "inner")
	writeTree(t, root, map[string]string{
		"pkg/inner/main.go":  "package inner\n",
		"pkg/outer.go":       "package pkg\n",
		"unrelated/file.txt": "not source\n",
	})
	result := scan(t, nested, func(o *Options) {
		o.WorkDir = nested
		o.Start = nested
	})
	if !result.InGit {
		t.Fatal("Git repository not detected")
	}
	want := []string{"pkg/inner/main.go"}
	if got := relPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
	if result.GitRoot != root {
		t.Errorf("GitRoot = %q, want %q", result.GitRoot, root)
	}
}

func TestDepthLimits(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"root.go":    "package root\n",
		"a/a.go":     "package a\n",
		"a/b/b.go":   "package b\n",
		"a/b/c/c.go": "package c\n",
	})
	cases := []struct {
		depth int
		want  []string
	}{
		{0, []string{"root.go"}},
		{1, []string{"a/a.go", "root.go"}},
		{2, []string{"a/a.go", "a/b/b.go", "root.go"}},
		{-1, []string{"a/a.go", "a/b/b.go", "a/b/c/c.go", "root.go"}},
		{-7, []string{"a/a.go", "a/b/b.go", "a/b/c/c.go", "root.go"}},
	}
	for _, tc := range cases {
		result := scan(t, root, func(o *Options) { o.Depth = tc.depth })
		got := sortedRelPaths(result)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("depth %d paths = %#v, want %#v", tc.depth, got, tc.want)
		}
	}
}

func TestDepthZeroWithStartSubdirectory(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"src/top.go":      "package src\n",
		"src/sub/deep.go": "package sub\n",
	})
	result := scan(t, root, func(o *Options) {
		o.Start = filepath.Join(root, "src")
		o.Depth = 0
	})
	want := []string{"src/top.go"}
	if got := relPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestGitignoreIgnoreAndNegation(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":        "ignored/\n*.tmp.go\n!keep.tmp.go\n",
		"ignored/a.go":      "package ignored\n",
		"ignored/deep/c.go": "package deep\n",
		"ignored.tmp.go":    "package ignored\n",
		"keep.tmp.go":       "package keep\n",
		"src/main.go":       "package main\n",
	})
	result := scan(t, root, nil)
	want := []string{"keep.tmp.go", "src/main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestGitignoreIncludeOverride(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":        "ignored/\n",
		"ignored/keep/b.go": "package keep\n",
		"ignored/deep/c.go": "package deep\n",
		"main.go":           "package main\n",
	})
	result := scan(t, root, func(o *Options) {
		o.Include = []string{"ignored/keep/b.go"}
	})
	want := []string{"ignored/keep/b.go", "main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestGitignoreIncludeDirectory(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":         "generated/\n",
		"generated/a.go":     "package generated\n",
		"generated/sub/b.go": "package generated\n",
		"main.go":            "package main\n",
	})
	result := scan(t, root, func(o *Options) {
		o.Include = []string{"generated"}
	})
	want := []string{"generated/a.go", "generated/sub/b.go", "main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestGitignoreDisabled(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":     "ignored/\n*.tmp.go\n",
		"ignored/a.go":   "package ignored\n",
		"ignored.tmp.go": "package ignored\n",
		"main.go":        "package main\n",
	})
	result := scan(t, root, func(o *Options) {
		o.UseGitignore = false
	})
	want := []string{"ignored.tmp.go", "ignored/a.go", "main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestNestedGitignoreAndAncestorRules(t *testing.T) {
	root := t.TempDir()
	markGit(t, root)
	pkg := filepath.Join(root, "pkg")
	writeTree(t, root, map[string]string{
		".gitignore":      "*.gen.go\n",
		"pkg/.gitignore":  "local.go\n!keep.gen.go\n",
		"pkg/main.go":     "package pkg\n",
		"pkg/x.gen.go":    "package pkg\n",
		"pkg/local.go":    "package pkg\n",
		"pkg/keep.gen.go": "package pkg\n",
	})
	result := scan(t, pkg, func(o *Options) {
		o.WorkDir = pkg
		o.Start = pkg
	})
	want := []string{"pkg/keep.gen.go", "pkg/main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestExcludePatterns(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"main.go":         "package main\n",
		"gen/code.gen.go": "package gen\n",
		"src/keep.go":     "package src\n",
	})
	result := scan(t, root, func(o *Options) {
		o.Exclude = []string{"*.gen.go", "src/keep.go"}
	})
	want := []string{"main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestTestFilteringModes(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"main.go":         "package main\n",
		"main_test.go":    "package main\n",
		"tests/a.go":      "package tests\n",
		"src/foo.go":      "package src\n",
		"src/foo_test.go": "package src\n",
	})
	cases := []struct {
		mode filter.TestMode
		want []string
	}{
		{filter.ExcludeTests, []string{"main.go", "src/foo.go"}},
		{filter.IncludeTests, []string{"main.go", "main_test.go", "src/foo.go", "src/foo_test.go", "tests/a.go"}},
		{filter.OnlyTests, []string{"main_test.go", "src/foo_test.go", "tests/a.go"}},
	}
	for _, tc := range cases {
		result := scan(t, root, func(o *Options) { o.TestMode = tc.mode })
		got := sortedRelPaths(result)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("mode %q paths = %#v, want %#v", tc.mode, got, tc.want)
		}
	}
}

func TestCCPPHeaderOrdering(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"main.c":   "int main(void) { return 0; }\n",
		"main.h":   "int main(void);\n",
		"util.cpp": "int util();\n",
		"util.hpp": "int util();\n",
		"aaa.go":   "package aaa\n",
		"zzz.go":   "package zzz\n",
		"module.h": "int module(void);\n",
	})
	result := scan(t, root, nil)
	want := []string{"main.h", "main.c", "util.hpp", "util.cpp", "aaa.go", "module.h", "zzz.go"}
	if got := relPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %#v, want %#v", got, want)
	}
}

func TestBinaryAndOversizeGuardrails(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"bin.go":   "package bin\n\x00\x01\x02",
		"large.go": "package large\n" + strings.Repeat("// filler\n", 500),
		"ok.go":    "package ok\n",
	})
	result := scan(t, root, func(o *Options) {
		o.MaxFileSize = 1024
	})
	want := []string{"ok.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
	counts := result.CountByReason()
	if counts[SkipBinary] != 1 {
		t.Errorf("binary skip count = %d, want 1", counts[SkipBinary])
	}
	if counts[SkipTooLarge] != 1 {
		t.Errorf("oversize skip count = %d, want 1", counts[SkipTooLarge])
	}
}

func TestIncludeBinary(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"bin.go": "package bin\n\x00\x01",
	})
	result := scan(t, root, func(o *Options) {
		o.IncludeBinary = true
		o.MaxFileSize = 1024
	})
	if got := relPaths(result); !reflect.DeepEqual(got, []string{"bin.go"}) {
		t.Fatalf("paths = %#v", got)
	}
}

func TestUnlimitedSize(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"large.go": "package large\n" + strings.Repeat("// filler\n", 500),
	})
	result := scan(t, root, func(o *Options) {
		o.MaxFileSize = 0
	})
	if got := relPaths(result); !reflect.DeepEqual(got, []string{"large.go"}) {
		t.Fatalf("paths = %#v", got)
	}
}

func TestLicenseModes(t *testing.T) {
	root := t.TempDir()
	content := "// MIT License\n// Permission is hereby granted, free of charge\n\npackage main\n"
	writeTree(t, root, map[string]string{"main.go": content})

	keep := scan(t, root, nil)
	if len(keep.Files) != 1 || !keep.Files[0].License.Detected || keep.Files[0].License.SPDX != "MIT" {
		t.Fatalf("license not detected: %+v", keep.Files)
	}
	if keep.Files[0].Content != content {
		t.Error("keep mode changed content")
	}
	if keep.LicenseMode != license.Keep {
		t.Errorf("LicenseMode = %q", keep.LicenseMode)
	}

	stripped := scan(t, root, func(o *Options) { o.LicenseMode = license.Strip })
	if strings.Contains(stripped.Files[0].Content, "MIT License") {
		t.Errorf("strip did not remove header: %q", stripped.Files[0].Content)
	}
	if !stripped.Files[0].License.Detected {
		t.Error("detection metadata was lost after strip")
	}

	collapsed := scan(t, root, func(o *Options) { o.LicenseMode = license.Collapse })
	if !strings.HasPrefix(collapsed.Files[0].Content, "// SPDX-License-Identifier: MIT") {
		t.Errorf("collapse content = %q", collapsed.Files[0].Content)
	}
}

func TestSkipOutputPaths(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"main.go": "package main\n",
		"out.md":  "# generated\n",
		"keep.md": "# keep\n",
	})
	result := scan(t, root, func(o *Options) {
		o.SkipFiles = []string{filepath.Join(root, "out.md")}
	})
	want := []string{"keep.md", "main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}

	docs := filepath.Join(root, "docs")
	writeTree(t, root, map[string]string{
		"docs/generated.md": "# generated\n",
	})
	result = scan(t, root, func(o *Options) {
		o.SkipDirs = []string{docs}
	})
	want = []string{"keep.md", "main.go", "out.md"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths with skipped dir = %#v, want %#v", got, want)
	}
}

func TestStartFile(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"main.go":  "package main\n",
		"other.go": "package other\n",
	})
	result := scan(t, root, func(o *Options) {
		o.Start = filepath.Join(root, "main.go")
	})
	if got := relPaths(result); !reflect.DeepEqual(got, []string{"main.go"}) {
		t.Fatalf("paths = %#v", got)
	}
}

func TestRelativeStartIsResolvedAgainstWorkDir(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"src/main.go":     "package main\n",
		"src/sub/deep.go": "package sub\n",
		"other.go":        "package other\n",
	})
	result := scan(t, root, func(o *Options) {
		o.Start = "src"
		o.WorkDir = root
		o.Depth = 0
	})
	want := []string{"src/main.go"}
	if got := relPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestIncludeTildeExpansion(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":       "ignored/\n",
		"ignored/keep.go":  "package keep\n",
		"ignored/other.go": "package other\n",
		"main.go":          "package main\n",
	})
	resolver := pathx.NewFor("", root, func(key string) string {
		if key == "HOME" {
			return root
		}
		return ""
	})
	result := scan(t, root, func(o *Options) {
		o.Include = []string{"~/ignored/keep.go"}
		o.Resolver = resolver
	})
	want := []string{"ignored/keep.go", "main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
}

func TestGitInfoExclude(t *testing.T) {
	root := t.TempDir()
	markGit(t, root)
	writeTree(t, root, map[string]string{
		".git/info/exclude": "excluded.go\n",
		"excluded.go":       "package excluded\n",
		"main.go":           "package main\n",
	})
	result := scan(t, root, nil)
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, []string{"main.go"}) {
		t.Fatalf("paths = %#v, want [main.go]", got)
	}
}

func TestUnknownExtensionsIgnored(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"notes.txt": "hello\n",
		"image.png": "not really a png\n",
	})
	result := scan(t, root, nil)
	if len(result.Files) != 0 {
		t.Fatalf("unexpected files: %#v", relPaths(result))
	}
}

func TestSymlinksSkipped(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"main.go": "package main\n"})
	if err := os.Symlink(filepath.Join(root, "main.go"), filepath.Join(root, "link.go")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	result := scan(t, root, nil)
	if got := relPaths(result); !reflect.DeepEqual(got, []string{"main.go"}) {
		t.Fatalf("paths = %#v", got)
	}
}

func TestBudgetLimits(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a.go": "package a\n",
		"b.go": "package b\n",
		"c.go": "package c\n",
	})
	byCount := scan(t, root, func(o *Options) { o.MaxFiles = 1 })
	if got := relPaths(byCount); !reflect.DeepEqual(got, []string{"a.go"}) {
		t.Errorf("MaxFiles paths = %#v", got)
	}
	if byCount.CountByReason()[SkipBudget] != 2 {
		t.Errorf("MaxFiles budget skips = %d, want 2", byCount.CountByReason()[SkipBudget])
	}

	bySize := scan(t, root, func(o *Options) { o.MaxTotalSize = 10 })
	if got := relPaths(bySize); !reflect.DeepEqual(got, []string{"a.go"}) {
		t.Errorf("MaxTotalSize paths = %#v", got)
	}
	if bySize.TotalSize() != 10 {
		t.Errorf("total size = %d, want 10", bySize.TotalSize())
	}
}

func TestGeneratedModes(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"main.go": "package main\n",
		"gen.go":  "// Code generated by tool. DO NOT EDIT.\npackage gen\n",
	})

	labelled := scan(t, root, nil)
	if len(labelled.Files) != 2 {
		t.Fatalf("label mode files = %#v", relPaths(labelled))
	}
	for _, f := range labelled.Files {
		if f.RelPath == "gen.go" {
			if f.Generated != generated.Marker || !f.GeneratedLabel {
				t.Errorf("generated metadata = %+v", f)
			}
		}
	}

	skipped := scan(t, root, func(o *Options) { o.GeneratedMode = generated.Skip })
	if got := relPaths(skipped); !reflect.DeepEqual(got, []string{"main.go"}) {
		t.Errorf("skip mode paths = %#v", got)
	}
	if skipped.CountByReason()[SkipGenerated] != 1 {
		t.Errorf("generated skip count = %d", skipped.CountByReason()[SkipGenerated])
	}

	included := scan(t, root, func(o *Options) { o.GeneratedMode = generated.Include })
	if len(included.Files) != 2 {
		t.Fatalf("include mode files = %#v", relPaths(included))
	}
	for _, f := range included.Files {
		if f.RelPath == "gen.go" && f.GeneratedLabel {
			t.Error("include mode labelled a generated file")
		}
	}
}

func TestMinifiedDetection(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"bundle.js": strings.Repeat("var a=1;", 2000) + "\n",
	})
	result := scan(t, root, func(o *Options) { o.GeneratedMode = generated.Skip })
	if len(result.Files) != 0 {
		t.Fatalf("minified file was included: %#v", relPaths(result))
	}
	if result.CountByReason()[SkipGenerated] != 1 {
		t.Errorf("minified skip count = %d", result.CountByReason()[SkipGenerated])
	}
}

func TestMaxLineLengthTruncates(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"long.go": "package long\n" + strings.Repeat("x", 40) + "\n",
	})
	result := scan(t, root, func(o *Options) { o.MaxLineLength = 10 })
	if len(result.Files) != 1 {
		t.Fatal("file missing")
	}
	f := result.Files[0]
	if !f.Truncated {
		t.Error("Truncated = false")
	}
	if !strings.Contains(f.Content, "[line truncated by slate]") {
		t.Errorf("content not truncated: %q", f.Content)
	}
	if strings.Contains(f.Content, strings.Repeat("x", 11)) {
		t.Error("line longer than the limit remained")
	}
}

func TestExtLangWhitelistUnion(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a.go":     "package a\n",
		"b.py":     "print('b')\n",
		"Makefile": "all:\n\t@true\n",
	})
	byExt := scan(t, root, func(o *Options) { o.Exts = []string{".go"} })
	if got := sortedRelPaths(byExt); !reflect.DeepEqual(got, []string{"a.go"}) {
		t.Errorf("ext paths = %#v", got)
	}
	byLang := scan(t, root, func(o *Options) { o.Langs = []string{"python"} })
	if got := sortedRelPaths(byLang); !reflect.DeepEqual(got, []string{"b.py"}) {
		t.Errorf("lang paths = %#v", got)
	}
	union := scan(t, root, func(o *Options) {
		o.Exts = []string{"go"}
		o.Langs = []string{"makefile"}
	})
	if got := sortedRelPaths(union); !reflect.DeepEqual(got, []string{"Makefile", "a.go"}) {
		t.Errorf("union paths = %#v", got)
	}
}

func TestVendorDirectories(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"node_modules/pkg/a.js": "var a = 1;\n",
		"vendor/lib/b.go":       "package lib\n",
		".hg/store/c.go":        "package store\n",
		"src/main.go":           "package main\n",
	})
	def := scan(t, root, nil)
	if got := sortedRelPaths(def); !reflect.DeepEqual(got, []string{"src/main.go"}) {
		t.Errorf("default paths = %#v", got)
	}
	withVendor := scan(t, root, func(o *Options) { o.Vendor = true })
	want := []string{"node_modules/pkg/a.js", "src/main.go", "vendor/lib/b.go"}
	if got := sortedRelPaths(withVendor); !reflect.DeepEqual(got, want) {
		t.Errorf("vendor paths = %#v, want %#v", got, want)
	}
}

func TestSlateignoreAndExplicitIgnore(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".slateignore": "ignored.go\n",
		"ignored.go":   "package ignored\n",
		"main.go":      "package main\n",
		"other.go":     "package other\n",
	})
	result := scan(t, root, nil)
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, []string{"main.go", "other.go"}) {
		t.Errorf(".slateignore paths = %#v", got)
	}
	noGitignore := scan(t, root, func(o *Options) { o.UseGitignore = false })
	if got := sortedRelPaths(noGitignore); !reflect.DeepEqual(got, []string{"main.go", "other.go"}) {
		t.Errorf(".slateignore with --no-gitignore paths = %#v", got)
	}

	ignorePath := filepath.Join(root, "custom.ignore")
	if err := os.WriteFile(ignorePath, []byte("other.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result = scan(t, root, func(o *Options) { o.IgnoreFiles = []string{ignorePath} })
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, []string{"main.go"}) {
		t.Errorf("explicit ignore paths = %#v", got)
	}
}

func TestSecretDetection(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".env":    "SECRET=1\n",
		"main.go": "package main\n",
	})
	result := scan(t, root, nil)
	if result.SecretRiskFiles() != 1 {
		t.Errorf("SecretRiskFiles = %d, want 1", result.SecretRiskFiles())
	}
	if len(result.Warnings) == 0 {
		t.Error("secret risk did not produce a warning")
	}
	for _, f := range result.Files {
		if f.RelPath == ".env" && f.Secret == "" {
			t.Error(".env was not flagged")
		}
	}
}

func TestFileMetadata(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"main.go": "package main\n\n"})
	result := scan(t, root, nil)
	f := result.Files[0]
	if f.Lines != 2 {
		t.Errorf("Lines = %d, want 2", f.Lines)
	}
	if len(f.SHA256) != 64 {
		t.Errorf("SHA256 = %q", f.SHA256)
	}
}

func TestIgnoredDirectoryIsNotDescendedForNegation(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":       "ignored/\n!ignored/keep.go\n",
		"ignored/keep.go":  "package keep\n",
		"ignored/other.go": "package other\n",
	})
	result := scan(t, root, nil)
	if len(result.Files) != 0 {
		t.Errorf("ignored directory was descended: %#v", relPaths(result))
	}
	included := scan(t, root, func(o *Options) {
		o.Include = []string{"ignored/keep.go"}
	})
	if got := relPaths(included); !reflect.DeepEqual(got, []string{"ignored/keep.go"}) {
		t.Errorf("explicit include paths = %#v", got)
	}
}

func TestExplicitIncludeBypassesVendorDefault(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"vendor/lib/a.go": "package lib\n",
		"vendor/lib/b.go": "package lib\n",
		"main.go":         "package main\n",
	})
	explicit := scan(t, root, func(o *Options) {
		o.Include = []string{"vendor/lib/a.go"}
	})
	if got := sortedRelPaths(explicit); !reflect.DeepEqual(got, []string{"main.go", "vendor/lib/a.go"}) {
		t.Errorf("explicit include paths = %#v", got)
	}
	broad := scan(t, root, func(o *Options) {
		o.Include = []string{"*.go"}
	})
	if got := sortedRelPaths(broad); !reflect.DeepEqual(got, []string{"main.go"}) {
		t.Errorf("broad include pulled vendor files: %#v", got)
	}
}

func TestStartInsideVendorIsScanned(t *testing.T) {
	root := t.TempDir()
	vendor := filepath.Join(root, "vendor")
	writeTree(t, root, map[string]string{
		"vendor/lib/a.go": "package lib\n",
		"main.go":         "package main\n",
	})
	result := scan(t, root, func(o *Options) {
		o.Start = vendor
		o.WorkDir = root
	})
	if got := relPaths(result); !reflect.DeepEqual(got, []string{"vendor/lib/a.go"}) {
		t.Errorf("paths = %#v", got)
	}
}

func TestPriorSlateOutputIsSkipped(t *testing.T) {
	root := t.TempDir()
	markerDoc := "# Codebase Documentation\n\nGenerated by **slate** dev. Paths are relative to the Git repository root.\n"
	perFile := "# `old.go`\n\n```go\npackage old\n```\n\n*Generated by slate.*\n"
	manifestDoc := `{"tool": "slate", "version": "dev", "path_base": "git"}`
	writeTree(t, root, map[string]string{
		"old.md":    markerDoc,
		"old.go.md": perFile,
		"old.json":  manifestDoc,
		"main.go":   "package main\n",
		"README.md": "# readme\n",
	})
	result := scan(t, root, nil)
	want := []string{"README.md", "main.go"}
	if got := sortedRelPaths(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, want %#v", got, want)
	}
	if result.CountByReason()[SkipOutput] != 3 {
		t.Errorf("slate-output skips = %d, want 3", result.CountByReason()[SkipOutput])
	}
	included := scan(t, root, func(o *Options) { o.Include = []string{"old.md"} })
	if got := sortedRelPaths(included); !reflect.DeepEqual(got, []string{"README.md", "main.go", "old.md"}) {
		t.Errorf("explicit include paths = %#v", got)
	}
}
