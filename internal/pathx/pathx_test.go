package pathx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExpandTilde(t *testing.T) {
	home := "/home/alice"
	getenv := func(string) string { return "" }
	cases := map[string]string{
		"~":            "/home/alice",
		"~/src":        "/home/alice/src",
		"~/src/../lib": "/home/alice/lib",
	}
	for input, want := range cases {
		got, err := ExpandFor(input, "linux", home, getenv)
		if err != nil {
			t.Fatalf("ExpandFor(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("ExpandFor(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestExpandTildeWindows(t *testing.T) {
	home := `C:\Users\Alice`
	got, err := ExpandFor(`~\src\app`, "windows", home, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	want := `C:\Users\Alice\src\app`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestExpandEnvironment(t *testing.T) {
	env := map[string]string{"HOME": "/home/bob", "PROJECT": "slate", "USERPROFILE": `C:\Users\bob`}
	getenv := func(k string) string { return env[k] }

	for input, want := range map[string]string{
		"$HOME/src":         "/home/bob/src",
		"${HOME}/src":       "/home/bob/src",
		"~/src":             "/home/bob/src",
		"$PROJECT/cmd/main": "slate/cmd/main",
	} {
		got, err := ExpandFor(input, "linux", "/home/bob", getenv)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("ExpandFor(%q) = %q, want %q", input, got, want)
		}
	}

	got, err := ExpandFor(`%USERPROFILE%\src`, "windows", `C:\Users\bob`, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if want := `C:\Users\bob\src`; got != want {
		t.Errorf("windows env expansion = %q, want %q", got, want)
	}
}

func TestExpandMissingHome(t *testing.T) {
	if _, err := ExpandFor("~/x", "linux", "", func(string) string { return "" }); err == nil {
		t.Fatal("expected an error for ~ without a home directory")
	}
}

func TestWindowsPathSemantics(t *testing.T) {
	absolute := []string{`C:\Users\me`, "C:/Users/me", `\\server\share\dir`}
	for _, p := range absolute {
		if !IsAbsFor(p, "windows") {
			t.Errorf("IsAbsFor(%q, windows) = false, want true", p)
		}
	}
	for _, p := range []string{`src\main.go`, `.\src`, "src/main.go"} {
		if IsAbsFor(p, "windows") {
			t.Errorf("IsAbsFor(%q, windows) = true, want false", p)
		}
	}
	if !IsAbsFor("/home/me", "linux") {
		t.Error("POSIX absolute path not detected")
	}
	if IsAbsFor(`C:\Users\me`, "linux") {
		t.Error("Windows drive path must not be absolute under POSIX semantics")
	}
}

func TestCleanWindows(t *testing.T) {
	cases := map[string]string{
		`C:\Users\me\..\bob\src`: `C:\Users\bob\src`,
		`c:/Users/me/./src/`:     `C:\Users\me\src`,
		`\\server\share\a\..\b`:  `\\server\share\b`,
		`C:\`:                    `C:\`,
	}
	for input, want := range cases {
		if got := CleanFor(input, "windows"); got != want {
			t.Errorf("CleanFor(%q, windows) = %q, want %q", input, got, want)
		}
	}
}

func TestRelativePathsAcrossStyles(t *testing.T) {
	got, err := RelFor("/home/alice/project", "/home/alice/project/src/main.go", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if want := "src/main.go"; got != want {
		t.Errorf("POSIX RelFor = %q, want %q", got, want)
	}

	got, err = RelFor(`C:\work\repo`, `C:\work\repo\src\main.go`, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if want := "src/main.go"; got != want {
		t.Errorf("Windows RelFor = %q, want %q", got, want)
	}

	if _, err := RelFor(`C:\one`, `D:\two`, "windows"); err == nil {
		t.Error("expected an error for different Windows volumes")
	}
}

func TestJoinFor(t *testing.T) {
	if got, want := JoinFor("linux", "/a", "b", "c"), "/a/b/c"; got != want {
		t.Errorf("POSIX JoinFor = %q, want %q", got, want)
	}
	if got, want := JoinFor("windows", `C:\a`, "b", "c"), `C:\a\b\c`; got != want {
		t.Errorf("Windows JoinFor = %q, want %q", got, want)
	}
	if got, want := JoinFor("windows", `\\server\share`, "b"), `\\server\share\b`; got != want {
		t.Errorf("UNC JoinFor = %q, want %q", got, want)
	}
}

func TestStyleAwareResolverMethods(t *testing.T) {
	r := NewFor("windows", `C:\Users\Alice`, func(string) string { return "" })
	if got, want := r.Clean(`C:\a\..\b`), `C:\b`; got != want {
		t.Errorf("Clean = %q, want %q", got, want)
	}
	if got, want := r.Join(`\\server\share`, "dir"), `\\server\share\dir`; got != want {
		t.Errorf("Join = %q, want %q", got, want)
	}
	if got, want := r.FromSlash("a/b/c"), `a\b\c`; got != want {
		t.Errorf("FromSlash = %q, want %q", got, want)
	}
	if got, want := r.Dir(`C:\src\main.go`), `C:\src`; got != want {
		t.Errorf("Dir = %q, want %q", got, want)
	}
	if !r.IsAbs(`D:\src`) {
		t.Error("IsAbs failed")
	}
	if got, err := r.Rel(`C:\src`, `C:\src\pkg\main.go`); err != nil || got != "pkg/main.go" {
		t.Errorf("Rel = %q, err=%v", got, err)
	}

	p := NewFor("linux", "/home/alice", func(string) string { return "" })
	if got, want := p.FromSlash("a/b/c"), "a/b/c"; got != want {
		t.Errorf("POSIX FromSlash = %q, want %q", got, want)
	}
	if got, want := p.Dir("a/b/c"), "a/b"; got != want {
		t.Errorf("POSIX Dir = %q, want %q", got, want)
	}
}

func TestSlash(t *testing.T) {
	if got, want := Slash(`C:\Users\me\file.go`), "C:/Users/me/file.go"; got != want {
		t.Errorf("Slash = %q, want %q", got, want)
	}
}

func TestNativeResolverAbsAndRel(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "a", "b.txt")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := New()
	abs, err := r.Abs(target)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := r.Rel(dir, abs)
	if err != nil {
		t.Fatal(err)
	}
	if want := "a/b.txt"; rel != want {
		t.Errorf("Rel = %q, want %q", rel, want)
	}
	if !strings.Contains(r.ToSlash(abs), "/") {
		t.Errorf("ToSlash path %q has no separators", abs)
	}
}
