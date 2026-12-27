package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alecthomas/kong"

	"github.com/tassok-wasi/slate/internal/pathx"
)

func writeCLITree(t *testing.T, root string, files map[string]string) {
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

func baseCLI() *CLI {
	return &CLI{
		Mode:          "consolidated",
		Depth:         -1,
		Gitignore:     true,
		Tests:         "exclude",
		LicenseHeader: "keep",
		MaxFileSize:   "1MiB",
		Quiet:         true,
	}
}

func inDir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

func TestRunConsolidatedDefault(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeCLITree(t, root, map[string]string{
		"src/main.go":     "package main\n",
		"slate.md":        "# old output\n",
		"notes/README.md": "# notes\n",
	})
	c := baseCLI()
	c.Force = true
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(filepath.Join(root, "slate.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(output)
	if !strings.Contains(text, "`src/main.go`") {
		t.Errorf("output missing source file:\n%s", text)
	}
	if strings.Contains(text, "# old output") {
		t.Error("existing output file was included in the scan")
	}
	if !strings.Contains(text, "Paths are relative to the Git repository root.") {
		t.Error("Git path base not reported")
	}
}

func TestRunConsolidatedDirectoryOutput(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{"main.go": "package main\n"})
	c := baseCLI()
	c.Output = "docs"
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "slate.md")); err != nil {
		t.Fatalf("expected docs/slate.md: %v", err)
	}
}

func TestRunPerFileMode(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{
		"src/main.go": "package main\n",
		"src/foo.h":   "#define FOO 1\n",
		"docs/old.md": "# old docs\n",
	})
	c := baseCLI()
	c.Mode = "files"
	c.Output = "docs"
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"docs/index.md",
		"docs/src/main.go.md",
		"docs/src/foo.h.md",
	} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	index, err := os.ReadFile(filepath.Join(root, "docs", "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(index), "docs/old.md") {
		t.Error("previous output directory contents were scanned")
	}
	if !strings.Contains(string(index), "(src/main.go.md)") {
		t.Errorf("index missing link:\n%s", index)
	}
}

func TestRunPerFileRejectsAncestorOutput(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	inDir(t, filepath.Join(root, "src"))
	c := baseCLI()
	c.Mode = "files"
	c.Output = ".."
	if err := c.Run(); err == nil {
		t.Fatal("expected an error when output directory contains the scan root")
	}
}

func TestResolveConsolidatedOutput(t *testing.T) {
	wd := t.TempDir()
	doc, abs, stdout, err := resolveConsolidatedOutput("", wd)
	if err != nil {
		t.Fatal(err)
	}
	if stdout || doc != filepath.Join(wd, "slate.md") || abs != doc {
		t.Fatalf("default output = (%q,%q,%v)", doc, abs, stdout)
	}

	doc, _, _, err = resolveConsolidatedOutput("out", wd)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(wd, "out", "slate.md"); doc != want {
		t.Errorf("extensionless output = %q, want %q", doc, want)
	}

	dir := filepath.Join(wd, "existing")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc, _, _, err = resolveConsolidatedOutput(dir, wd)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "slate.md"); doc != want {
		t.Errorf("directory output = %q, want %q", doc, want)
	}

	if _, _, _, err := resolveConsolidatedOutput("notes.txt", wd); err == nil {
		t.Error("expected an error for a non-Markdown output extension")
	}

	if _, _, stdout, err := resolveConsolidatedOutput("-", wd); err != nil || !stdout {
		t.Errorf("stdout output: stdout=%v err=%v", stdout, err)
	}
}

