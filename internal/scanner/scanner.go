// Package scanner traverses a source tree, applies ignore/test/size/binary
// filters, detects languages and license headers, and returns the files that
// should be rendered as Markdown.
package scanner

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
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/tassok-wasi/slate/internal/binary"
	"github.com/tassok-wasi/slate/internal/ccsort"
	"github.com/tassok-wasi/slate/internal/filter"
	"github.com/tassok-wasi/slate/internal/generated"
	"github.com/tassok-wasi/slate/internal/gitroot"
	"github.com/tassok-wasi/slate/internal/ignore"
	"github.com/tassok-wasi/slate/internal/lang"
	"github.com/tassok-wasi/slate/internal/license"
	"github.com/tassok-wasi/slate/internal/pathx"
	"github.com/tassok-wasi/slate/internal/secret"
)

// SkipReason identifies why a recognized source file was not included.
type SkipReason string

const (
	SkipBinary     SkipReason = "binary"
	SkipTooLarge   SkipReason = "too-large"
	SkipUnreadable SkipReason = "unreadable"
	SkipGenerated  SkipReason = "generated"
	SkipBudget     SkipReason = "budget"
	SkipOutput     SkipReason = "slate-output"
)

// Skip records a recognized source file that was excluded by a guardrail.
type Skip struct {
	RelPath string
	Reason  SkipReason
	Size    int64
	Limit   int64
}

// File is one source file selected for documentation.
type File struct {
	AbsPath string
	// RelPath is relative to the Git root when inside a repository, otherwise
	// relative to the invocation working directory. It always uses forward
	// slashes.
	RelPath  string
	Language lang.Language
	Size     int64
	Lines    int
	SHA256   string
	Content  string
	License  license.Detection
	// Generated is the detection kind ("marker" or "minified", or empty).
	Generated generated.Kind
	// GeneratedLabel reports whether generated detection should be shown in
	// the rendered document.
	GeneratedLabel bool
	// Secret is a short reason when the file name or content looks sensitive.
	Secret string
	// Truncated reports whether one or more lines were shortened.
	Truncated bool
}

// Result is the complete scan result.
type Result struct {
	ScanRoot   string
	WorkDir    string
	ReportBase string
	// BaseKind is "git" or "working directory".
	BaseKind    string
	GitRoot     string
	InGit       bool
	Version     string
	LicenseMode license.Mode
	// GeneratedMode controls how detected generated files are rendered.
	GeneratedMode generated.Mode
	Files         []File
	Skipped       []Skip
	Warnings      []string
}

// Options configures a scan.
type Options struct {
	// Start is the file or directory to scan. Empty means WorkDir.
	Start string
	// WorkDir is the invocation working directory used for path reporting.
	// Empty means the process working directory.
	WorkDir string
	// Depth is -1 for unlimited, 0 for only the starting directory, and N
	// for N levels of subdirectories.
	Depth        int
	UseGitignore bool
	// Include and Exclude are paths or globs relative to the reporting base.
	Include []string
	Exclude []string
	// TestMode defaults to exclude.
	TestMode filter.TestMode
	// MaxFileSize is the maximum file size in bytes; 0 is unlimited.
	MaxFileSize int64
	// MaxTotalSize stops adding files once their combined source size would
	// exceed this many bytes; 0 is unlimited.
	MaxTotalSize int64
	// MaxFiles stops adding files once this many files have been selected;
	// 0 is unlimited.
	MaxFiles int
	// MaxLineLength truncates longer lines in the rendered content; 0 keeps
	// lines intact.
	MaxLineLength int
	// GeneratedMode defaults to label.
	GeneratedMode generated.Mode
	// Exts and Langs form a union whitelist. Empty means no restriction.
	Exts  []string
	Langs []string
	// Vendor includes vendored/dependency directories that are skipped by
	// default.
	Vendor bool
	// IgnoreFiles are additional ignore files, given as absolute paths.
	IgnoreFiles []string
	// IncludeBinary disables the binary guardrail.
	IncludeBinary bool
	// LicenseMode defaults to keep.
	LicenseMode license.Mode
	// SkipFiles are exact absolute paths that must never be scanned.
	SkipFiles []string
	// SkipDirs are absolute directory trees that must never be scanned.
	SkipDirs []string
	Resolver pathx.Resolver
	Warnf    func(format string, args ...any)
}

