package scan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tassok-wasi/slate/internal/detect"
	"github.com/tassok-wasi/slate/internal/pathx"
)

type SkipReason string

const (
	SkipBinary     SkipReason = "binary"
	SkipTooLarge   SkipReason = "too-large"
	SkipUnreadable SkipReason = "unreadable"
	SkipGenerated  SkipReason = "generated"
	SkipBudget     SkipReason = "budget"
	SkipOutput     SkipReason = "slate-output"
)

type Skip struct {
	RelPath string
	Reason  SkipReason
	Size    int64
	Limit   int64
}

type File struct {
	AbsPath string

	RelPath  string
	Language detect.Language
	Size     int64
	Lines    int
	SHA256   string
	Content  string
	License  detect.LicenseDetection

	Generated detect.GeneratedKind

	GeneratedLabel bool

	Secret string

	Truncated bool
}

type Result struct {
	ScanRoot   string
	WorkDir    string
	ReportBase string

	BaseKind    string
	GitRoot     string
	InGit       bool
	Version     string
	LicenseMode detect.LicenseMode

	GeneratedMode detect.GeneratedMode
	Files         []File
	Skipped       []Skip
	Warnings      []string
}

type Options struct {
	Start string

	WorkDir string

	Depth        int
	UseGitignore bool

	Include []string
	Exclude []string

	TestMode TestMode

	MaxFileSize int64

	MaxTotalSize int64

	MaxFiles int

	MaxLineLength int

	GeneratedMode detect.GeneratedMode

	Exts  []string
	Langs []string

	Vendor bool

	IgnoreFiles []string

	IncludeBinary bool

	LicenseMode detect.LicenseMode

	SkipFiles []string

	SkipDirs []string
	Resolver pathx.Resolver
	Warnf    func(format string, args ...any)
}

type scanner struct {
	opts      Options
	result    *Result
	resolver  pathx.Resolver
	matcher   *Matcher
	include   *PathSet
	exclude   *PathSet
	skipFiles map[string]bool
	skipDirs  []string
	loaded    map[string]bool
	exts      map[string]bool
	depth     int
	total     int64
}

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
		opts.TestMode = ExcludeTests
	}
	if opts.LicenseMode == "" {
		opts.LicenseMode = detect.LicenseKeep
	}
	if opts.GeneratedMode == "" {
		opts.GeneratedMode = detect.GeneratedLabel
	}

	base := opts.WorkDir
	baseKind := "working directory"
	inGit := false
	gitRoot := ""
	if root, ok, err := Find(opts.WorkDir); err != nil {
		return nil, fmt.Errorf("detect Git root: %w", err)
	} else if ok {
		base = root
		baseKind = "git"
		inGit = true
		gitRoot = root
	}

	include, err := ParsePaths(expandSpecs(opts.Include, r), base)
	if err != nil {
		return nil, err
	}
	exclude, err := ParsePaths(expandSpecs(opts.Exclude, r), base)
	if err != nil {
		return nil, err
	}

	s := &scanner{
		opts:      opts,
		resolver:  r,
		matcher:   NewMatcher(),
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