func TestResolveFilesOutput(t *testing.T) {
	wd := t.TempDir()
	got, err := resolveFilesOutput("", wd)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(wd, "slate-docs"); got != want {
		t.Errorf("default = %q, want %q", got, want)
	}
	if _, err := resolveFilesOutput("-", wd); err == nil {
		t.Error("expected an error for stdout in files mode")
	}
	if _, err := resolveFilesOutput("out.md", wd); err == nil {
		t.Error("expected an error for a .md path in files mode")
	}
	if got, err := resolveFilesOutput("docs/v1.2/", wd); err != nil {
		t.Errorf("trailing slash directory rejected: %v", err)
	} else if want := filepath.Join(wd, "docs", "v1.2"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOutputDocPath(t *testing.T) {
	cases := map[string]string{
		"src/main.go":       "src/main.go.md",
		"../outside.go":     "outside.go.md",
		`C:\src\windows.go`: "C:/src/windows.go.md",
	}
	for input, want := range cases {
		if got := outputDocPath(input); got != want {
			t.Errorf("outputDocPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestWithin(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "a", "b")
	if !pathx.Within(child, root) {
		t.Error("child not within root")
	}
	if pathx.Within(root, child) {
		t.Error("root incorrectly within child")
	}
}

func TestCheckConsolidated(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{"main.go": "package main\n"})

	missing := baseCLI()
	missing.Check = true
	err := missing.Run()
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("missing check error = %v", err)
	}

	if err := baseCLI().Run(); err != nil {
		t.Fatal(err)
	}
	upToDate := baseCLI()
	upToDate.Check = true
	if err := upToDate.Run(); err != nil {
		t.Fatalf("check after write: %v", err)
	}

	target := filepath.Join(root, "slate.md")
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, append(data, []byte("stale\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	stale := baseCLI()
	stale.Check = true
	err = stale.Run()
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("stale check error = %v", err)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{"main.go": "package main\n"})
	c := baseCLI()
	c.DryRun = true
	c.Output = "out.md"
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "out.md")); !os.IsNotExist(err) {
		t.Errorf("dry run created output: %v", err)
	}
}

func TestRefuseToOverwriteHandWrittenFile(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{
		"main.go":   "package main\n",
		"README.md": "# hand written\n",
	})
	c := baseCLI()
	c.Output = "README.md"
	if err := c.Run(); err == nil {
		t.Fatal("expected refusal to overwrite a hand-written file")
	}
	data, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# hand written\n" {
		t.Errorf("file was modified: %q", data)
	}

	forced := baseCLI()
	forced.Output = "README.md"
	forced.Force = true
	if err := forced.Run(); err != nil {
		t.Fatalf("forced overwrite: %v", err)
	}
}

func TestFailOnSecrets(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{
		".env":    "SECRET=1\n",
		"main.go": "package main\n",
	})
	c := baseCLI()
	c.FailOnSecrets = true
	if err := c.Run(); err == nil {
		t.Fatal("expected --fail-on-secrets to fail")
	}
}

func TestManifestOutput(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{"main.go": "package main\n"})
	c := baseCLI()
	c.Manifest = "docs.json"
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "docs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"tool": "slate"`) {
		t.Errorf("manifest missing tool:\n%s", data)
	}
	if !strings.Contains(string(data), `"path": "main.go"`) {
		t.Errorf("manifest missing file:\n%s", data)
	}
}

