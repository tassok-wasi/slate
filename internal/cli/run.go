package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tassok-wasi/slate/internal/detect"
	"github.com/tassok-wasi/slate/internal/pathx"
	"github.com/tassok-wasi/slate/internal/render"
	"github.com/tassok-wasi/slate/internal/scan"
)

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

	scanOpts := cfg.scannerOptions(c, wd, resolver)
	result, err := scan.Run(scanOpts)
	if err != nil {
		return err
	}
	result.Version = c.VersionText

	if err := c.checkFailureModes(result); err != nil {
		return err
	}

	manifestData, err := buildManifest(result, c, cfg.mode, scanOpts)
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
	testMode       scan.TestMode
	licenseMode    detect.LicenseMode
	generatedMode  detect.GeneratedMode
	exts           []string
	langs          []string
}

func (c *CLI) resolveRun(wd string, resolver pathx.Resolver) (*runConfig, error) {
	cfg := &runConfig{mode: strings.ToLower(defaultString(c.Mode, "consolidated"))}

	var err error
	if cfg.maxSize, err = detect.ParseSize(defaultString(c.MaxFileSize, "1MiB")); err != nil {
		return nil, usageError("invalid --max-file-size: %v", err)
	}
	if cfg.maxTotal, err = detect.ParseSize(defaultString(c.MaxTotalSize, "0")); err != nil {
		return nil, usageError("invalid --max-total-size: %v", err)
	}
	var ok bool
	if cfg.testMode, ok = scan.ParseTestMode(defaultString(c.Tests, "exclude")); !ok {
		return nil, usageError("invalid --tests value %q", c.Tests)
	}
	if cfg.licenseMode, ok = detect.ParseLicenseMode(defaultString(c.LicenseHeader, "keep")); !ok {
		return nil, usageError("invalid --license-header value %q", c.LicenseHeader)
	}
	if cfg.generatedMode, ok = detect.ParseGeneratedMode(defaultString(c.Generated, "label")); !ok {
		return nil, usageError("invalid --generated value %q", c.Generated)
	}

	cfg.exts = splitList(c.Ext)
	cfg.langs = splitList(c.Lang)
	for _, value := range cfg.langs {
		if !detect.KnownLanguage(value) {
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
		if _, statErr := os.Stat(cfg.startAbs); statErr == nil && pathx.Within(cfg.startAbs, outputDir) {
			return usageError("per-file output directory %q would contain the scan path; choose a directory outside it", outputDir)
		}
		cfg.skipDirs = append(cfg.skipDirs, outputDir)
	default:
		return fmt.Errorf("invalid output mode %q", c.Mode)
	}
	return nil
}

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
	if cfg.mode == "files" && !manifestStdout && manifestPath != "" && pathx.Within(manifestPath, cfg.outputDir) {
		return usageError("--manifest path %q must be outside the per-file output directory", manifestPath)
	}
	if !manifestStdout && manifestPath != "" {
		if cfg.mode == "consolidated" && !cfg.toStdout && pathx.SamePath(manifestPath, cfg.outputAbs) {
			return usageError("--manifest path %q collides with the output document", manifestPath)
		}

		cfg.skipFiles = append(cfg.skipFiles, manifestPath)
	}
	return nil
}

func (cfg *runConfig) scannerOptions(c *CLI, wd string, resolver pathx.Resolver) scan.Options {
	return scan.Options{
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

func (c *CLI) checkFailureModes(result *scan.Result) error {
	if c.FailOnWarning && len(result.Warnings) > 0 {
		return fmt.Errorf("%d warning(s); failing because --fail-on-warning was set", len(result.Warnings))
	}
	if c.FailOnSecrets && result.SecretRiskFiles() > 0 {
		return fmt.Errorf("%d file(s) look like they may contain credentials; failing because --fail-on-secrets was set", result.SecretRiskFiles())
	}
	return nil
}

func (c *CLI) checkDocumentation(result *scan.Result, cfg *runConfig) error {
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

func (c *CLI) writeConsolidated(result *scan.Result, cfg *runConfig, manifestData []byte) error {
	document := render.Render(result)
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
			len(result.Files), detect.FormatSize(result.TotalSize()), result.EstimatedTokens(), cfg.outputAbs)
	}
	return nil
}

func (c *CLI) writeFiles(result *scan.Result, cfg *runConfig, manifestData []byte) error {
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
			len(result.Files), detect.FormatSize(result.TotalSize()), result.EstimatedTokens(), indexPath)
	}
	return nil
}
