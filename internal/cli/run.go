package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tassok-wasi/slate/internal/binary"
	"github.com/tassok-wasi/slate/internal/filter"
	"github.com/tassok-wasi/slate/internal/generated"
	"github.com/tassok-wasi/slate/internal/lang"
	"github.com/tassok-wasi/slate/internal/license"
	"github.com/tassok-wasi/slate/internal/markdown"
	"github.com/tassok-wasi/slate/internal/pathx"
	"github.com/tassok-wasi/slate/internal/scanner"
)

// Run executes the parsed CLI.
func (c *CLI) Run() error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	resolver := pathx.New()

	cfg, err := c.resolveRun(wd, resolver)
	if err != nil {
		return err
	}

	result, err := scanner.Run(cfg.scannerOptions(c, wd, resolver))
	if err != nil {
		return err
	}
	result.Version = c.VersionText

	if err := c.checkFailureModes(result); err != nil {
		return err
	}

	manifestData, err := buildManifest(result, c, cfg.mode, cfg.maxSize, cfg.maxTotal, cfg.exts, cfg.langs, cfg.ignoreFiles)
	if err != nil {
		return err
	}

	if c.DryRun {
		printDryRun(result, cfg.mode, cfg.outputAbs, cfg.outputDir, c.Quiet)
		return nil
	}
	if c.Check {
		return c.checkDocumentation(result, cfg)
	}
	if cfg.mode == "consolidated" {
		return c.writeConsolidated(result, cfg, manifestData)
	}
	return c.writeFiles(result, cfg, manifestData)
}

// runConfig holds the resolved inputs for a single Run invocation.
type runConfig struct {
	mode           string
	startAbs       string
	outputAbs      string
	outputDir      string
	toStdout       bool
	skipFiles      []string
	skipDirs       []string
	ignoreFiles    []string
	manifestPath   string
	manifestStdout bool
	maxSize        int64
	maxTotal       int64
	testMode       filter.TestMode
	licenseMode    license.Mode
	generatedMode  generated.Mode
	exts           []string
	langs          []string
}

// resolveRun validates flags and resolves every path Run needs before scanning.
func (c *CLI) resolveRun(wd string, resolver pathx.Resolver) (*runConfig, error) {
	cfg := &runConfig{mode: strings.ToLower(defaultString(c.Mode, "consolidated"))}

	var err error
	if cfg.maxSize, err = binary.ParseSize(defaultString(c.MaxFileSize, "1MiB")); err != nil {
		return nil, usageError("invalid --max-file-size: %v", err)
	}
	if cfg.maxTotal, err = binary.ParseSize(defaultString(c.MaxTotalSize, "0")); err != nil {
		return nil, usageError("invalid --max-total-size: %v", err)
	}
	var ok bool
	if cfg.testMode, ok = filter.ParseTestMode(defaultString(c.Tests, "exclude")); !ok {
		return nil, usageError("invalid --tests value %q", c.Tests)
	}
	if cfg.licenseMode, ok = license.ParseMode(defaultString(c.LicenseHeader, "keep")); !ok {
		return nil, usageError("invalid --license-header value %q", c.LicenseHeader)
	}
	if cfg.generatedMode, ok = generated.ParseMode(defaultString(c.Generated, "label")); !ok {
		return nil, usageError("invalid --generated value %q", c.Generated)
	}

	cfg.exts = splitList(c.Ext)
	cfg.langs = splitList(c.Lang)
	for _, value := range cfg.langs {
		if !lang.Known(value) {
			return nil, usageError("unknown language %q in --lang (use a language name or fence id such as go, python, markdown)", value)
		}
	}
	if c.Check && c.DryRun {
		return nil, usageError("--check and --dry-run cannot be combined")
	}

	start := c.Path
	if start == "" {
		start = "."
	}
	if cfg.startAbs, err = resolver.Abs(start); err != nil {
		return nil, fmt.Errorf("resolve scan path: %w", err)
	}

	if err := c.resolveOutput(cfg, wd); err != nil {
		return nil, err
	}
	if err := c.resolvePaths(cfg, wd, resolver); err != nil {
		return nil, err
	}
	return cfg, nil
}

// resolveOutput resolves the document destination for the selected mode.
func (c *CLI) resolveOutput(cfg *runConfig, wd string) error {
	switch cfg.mode {
	case "consolidated":
		_, outputAbs, toStdout, err := resolveConsolidatedOutput(c.Output, wd)
		if err != nil {
			return err
		}
		cfg.outputAbs, cfg.toStdout = outputAbs, toStdout
		if c.Check && toStdout {
			return usageError("--check requires a file output, not stdout")
		}
		if !toStdout {
			cfg.skipFiles = append(cfg.skipFiles, outputAbs)
		}
	case "files":
		outputDir, err := resolveFilesOutput(c.Output, wd)
		if err != nil {
			return err
		}
		cfg.outputDir = outputDir
		if _, statErr := os.Stat(cfg.startAbs); statErr == nil && within(cfg.startAbs, outputDir) {
			return usageError("per-file output directory %q would contain the scan path; choose a directory outside it", outputDir)
		}
		cfg.skipDirs = append(cfg.skipDirs, outputDir)
	default:
		return fmt.Errorf("invalid output mode %q", c.Mode)
	}
	return nil
}

