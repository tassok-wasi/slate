package scan

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tassok-wasi/slate/internal/pathx"
)

func (s *scanner) loadIgnoreChain(dir, base string) {
	anchor := base
	if !pathx.Within(dir, base) {
		anchor = s.opts.WorkDir
		if !pathx.Within(dir, anchor) {
			anchor = dir
		}
	}
	var chain []string
	for d := dir; ; d = filepath.Dir(d) {
		chain = append(chain, d)
		if d == anchor || d == filepath.Dir(d) {
			break
		}
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if pathx.Within(chain[i], anchor) {
			s.loadDirIgnores(chain[i])
		}
	}
}

func (s *scanner) loadDirIgnores(dir string) {
	if s.opts.UseGitignore {
		s.loadIgnore(dir, ".gitignore")
	}
	s.loadIgnore(dir, ".slateignore")
}

func (s *scanner) loadIgnore(dir, filename string) {
	key := filepath.Clean(dir) + "\x00" + filename
	if s.loaded[key] {
		return
	}
	s.loaded[key] = true
	ignorePath := filepath.Join(dir, filename)
	data, err := os.ReadFile(ignorePath)
	if err != nil {
		if !os.IsNotExist(err) {
			s.warn("cannot read %s: %v", ignorePath, err)
		}
		return
	}
	s.addIgnore(filepath.Dir(ignorePath), ignorePath, data)
}

func (s *scanner) loadExplicitIgnore(ignorePath string) error {
	data, err := os.ReadFile(ignorePath)
	if err != nil {
		return fmt.Errorf("read ignore file %q: %w", ignorePath, err)
	}
	s.addIgnore(filepath.Dir(ignorePath), ignorePath, data)
	return nil
}

func (s *scanner) addIgnore(dir, ignorePath string, data []byte) {
	baseRel := ""
	if pathx.Within(dir, s.result.ReportBase) {
		baseRel = s.rel(dir)
		if filepath.Clean(dir) == filepath.Clean(s.result.ReportBase) {
			baseRel = ""
		}
	}
	if err := s.matcher.Add(baseRel, data); err != nil {
		s.warn("cannot parse %s: %v", ignorePath, err)
	}
}
