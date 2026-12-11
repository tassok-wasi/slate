package gitroot

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindRepositoryRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "pkg", "inner")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Find(nested)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("repository not found")
	}
	if got != root {
		t.Fatalf("Find = %q, want %q", got, root)
	}
}

func TestFindWorktreeGitFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /tmp/worktree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Find(root)
	if err != nil || !ok {
		t.Fatalf("Find: ok=%v err=%v", ok, err)
	}
	if got != root {
		t.Fatalf("Find = %q, want %q", got, root)
	}
}

func TestFindNotRepository(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// A temp directory could theoretically be below a repository; only assert
	// that a fabricated .git marker is not reported inside this tree.
	got, ok, err := Find(sub)
	if err != nil {
		t.Fatal(err)
	}
	if ok && got == dir {
		t.Fatalf("unexpected repository root %q", got)
	}
	if ok {
		if rel, err := filepath.Rel(dir, got); err == nil && rel == "." {
			t.Fatalf("unexpected repository marker in test tree")
		}
	}
}
