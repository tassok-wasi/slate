package ignore

import (
	"path/filepath"
	"testing"
)

func TestMatcherGitignoreRules(t *testing.T) {
	m := NewMatcher()
	content := []byte(`
# comment
node_modules/
*.log
!important.log
/build/
docs/**/generated/
/root-only.txt
`)
	if err := m.Add("", content); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		rel   string
		isDir bool
		want  bool
	}{
		{"node_modules", true, true},
		{"node_modules/pkg/index.js", false, true},
		{"debug.log", false, true},
		{"sub/debug.log", false, true},
		{"important.log", false, false},
		{"sub/important.log", false, false},
		{"build", true, true},
		{"build/out.go", false, true},
		{"sub/build", true, false}, // anchored /build/
		{"docs/generated/x.go", false, true},
		{"docs/a/generated/x.go", false, true},
		{"root-only.txt", false, true},
		{"sub/root-only.txt", false, false},
		{"src/main.go", false, false},
	}
	for _, tc := range tests {
		if got := m.Ignored(tc.rel, tc.isDir); got != tc.want {
			t.Errorf("Ignored(%q, dir=%v) = %v, want %v", tc.rel, tc.isDir, got, tc.want)
		}
	}
}

func TestMatcherNestedBase(t *testing.T) {
	m := NewMatcher()
	if err := m.Add("", []byte("*.tmp\n")); err != nil {
		t.Fatal(err)
	}
	if err := m.Add("sub", []byte("skip.go\n!keep.go\n")); err != nil {
		t.Fatal(err)
	}
	if !m.Ignored("sub/skip.go", false) {
		t.Error("nested rule did not apply")
	}
	if m.Ignored("sub/keep.go", false) {
		t.Error("nested negation did not apply")
	}
	if !m.Ignored("sub/a.tmp", false) {
		t.Error("root rule did not apply to nested path")
	}
	if m.Ignored("other/skip.go", false) {
		t.Error("nested rule leaked outside its base")
	}
}

func TestMatcherGlobVariants(t *testing.T) {
	m := NewMatcher()
	if err := m.Add("", []byte("*.pb.go\nfoo/**/bar.txt\ntemp?/\n[ab].txt\n")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"x.pb.go", "a/x.pb.go", "foo/bar.txt", "foo/a/b/bar.txt", "a.txt", "b.txt"} {
		if !m.Ignored(rel, false) {
			t.Errorf("expected %q to be ignored", rel)
		}
	}
	if !m.Ignored("temp1", true) {
		t.Error("expected temp?/ to ignore temp1 directory")
	}
	if m.Ignored("c.txt", false) {
		t.Error("character class overmatched")
	}
}

func TestPathSetLiteralAndGlob(t *testing.T) {
	base := t.TempDir()
	set, err := ParsePaths([]string{"vendor", "src/generated/*.go", "*.pb.go"}, base)
	if err != nil {
		t.Fatal(err)
	}
	if !set.Matches("vendor/a.go", false) {
		t.Error("literal directory did not match descendant")
	}
	if !set.Matches("src/generated/x.go", false) {
		t.Error("glob did not match")
	}
	if !set.Matches("proto/a.pb.go", false) {
		t.Error("basename glob did not match at depth")
	}
	if set.Matches("src/generated/nested/x.go", false) {
		t.Error("single-star glob matched across a directory")
	}
	if !set.CouldContain("src") {
		t.Error("CouldContain failed for glob parent")
	}
	if !set.CouldContain("src/generated") {
		t.Error("CouldContain failed for glob static directory")
	}
	narrow, err := ParsePaths([]string{"vendor", "src/generated/*.go"}, base)
	if err != nil {
		t.Fatal(err)
	}
	if narrow.CouldContain("other") {
		t.Error("CouldContain matched unrelated directory")
	}
}

func TestPathSetAbsolute(t *testing.T) {
	base := t.TempDir()
	abs := filepath.Join(base, "ignored", "keep.go")
	set, err := ParsePaths([]string{abs}, base)
	if err != nil {
		t.Fatal(err)
	}
	if !set.Matches("ignored/keep.go", false) {
		t.Error("absolute path did not convert to a relative match")
	}
	if !set.CouldContain("ignored") {
		t.Error("absolute path parent was not traversable")
	}
}

func TestMatchGlob(t *testing.T) {
	if !MatchGlob("**/*.go", "a/b/c.go") {
		t.Error("** glob failed")
	}
	if MatchGlob("a/*.go", "a/b/c.go") {
		t.Error("single-star glob crossed directories")
	}
	if !MatchGlob("a/*.go", "a/b.go") {
		t.Error("anchored single-star glob failed")
	}
	if !MatchGlob("*.go", "b.go") {
		t.Error("basename glob failed")
	}
	if !MatchGlob("*.go", "a/b.go") {
		t.Error("gitignore-style basename glob did not match at depth")
	}
}

func TestExplicitlyCouldContain(t *testing.T) {
	base := t.TempDir()
	explicit, err := ParsePaths([]string{"vendor/lib/x.go", "vendor/**/*.go"}, base)
	if err != nil {
		t.Fatal(err)
	}
	if !explicit.ExplicitlyCouldContain("vendor") {
		t.Error("explicit vendor path did not opt in")
	}
	if !explicit.ExplicitlyCouldContain("vendor/lib") {
		t.Error("explicit vendor subtree did not opt in")
	}
	broad, err := ParsePaths([]string{"*.go"}, base)
	if err != nil {
		t.Fatal(err)
	}
	if broad.ExplicitlyCouldContain("vendor") {
		t.Error("basename glob opted into every vendor directory")
	}
	if !broad.CouldContain("vendor") {
		t.Error("basename glob should still allow ignored-directory traversal")
	}
}
