package scan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tassok-wasi/slate/internal/detect"
)

func (s *scanner) walkDir(dir string, level int) error {
	if s.depth >= 0 && level > s.depth {
		return nil
	}
	s.loadDirIgnores(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if level == 0 {
			return fmt.Errorf("read %q: %w", dir, err)
		}
		s.warn("cannot read directory %q: %v", s.rel(dir), err)
		return nil
	}

	files := make([]os.DirEntry, 0, len(entries))
	dirs := make([]os.DirEntry, 0, len(entries))
	for _, entry := range entries {
		abs := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			if !s.shouldSkipDir(abs, entry.Name()) {
				dirs = append(dirs, entry)
			}
			continue
		}
		if !entry.Type().IsRegular() {

			continue
		}
		files = append(files, entry)
	}

	files = SortEntries(files, func(e os.DirEntry) string { return e.Name() })
	for _, entry := range files {
		abs := filepath.Join(dir, entry.Name())
		if !s.shouldScanFile(abs, entry.Name()) {
			continue
		}
		if err := s.processFile(abs); err != nil {
			if errors.Is(err, errSkip) {
				continue
			}
			s.warn("cannot read file %q: %v", s.rel(abs), err)
		}
	}

	if s.depth >= 0 && level >= s.depth {
		return nil
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name() < dirs[j].Name() })
	for _, entry := range dirs {
		abs := filepath.Join(dir, entry.Name())
		if s.shouldSkipDir(abs, entry.Name()) {
			continue
		}
		if err := s.walkDir(abs, level+1); err != nil {
			return err
		}
	}
	return nil
}

func (s *scanner) shouldScanFile(abs, name string) bool {
	rel := s.rel(abs)
	if s.isSkipFile(abs) {
		return false
	}
	if !ShouldIncludeFileInDir(name, s.inTestDir(abs), s.opts.TestMode) {
		return false
	}
	if s.exclude.Matches(rel, false) {
		return false
	}
	if s.matcher.Ignored(rel, false) && !s.include.Matches(rel, false) {
		return false
	}
	if s.vendorBlocked(abs, rel) {
		return false
	}
	language, ok := detect.DetectLanguage(abs)
	if !ok {
		return false
	}
	return s.selected(language, name)
}

func (s *scanner) shouldSkipDir(abs, name string) bool {
	rel := s.rel(abs)
	lower := strings.ToLower(name)
	if vcsDirs[lower] {
		return true
	}
	if s.isSkipDir(abs) {
		return true
	}
	if !s.opts.Vendor && vendorDirs[lower] && !s.include.ExplicitlyCouldContain(rel) {
		return true
	}
	if !ShouldEnterDir(name, s.opts.TestMode) {
		return true
	}
	if s.exclude.Matches(rel, true) {
		return true
	}
	if s.matcher.Ignored(rel, true) {

		if s.include.CouldContain(rel) {
			return false
		}
		return true
	}
	return false
}

var vcsDirs = map[string]bool{
	".git": true,
	".hg":  true,
	".svn": true,
	".jj":  true,
}

var vendorDirs = map[string]bool{
	".cache":           true,
	".gradle":          true,
	".mypy_cache":      true,
	".next":            true,
	".nox":             true,
	".nuxt":            true,
	".pytest_cache":    true,
	".ruff_cache":      true,
	".svelte-kit":      true,
	".terraform":       true,
	".tox":             true,
	".venv":            true,
	"__pycache__":      true,
	"bower_components": true,
	"build":            true,
	"carthage":         true,
	"coverage":         true,
	"deps":             true,
	"deriveddata":      true,
	"dist":             true,
	"htmlcov":          true,
	"jspm_packages":    true,
	"node_modules":     true,
	"out":              true,
	"pods":             true,
	"target":           true,
	"third-party":      true,
	"third_party":      true,
	"vendor":           true,
	"venv":             true,
	"virtualenv":       true,
}

func (s *scanner) selected(language detect.Language, name string) bool {
	if len(s.exts) == 0 && len(s.opts.Langs) == 0 {
		return true
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filepath.Base(name)), "."))
	if ext != "" && s.exts[ext] {
		return true
	}
	for _, value := range s.opts.Langs {
		if detect.MatchesLanguage(language, value) {
			return true
		}
	}
	return false
}

func (s *scanner) vendorBlocked(abs, rel string) bool {
	if s.opts.Vendor || !s.inDefaultVendorDir(abs) {
		return false
	}
	return !s.include.Matches(rel, false)
}

func (s *scanner) inDefaultVendorDir(abs string) bool {
	rel, err := filepath.Rel(s.result.ScanRoot, abs)
	if err != nil {
		return false
	}
	dir := filepath.Dir(rel)
	if dir == "." || dir == "" {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
		if vendorDirs[strings.ToLower(part)] {
			return true
		}
	}
	return false
}