// resolvePaths resolves ignore and manifest paths and checks for collisions.
func (c *CLI) resolvePaths(cfg *runConfig, wd string, resolver pathx.Resolver) error {
	ignoreFiles, err := resolveIgnoreFiles(c.IgnoreFile, wd, resolver)
	if err != nil {
		return err
	}
	cfg.ignoreFiles = ignoreFiles

	manifestPath, manifestStdout, err := resolveManifest(c.Manifest, wd, resolver)
	if err != nil {
		return err
	}
	cfg.manifestPath, cfg.manifestStdout = manifestPath, manifestStdout

	if manifestStdout && cfg.toStdout {
		return usageError("--manifest=- and --output=- cannot both write to stdout")
	}
	if cfg.mode == "files" && !manifestStdout && manifestPath != "" && within(manifestPath, cfg.outputDir) {
		return usageError("--manifest path %q must be outside the per-file output directory", manifestPath)
	}
	if !manifestStdout && manifestPath != "" {
		if cfg.mode == "consolidated" && !cfg.toStdout && samePath(manifestPath, cfg.outputAbs) {
			return usageError("--manifest path %q collides with the output document", manifestPath)
		}
		// A manifest written on a previous run must not appear as source on
		// the next run, or --check would immediately report stale output.
		cfg.skipFiles = append(cfg.skipFiles, manifestPath)
	}
	return nil
}

// scannerOptions projects the resolved config onto the scanner's inputs.
func (cfg *runConfig) scannerOptions(c *CLI, wd string, resolver pathx.Resolver) scanner.Options {
	return scanner.Options{
		Start:         cfg.startAbs,
		WorkDir:       wd,
		Depth:         c.Depth,
		UseGitignore:  c.Gitignore,
		Include:       c.Include,
		Exclude:       c.Exclude,
		TestMode:      cfg.testMode,
		MaxFileSize:   cfg.maxSize,
		MaxTotalSize:  cfg.maxTotal,
		MaxFiles:      c.MaxFiles,
		MaxLineLength: c.MaxLineLength,
		GeneratedMode: cfg.generatedMode,
		Exts:          cfg.exts,
		Langs:         cfg.langs,
		Vendor:        c.Vendor,
		IgnoreFiles:   cfg.ignoreFiles,
		IncludeBinary: c.IncludeBinary,
		LicenseMode:   cfg.licenseMode,
		SkipFiles:     cfg.skipFiles,
		SkipDirs:      cfg.skipDirs,
		Resolver:      resolver,
		Warnf: func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "slate: warning: "+format+"\n", args...)
		},
	}
}

// checkFailureModes applies the opt-in non-zero exits.
func (c *CLI) checkFailureModes(result *scanner.Result) error {
	if c.FailOnWarning && len(result.Warnings) > 0 {
		return fmt.Errorf("%d warning(s); failing because --fail-on-warning was set", len(result.Warnings))
	}
	if c.FailOnSecrets && result.SecretRiskFiles() > 0 {
		return fmt.Errorf("%d file(s) look like they may contain credentials; failing because --fail-on-secrets was set", result.SecretRiskFiles())
	}
	return nil
}

// checkDocumentation reports drift without writing anything.
func (c *CLI) checkDocumentation(result *scanner.Result, cfg *runConfig) error {
	var err error
	if cfg.mode == "consolidated" {
		err = checkConsolidated(result, cfg.outputAbs)
	} else {
		err = checkFiles(result, cfg.outputDir)
	}
	if err != nil {
		return err
	}
	if !c.Quiet {
		fmt.Fprintln(os.Stdout, "slate: documentation is up to date")
	}
	return nil
}

// writeConsolidated writes the single-document mode and its manifest.
func (c *CLI) writeConsolidated(result *scanner.Result, cfg *runConfig, manifestData []byte) error {
	document := markdown.Render(result)
	if cfg.toStdout {
		if _, err := fmt.Fprint(os.Stdout, document); err != nil {
			return err
		}
	} else {
		if err := ensureNotSource(result, cfg.outputAbs, c.Force); err != nil {
			return err
		}
		if err := ensureSafeOverwrite(cfg.outputAbs, c.Force); err != nil {
			return err
		}
		if err := writeFile(cfg.outputAbs, document); err != nil {
			return err
		}
	}
	if err := writeManifest(cfg.manifestPath, cfg.manifestStdout, manifestData); err != nil {
		return err
	}
	if !c.Quiet && !cfg.toStdout {
		fmt.Fprintf(summaryWriter(cfg.manifestStdout), "slate: wrote %d source files (%s, ~%d tokens) to %s\n",
			len(result.Files), binary.FormatSize(result.TotalSize()), result.EstimatedTokens(), cfg.outputAbs)
	}
	return nil
}

// writeFiles writes the per-file mode and its manifest.
func (c *CLI) writeFiles(result *scanner.Result, cfg *runConfig, manifestData []byte) error {
	docs, _, err := renderFileDocs(result, cfg.outputDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.outputDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %q: %w", cfg.outputDir, err)
	}
	paths := make([]string, 0, len(docs))
	for target := range docs {
		paths = append(paths, target)
	}
	sort.Strings(paths)
	for _, target := range paths {
		if err := ensureNotSource(result, target, c.Force); err != nil {
			return err
		}
		if err := ensureSafeOverwrite(target, c.Force); err != nil {
			return err
		}
		if err := writeFile(target, docs[target]); err != nil {
			return err
		}
	}
	indexPath := filepath.Join(cfg.outputDir, "index.md")
	if err := writeManifest(cfg.manifestPath, cfg.manifestStdout, manifestData); err != nil {
		return err
	}
	if !c.Quiet {
		fmt.Fprintf(summaryWriter(cfg.manifestStdout), "slate: wrote %d source files (%s, ~%d tokens) to %s\n",
			len(result.Files), binary.FormatSize(result.TotalSize()), result.EstimatedTokens(), indexPath)
	}
	return nil
}