type scanner struct {
	opts      Options
	result    *Result
	resolver  pathx.Resolver
	matcher   *ignore.Matcher
	include   *ignore.PathSet
	exclude   *ignore.PathSet
	skipFiles map[string]bool
	skipDirs  []string
	loaded    map[string]bool
	exts      map[string]bool
	depth     int
	total     int64
}

// Run performs a scan.
func Run(opts Options) (*Result, error) {
	if opts.Resolver == nil {
		opts.Resolver = pathx.New()
	}
	r := opts.Resolver
	if opts.WorkDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		opts.WorkDir = wd
	}
	workAbs, err := filepath.Abs(opts.WorkDir)
	if err != nil {
		return nil, fmt.Errorf("resolve working directory: %w", err)
	}
	opts.WorkDir = filepath.Clean(workAbs)
	if opts.Start == "" {
		opts.Start = opts.WorkDir
	}
	startExpanded, err := r.Expand(opts.Start)
	if err != nil {
		return nil, fmt.Errorf("resolve scan path: %w", err)
	}
	startAbs := startExpanded
	if !filepath.IsAbs(startAbs) {
		startAbs = filepath.Join(opts.WorkDir, startAbs)
	}
	startAbs = filepath.Clean(startAbs)
	info, err := os.Stat(startAbs)
	if err != nil {
		return nil, fmt.Errorf("scan path %q: %w", opts.Start, err)
	}
	if opts.TestMode == "" {
		opts.TestMode = filter.ExcludeTests
	}
	if opts.LicenseMode == "" {
		opts.LicenseMode = license.Keep
	}
	if opts.GeneratedMode == "" {
		opts.GeneratedMode = generated.Label
	}

	base := opts.WorkDir
	baseKind := "working directory"
	inGit := false
	gitRoot := ""
	if root, ok, err := gitroot.Find(opts.WorkDir); err != nil {
		return nil, fmt.Errorf("detect Git root: %w", err)
	} else if ok {
		base = root
		baseKind = "git"
		inGit = true
		gitRoot = root
	}

	include, err := ignore.ParsePaths(expandSpecs(opts.Include, r), base)
	if err != nil {
		return nil, err
	}
	exclude, err := ignore.ParsePaths(expandSpecs(opts.Exclude, r), base)
	if err != nil {
		return nil, err
	}

	s := &scanner{
		opts:      opts,
		resolver:  r,
		matcher:   ignore.NewMatcher(),
		include:   include,
		exclude:   exclude,
		skipFiles: map[string]bool{},
		loaded:    map[string]bool{},
		exts:      normalizeExts(opts.Exts),
		depth:     opts.Depth,
		result: &Result{
			ScanRoot:      startAbs,
			WorkDir:       opts.WorkDir,
			ReportBase:    base,
			BaseKind:      baseKind,
			GitRoot:       gitRoot,
			InGit:         inGit,
			LicenseMode:   opts.LicenseMode,
			GeneratedMode: opts.GeneratedMode,
		},
	}
	for _, p := range opts.SkipFiles {
		if abs, err := filepath.Abs(joinWorkDir(opts.WorkDir, p)); err == nil {
			s.skipFiles[filepath.Clean(abs)] = true
		}
	}
	for _, p := range opts.SkipDirs {
		if abs, err := filepath.Abs(joinWorkDir(opts.WorkDir, p)); err == nil {
			s.skipDirs = append(s.skipDirs, filepath.Clean(abs))
		}
	}

	if !info.IsDir() {
		if err := s.processFile(startAbs); err != nil && !errors.Is(err, errSkip) {
			return nil, err
		}
		return s.result, nil
	}

	if opts.UseGitignore {
		if inGit {
			excludeFile := filepath.Join(gitRoot, ".git", "info", "exclude")
			if data, err := os.ReadFile(excludeFile); err == nil {
				if err := s.matcher.Add("", data); err != nil {
					s.warn("cannot parse %s: %v", excludeFile, err)
				}
			}
		}
	}
	s.loadIgnoreChain(startAbs, base)
	for _, ignoreFile := range opts.IgnoreFiles {
		if err := s.loadExplicitIgnore(ignoreFile); err != nil {
			return nil, err
		}
	}

	if err := s.walkDir(startAbs, 0); err != nil {
		return nil, err
	}
	return s.result, nil
}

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
			// Symlinks and special files are deliberately skipped.
			continue
		}
		files = append(files, entry)
	}

	// Headers are placed directly before matching implementations inside
	// each directory.
	files = ccsort.SortEntries(files, func(e os.DirEntry) string { return e.Name() })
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
	if !filter.ShouldIncludeFileInDir(name, s.inTestDir(abs), s.opts.TestMode) {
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
	language, ok := lang.Detect(abs)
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
	if !filter.ShouldEnterDir(name, s.opts.TestMode) {
		return true
	}
	if s.exclude.Matches(rel, true) {
		return true
	}
	if s.matcher.Ignored(rel, true) {
		// Like Git, do not descend into an ignored directory unless an
		// explicit --include path selects something below it. Negating a
		// child of an ignored directory is not enough (the parent itself
		// must be unignored), so pruning here is both correct and fast.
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

// vendorDirs are dependency and cache directories that almost never belong in
// a codebase document. --vendor includes them.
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

// selected applies the --ext/--lang union whitelist. Empty lists select
// everything.
func (s *scanner) selected(language lang.Language, name string) bool {
	if len(s.exts) == 0 && len(s.opts.Langs) == 0 {
		return true
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filepath.Base(name)), "."))
	if ext != "" && s.exts[ext] {
		return true
	}
	for _, value := range s.opts.Langs {
		if lang.Matches(language, value) {
			return true
		}
	}
	return false
}