func TestWriteFileIsAtomicAndLeavesNoTemps(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "doc.md")
	if err := writeFile(target, "Generated by **slate**\nold\n"); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(target, "new content\n"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new content\n" {
		t.Errorf("content = %q", data)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".slate-") {
			t.Errorf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestCheckFilesDetectsStale(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{"src/main.go": "package main\n"})
	c := baseCLI()
	c.Mode = "files"
	c.Output = "docs"
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	check := baseCLI()
	check.Mode = "files"
	check.Output = "docs"
	check.Check = true
	if err := check.Run(); err != nil {
		t.Fatalf("up-to-date files check: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "extra.md"), []byte(strings.Repeat("x", 3000)+"\n\n*Generated by slate.*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := check.Run(); err == nil {
		t.Fatal("expected stale extra document to fail")
	}
}

func TestExecuteUsageExitCode(t *testing.T) {
	if code := Execute("dev", []string{"--not-a-flag"}); code != 2 {
		t.Errorf("flag parse exit code = %d, want 2", code)
	}
	if code := Execute("dev", []string{"--lang", "not-a-language"}); code != 2 {
		t.Errorf("validation exit code = %d, want 2", code)
	}
	if code := Execute("dev", []string{"--check", "--dry-run"}); code != 2 {
		t.Errorf("conflicting flags exit code = %d, want 2", code)
	}
}

func TestShortFlagsParse(t *testing.T) {
	parse := func(args ...string) *CLI {
		t.Helper()
		cli := &CLI{}
		parser, err := kong.New(cli, kong.Name("slate"))
		if err != nil {
			t.Fatalf("kong.New: %v", err)
		}
		if _, err := parser.Parse(args); err != nil {
			t.Fatalf("parse %q: %v", args, err)
		}
		return cli
	}

	cli := parse(
		"-m", "files", "-d", "2",
		"-i", "a.ignore", "-I", "src/**", "-x", "vendor",
		"-V", "-t", "include", "-e", "go", "-l", "go",
		"-L", "strip", "-G", "skip",
		"-s", "2MiB", "-S", "8MiB", "-w", "120",
		"-b", "-c", "-n", "-M", "m.json", "-f", "-W", "-q",
	)

	if cli.Mode != "files" {
		t.Errorf("-m: mode = %q, want files", cli.Mode)
	}
	if cli.Depth != 2 {
		t.Errorf("-d: depth = %d, want 2", cli.Depth)
	}
	if !reflect.DeepEqual(cli.IgnoreFile, []string{"a.ignore"}) {
		t.Errorf("-i: ignore-file = %v", cli.IgnoreFile)
	}
	if !reflect.DeepEqual(cli.Include, []string{"src/**"}) {
		t.Errorf("-I: include = %v", cli.Include)
	}
	if !reflect.DeepEqual(cli.Exclude, []string{"vendor"}) {
		t.Errorf("-x: exclude = %v", cli.Exclude)
	}
	if !cli.Vendor || !cli.IncludeBinary || !cli.Check || !cli.DryRun || !cli.Force || !cli.FailOnWarning || !cli.Quiet {
		t.Errorf("boolean shorts not applied: %+v", cli)
	}
	if cli.Tests != "include" || cli.Ext != "go" || cli.Lang != "go" || cli.LicenseHeader != "strip" || cli.Generated != "skip" {
		t.Errorf("value shorts not applied: %+v", cli)
	}
	if cli.MaxFileSize != "2MiB" || cli.MaxTotalSize != "8MiB" || cli.MaxLineLength != 120 {
		t.Errorf("size/width shorts not applied: %+v", cli)
	}
	if cli.Manifest != "m.json" {
		t.Errorf("-M: manifest = %q, want m.json", cli.Manifest)
	}
	if !cli.Gitignore {
		t.Error("-g/default: gitignore = false, want true")
	}

	if off := parse("--no-gitignore"); off.Gitignore {
		t.Error("--no-gitignore did not disable gitignore")
	}
	if on := parse("-g"); !on.Gitignore {
		t.Error("-g did not enable gitignore")
	}
}

func TestPerFileRerunOverwritesLargeGeneratedDocs(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{
		"main.go": "package main\n" + strings.Repeat("// filler\n", 2000),
	})
	for i := 0; i < 2; i++ {
		c := baseCLI()
		c.Mode = "files"
		c.Output = "docs"
		if err := c.Run(); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}
}

func TestRunPerFileRejectsOutputContainingStartFile(t *testing.T) {
	root := t.TempDir()
	inDir(t, root)
	writeCLITree(t, root, map[string]string{"main.go": "package main\n"})
	c := baseCLI()
	c.Mode = "files"
	c.Output = "."
	c.Path = "main.go"
	if err := c.Run(); err == nil {
		t.Fatal("expected an error when the output directory contains the start file")
	}
}
