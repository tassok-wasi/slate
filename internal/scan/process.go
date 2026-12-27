package scan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/tassok-wasi/slate/internal/detect"
	"github.com/tassok-wasi/slate/internal/pathx"
)

var errSkip = errors.New("skip file")

func (s *scanner) processFile(abs string) error {
	name := filepath.Base(abs)
	rel := s.rel(abs)
	if s.isSkipFile(abs) {
		return errSkip
	}
	if !ShouldIncludeFileInDir(name, s.inTestDir(abs), s.opts.TestMode) {
		return errSkip
	}
	if s.exclude.Matches(rel, false) {
		return errSkip
	}
	if s.matcher.Ignored(rel, false) && !s.include.Matches(rel, false) {
		return errSkip
	}
	if s.vendorBlocked(abs, rel) {
		return errSkip
	}
	language, ok := detect.DetectLanguage(abs)
	if !ok || !s.selected(language, name) {
		return errSkip
	}
	info, err := os.Stat(abs)
	if err != nil {
		s.skip(rel, SkipUnreadable, 0)
		return err
	}
	size := info.Size()
	if s.opts.MaxFileSize > 0 && size > s.opts.MaxFileSize {
		if s.outputArtifact(abs, rel) {
			s.skip(rel, SkipOutput, size)
			return errSkip
		}
		s.skip(rel, SkipTooLarge, size)
		return errSkip
	}
	if s.opts.MaxFiles > 0 && len(s.result.Files) >= s.opts.MaxFiles {
		if s.outputArtifact(abs, rel) {
			s.skip(rel, SkipOutput, size)
			return errSkip
		}
		s.skip(rel, SkipBudget, size)
		return errSkip
	}
	if s.opts.MaxTotalSize > 0 && s.total+size > s.opts.MaxTotalSize {
		if s.outputArtifact(abs, rel) {
			s.skip(rel, SkipOutput, size)
			return errSkip
		}
		s.skip(rel, SkipBudget, size)
		return errSkip
	}

	file, err := os.Open(abs)
	if err != nil {
		s.skip(rel, SkipUnreadable, size)
		return err
	}
	defer file.Close()

	var data []byte
	if s.opts.MaxFileSize > 0 {
		data, err = io.ReadAll(io.LimitReader(file, s.opts.MaxFileSize+1))
	} else {
		data, err = io.ReadAll(file)
	}
	if err != nil {
		s.skip(rel, SkipUnreadable, size)
		return err
	}
	if s.opts.MaxFileSize > 0 && int64(len(data)) > s.opts.MaxFileSize {
		s.skip(rel, SkipTooLarge, int64(len(data)))
		return errSkip
	}
	if !s.opts.IncludeBinary && detect.IsBinary(data) {
		s.skip(rel, SkipBinary, int64(len(data)))
		return errSkip
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	dataLen := int64(len(data))
	if s.opts.MaxTotalSize > 0 && s.total+dataLen > s.opts.MaxTotalSize {
		s.skip(rel, SkipBudget, dataLen)
		return errSkip
	}

	raw := string(data)
	if abs != s.result.ScanRoot && !s.include.Matches(rel, false) && detect.LooksLikeSlateOutput(raw) {
		s.skip(rel, SkipOutput, dataLen)
		return errSkip
	}
	kind := detect.DetectGenerated(raw)
	if s.opts.GeneratedMode == detect.GeneratedSkip && kind != detect.GeneratedNone {
		s.skip(rel, SkipGenerated, dataLen)
		return errSkip
	}

	secretReason := detect.DetectSecret(rel, raw)
	if secretReason != "" {
		s.warn("secret risk in %s: %s", rel, secretReason)
	}

	lines := countLines(raw)
	sum := sha256.Sum256(data)
	det := detect.DetectLicense(raw)
	content := detect.ApplyLicense(raw, det, s.opts.LicenseMode)
	content, truncated := truncateLines(content, s.opts.MaxLineLength)

	s.result.Files = append(s.result.Files, File{
		AbsPath:        abs,
		RelPath:        rel,
		Language:       language,
		Size:           dataLen,
		Lines:          lines,
		SHA256:         hex.EncodeToString(sum[:]),
		Content:        content,
		License:        det,
		Generated:      kind,
		GeneratedLabel: kind != detect.GeneratedNone && s.opts.GeneratedMode == detect.GeneratedLabel,
		Secret:         secretReason,
		Truncated:      truncated,
	})
	s.total += dataLen
	return nil
}

func countLines(content string) int {
	if content == "" {
		return 0
	}
	n := strings.Count(content, "\n")
	if !strings.HasSuffix(content, "\n") {
		n++
	}
	return n
}

func (s *scanner) outputArtifact(abs, rel string) bool {
	if abs == s.result.ScanRoot || s.include.Matches(rel, false) {
		return false
	}
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".md", ".markdown", ".mdx", ".json", ".jsonc", ".json5":
	default:
		return false
	}
	return detect.FileLooksLikeSlateOutput(abs)
}

func truncateLines(content string, max int) (string, bool) {
	if max <= 0 {
		return content, false
	}
	lines := strings.Split(content, "\n")
	changed := false
	for i, line := range lines {
		if utf8.RuneCountInString(line) <= max {
			continue
		}
		runes := []rune(line)
		lines[i] = string(runes[:max]) + " ... [line truncated by slate]"
		changed = true
	}
	if !changed {
		return content, false
	}
	return strings.Join(lines, "\n"), true
}

func normalizeExts(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		value = strings.TrimPrefix(value, "*.")
		value = strings.TrimPrefix(value, ".")
		if value != "" {
			out[value] = true
		}
	}
	return out
}

func (s *scanner) rel(abs string) string {
	rel, err := s.resolver.Rel(s.result.ReportBase, abs)
	if err != nil {
		return pathx.Slash(abs)
	}
	rel = path.Clean(rel)
	if rel == "." {
		return filepath.Base(abs)
	}
	return rel
}

func (s *scanner) isSkipFile(abs string) bool {
	return s.skipFiles[filepath.Clean(abs)]
}

func (s *scanner) inTestDir(abs string) bool {
	rel := strings.TrimSuffix(s.rel(abs), filepath.Base(abs))
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if IsTestDir(part) {
			return true
		}
	}
	return false
}

func (s *scanner) isSkipDir(abs string) bool {
	clean := filepath.Clean(abs)
	for _, dir := range s.skipDirs {
		if clean == dir || strings.HasPrefix(clean, dir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (s *scanner) skip(rel string, reason SkipReason, size int64) {
	limit := s.opts.MaxFileSize
	switch reason {
	case SkipGenerated, SkipOutput:
		limit = 0
	case SkipBudget:
		limit = s.opts.MaxTotalSize
		if limit == 0 {
			limit = int64(s.opts.MaxFiles)
		}
	}
	s.result.Skipped = append(s.result.Skipped, Skip{
		RelPath: rel,
		Reason:  reason,
		Size:    size,
		Limit:   limit,
	})
}

func (s *scanner) warn(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	s.result.Warnings = append(s.result.Warnings, msg)
	if s.opts.Warnf != nil {
		s.opts.Warnf("%s", msg)
	}
}