// vendorBlocked applies default dependency/build directory exclusions to
// individual files as well as directories. An explicit --include path (or
// --vendor) opts a file back in. Directories at or above the scan root are
// ignored, so starting slate inside a vendor directory still scans it.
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

var errSkip = errors.New("skip file")

func (s *scanner) processFile(abs string) error {
	name := filepath.Base(abs)
	rel := s.rel(abs)
	if s.isSkipFile(abs) {
		return errSkip
	}
	if !filter.ShouldIncludeFileInDir(name, s.inTestDir(abs), s.opts.TestMode) {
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
	language, ok := lang.Detect(abs)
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
	if !s.opts.IncludeBinary && binary.IsBinary(data) {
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
	if abs != s.result.ScanRoot && !s.include.Matches(rel, false) && looksLikeSlateOutput(raw) {
		s.skip(rel, SkipOutput, dataLen)
		return errSkip
	}
	kind := generated.Detect(raw)
	if s.opts.GeneratedMode == generated.Skip && kind != generated.None {
		s.skip(rel, SkipGenerated, dataLen)
		return errSkip
	}

	secretReason := secret.Detect(rel, raw)
	if secretReason != "" {
		s.warn("secret risk in %s: %s", rel, secretReason)
	}

	lines := countLines(raw)
	sum := sha256.Sum256(data)
	det := license.Detect(raw)
	content := license.Apply(raw, det, s.opts.LicenseMode)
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
		GeneratedLabel: kind != generated.None && s.opts.GeneratedMode == generated.Label,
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

// looksLikeSlateOutput recognizes documents and manifests written by earlier
// runs. They are skipped so a scan does not recursively document its own
// artifacts (and so --check stays stable even when flags differ slightly).
func looksLikeSlateOutput(raw string) bool {
	const window = 4096
	head := raw
	if len(head) > window {
		head = head[:window]
	}
	trimmed := strings.TrimSpace(head)
	if strings.HasPrefix(trimmed, "# Codebase Documentation") && strings.Contains(head, "Generated by **slate**") {
		return true
	}
	if strings.Contains(head, `"tool": "slate"`) && strings.Contains(head, `"path_base"`) {
		return true
	}
	tail := raw
	if len(tail) > window {
		tail = tail[len(tail)-window:]
	}
	return strings.HasPrefix(trimmed, "# ") && strings.Contains(tail, "*Generated by slate")
}

// outputArtifact recognizes prior slate documents and manifests before a
// guardrail can classify them as oversized or over-budget. Only Markdown and
// JSON-like extensions are examined.
func (s *scanner) outputArtifact(abs, rel string) bool {
	if abs == s.result.ScanRoot || s.include.Matches(rel, false) {
		return false
	}
	switch strings.ToLower(filepath.Ext(abs)) {
	case ".md", ".markdown", ".mdx", ".json", ".jsonc", ".json5":
	default:
		return false
	}
	return fileLooksLikeSlateOutput(abs)
}

func fileLooksLikeSlateOutput(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()

	const window = 4096
	head := make([]byte, window)
	n, err := file.Read(head)
	if err != nil && err != io.EOF {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	var b strings.Builder
	b.Write(head[:n])
	if info.Size() > window {
		if _, err := file.Seek(info.Size()-window, io.SeekStart); err != nil {
			return false
		}
		tail := make([]byte, window)
		n, err = file.Read(tail)
		if err != nil && err != io.EOF {
			return false
		}
		b.WriteByte('\n')
		b.Write(tail[:n])
	}
	return looksLikeSlateOutput(b.String())
}

// truncateLines shortens lines longer than max runes. The returned bool
// reports whether anything changed.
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
		if filter.IsTestDir(part) {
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

// loadIgnoreChain preloads ignore files from anchor down to dir's parent (or
// dir itself when it is the anchor). Both .gitignore (when enabled) and
// .slateignore are considered.
func (s *scanner) loadIgnoreChain(dir, base string) {
	anchor := base
	if !within(dir, base) {
		anchor = s.opts.WorkDir
		if !within(dir, anchor) {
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
		if within(chain[i], anchor) {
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
	if within(dir, s.result.ReportBase) {
		baseRel = s.rel(dir)
		if filepath.Clean(dir) == filepath.Clean(s.result.ReportBase) {
			baseRel = ""
		}
	}
	if err := s.matcher.Add(baseRel, data); err != nil {
		s.warn("cannot parse %s: %v", ignorePath, err)
	}
}

func within(p, ancestor string) bool {
	rel, err := filepath.Rel(ancestor, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// CountByReason returns the number of skipped files per guardrail reason.
func (r *Result) CountByReason() map[SkipReason]int {
	out := make(map[SkipReason]int)
	for _, s := range r.Skipped {
		out[s.Reason]++
	}
	return out
}

func expandSpecs(specs []string, resolver pathx.Resolver) []string {
	out := make([]string, 0, len(specs))
	for _, spec := range specs {
		expanded, err := resolver.Expand(spec)
		if err != nil {
			out = append(out, spec)
			continue
		}
		out = append(out, expanded)
	}
	return out
}

func joinWorkDir(workDir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(workDir, p)
}

// LanguageCounts returns file counts keyed by language display name.
func (r *Result) LanguageCounts() map[string]int {
	out := make(map[string]int)
	for _, f := range r.Files {
		out[f.Language.Name]++
	}
	return out
}

// TotalSize returns the combined source size in bytes.
func (r *Result) TotalSize() int64 {
	var total int64
	for _, f := range r.Files {
		total += f.Size
	}
	return total
}

// TotalLines returns the combined source line count.
func (r *Result) TotalLines() int {
	total := 0
	for _, f := range r.Files {
		total += f.Lines
	}
	return total
}

// SecretRiskFiles returns the number of included files with a secret warning.
func (r *Result) SecretRiskFiles() int {
	count := 0
	for _, f := range r.Files {
		if f.Secret != "" {
			count++
		}
	}
	return count
}

// EstimatedTokens returns a rough byte/4 token estimate for the included
// source. It is a planning aid, not a tokenizer.
func (r *Result) EstimatedTokens() int64 {
	return (r.TotalSize() + 3) / 4
}
