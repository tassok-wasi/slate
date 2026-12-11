package cli

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/tassok-wasi/slate/internal/markdown"
	"github.com/tassok-wasi/slate/internal/pathx"
	"github.com/tassok-wasi/slate/internal/scanner"
)

func renderFileDocs(result *scanner.Result, outputDir string) (map[string]string, []markdown.IndexLink, error) {
	docs := make(map[string]string, len(result.Files)+1)
	links := make([]markdown.IndexLink, 0, len(result.Files))
	seen := make(map[string]string, len(result.Files)+1)
	for _, file := range result.Files {
		docRel := outputDocPath(file.RelPath)
		target := filepath.Join(outputDir, filepath.FromSlash(docRel))
		if !within(target, outputDir) {
			return nil, nil, fmt.Errorf("refusing to write %q outside output directory", target)
		}
		key := pathKey(target)
		if previous, ok := seen[key]; ok && previous != target {
			return nil, nil, fmt.Errorf("per-file output collision between %q and %q (paths differ only by case on a case-insensitive filesystem)", previous, target)
		}
		seen[key] = target
		docs[target] = markdown.RenderFile(result, file)
		links = append(links, markdown.IndexLink{Source: file.RelPath, Doc: docRel})
	}
	indexPath := filepath.Join(outputDir, "index.md")
	docs[indexPath] = markdown.RenderIndex(result, links)
	return docs, links, nil
}

func summaryWriter(manifestStdout bool) io.Writer {
	if manifestStdout {
		return os.Stderr
	}
	return os.Stdout
}

func writeManifest(path string, stdout bool, data []byte) error {
	if data == nil {
		return nil
	}
	if stdout {
		_, err := os.Stdout.Write(data)
		return err
	}
	return writeFile(path, string(data))
}

func resolveConsolidatedOutput(raw, wd string) (docPath, absPath string, stdout bool, err error) {
	if strings.TrimSpace(raw) == "" {
		raw = "slate.md"
	}
	if raw == "-" {
		return "", "", true, nil
	}
	resolver := pathx.New()
	expanded, err := resolver.Expand(raw)
	if err != nil {
		return "", "", false, err
	}
	abs, err := absFrom(wd, expanded)
	if err != nil {
		return "", "", false, err
	}
	isDir := strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, `\`)
	if info, statErr := os.Stat(abs); statErr == nil && info.IsDir() {
		isDir = true
	}
	if !isDir {
		ext := strings.ToLower(filepath.Ext(abs))
		if ext == "" {
			isDir = true
		} else if ext != ".md" && ext != ".markdown" && ext != ".mdx" {
			return "", "", false, fmt.Errorf("output file %q must have a .md, .markdown, or .mdx extension or be a directory", raw)
		}
	}
	if isDir {
		abs = filepath.Join(abs, "slate.md")
	}
	return abs, abs, false, nil
}

func resolveFilesOutput(raw, wd string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		raw = "slate-docs"
	}
	if raw == "-" {
		return "", fmt.Errorf("per-file mode requires an output directory, not stdout")
	}
	resolver := pathx.New()
	expanded, err := resolver.Expand(raw)
	if err != nil {
		return "", err
	}
	abs, err := absFrom(wd, expanded)
	if err != nil {
		return "", err
	}
	if info, statErr := os.Stat(abs); statErr == nil && !info.IsDir() {
		return "", fmt.Errorf("per-file output path %q is a file, not a directory", raw)
	}
	if filepath.Ext(abs) != "" && !strings.HasSuffix(raw, "/") && !strings.HasSuffix(raw, `\`) {
		switch strings.ToLower(filepath.Ext(abs)) {
		case ".md", ".markdown", ".mdx":
			return "", fmt.Errorf("per-file output path %q must be a directory, not a Markdown file", raw)
		}
	}
	return abs, nil
}

func outputDocPath(rel string) string {
	clean := path.Clean("/" + strings.ReplaceAll(rel, `\`, "/"))
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." {
		clean = "source"
	}
	return clean + ".md"
}

func writeFile(filename, content string) error {
	dir := filepath.Dir(filename)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory %q: %w", dir, err)
		}
	}
	tmp, err := os.CreateTemp(dir, ".slate-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file for %q: %w", filename, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %q: %w", filename, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync %q: %w", filename, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %q: %w", filename, err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("chmod %q: %w", filename, err)
	}
	if err := os.Rename(tmpName, filename); err != nil {
		return fmt.Errorf("replace %q: %w", filename, err)
	}
	cleanup = false
	return nil
}
