package cli

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tassok-wasi/slate/internal/detect"
	"github.com/tassok-wasi/slate/internal/pathx"
	"github.com/tassok-wasi/slate/internal/render"
	"github.com/tassok-wasi/slate/internal/scan"
)

func checkConsolidated(result *scan.Result, outputAbs string) error {
	want := render.Render(result)
	got, err := os.ReadFile(outputAbs)
	if err != nil {
		return &ExitError{Code: 1, Err: fmt.Errorf("documentation is missing or unreadable: %s", outputAbs)}
	}
	if string(got) != want {
		return &ExitError{Code: 1, Err: fmt.Errorf("documentation is stale: %s", outputAbs)}
	}
	return nil
}

func checkFiles(result *scan.Result, outputDir string) error {
	docs, _, err := renderFileDocs(result, outputDir)
	if err != nil {
		return err
	}
	var stale []string
	for target, want := range docs {
		got, err := os.ReadFile(target)
		if err != nil || string(got) != want {
			stale = append(stale, target)
		}
	}
	expected := make(map[string]bool, len(docs))
	for target := range docs {
		expected[pathx.PathKey(target)] = true
	}
	_ = filepath.WalkDir(outputDir, func(target string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return nil
		}
		if strings.ToLower(filepath.Ext(target)) != ".md" || expected[pathx.PathKey(target)] {
			return nil
		}
		if marked, err := hasSlateMarker(target); err == nil && marked {
			stale = append(stale, target)
		}
		return nil
	})
	if len(stale) > 0 {
		sort.Strings(stale)
		preview := stale
		if len(preview) > 5 {
			preview = preview[:5]
		}
		return &ExitError{Code: 1, Err: fmt.Errorf("documentation is stale (%d file(s), e.g. %s)", len(stale), strings.Join(preview, ", "))}
	}
	return nil
}

func ensureNotSource(result *scan.Result, target string, force bool) error {
	if force {
		return nil
	}
	for _, f := range result.Files {
		if pathx.SamePath(f.AbsPath, target) {
			return fmt.Errorf("refusing to overwrite scanned source file %q (use --force to allow it)", f.RelPath)
		}
	}
	return nil
}

func ensureSafeOverwrite(target string, force bool) error {
	if force {
		return nil
	}
	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("inspect %q: %w", target, err)
	}
	if info.IsDir() {
		return fmt.Errorf("refusing to replace directory %q", target)
	}
	marked, err := hasSlateMarker(target)
	if err != nil {
		return fmt.Errorf("inspect %q: %w", target, err)
	}
	if !marked {
		return fmt.Errorf("refusing to overwrite %q because it does not look like slate-generated documentation (use --force)", target)
	}
	return nil
}

func hasSlateMarker(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	const window = 4096
	head := make([]byte, window)
	n, err := file.Read(head)
	if err != nil && err != io.EOF {
		return false, err
	}
	if detect.IsSlateMarker(string(head[:n])) {
		return true, nil
	}

	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if info.Size() <= window {
		return false, nil
	}
	if _, err := file.Seek(info.Size()-window, io.SeekStart); err != nil {
		return false, err
	}
	tail := make([]byte, window)
	n, err = file.Read(tail)
	if err != nil && err != io.EOF {
		return false, err
	}
	return detect.IsSlateMarker(string(tail[:n])), nil
}
