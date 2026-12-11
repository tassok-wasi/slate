// Package cli defines slate's command-line interface and output orchestration.
package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/alecthomas/kong"
)

// CLI is the kong command definition. Field comments become --help text.
type CLI struct {
	Path string `arg:"" optional:"" help:"File or directory to scan. Defaults to the current working directory."`

	Output string `short:"o" name:"output" help:"Output file or directory. Defaults to slate.md in consolidated mode and slate-docs/ in files mode. Use '-' to write the consolidated document to stdout."`
	Mode   string `short:"m" name:"mode" enum:"consolidated,files" default:"consolidated" help:"Output mode: consolidated (default: one document) or files (one .md file per source file plus an index)."`

	Depth int `short:"d" name:"depth" default:"-1" help:"Recursion depth. Negative means unlimited, 0 scans only the starting directory, and N descends up to N directory levels."`

	Gitignore  bool     `short:"g" name:"gitignore" default:"true" negatable:"" help:"Respect .gitignore files. Use --no-gitignore to disable ignore rules."`
	IgnoreFile []string `short:"i" name:"ignore-file" help:"Additional ignore file (gitignore syntax). May be repeated. Nested .slateignore files are always respected."`
	Include    []string `short:"I" name:"include" help:"Path or glob to include even when ignored, or an explicit path inside a default-skipped vendor/build directory. May be repeated. Paths are relative to the reported root."`
	Exclude    []string `short:"x" name:"exclude" help:"Path or glob to skip unconditionally. May be repeated. Paths are relative to the reported root."`
	Vendor     bool     `short:"V" name:"vendor" help:"Include vendored/dependency/build directories (node_modules, vendor, target, dist, build, ...) that are skipped by default."`

	Tests string `short:"t" name:"tests" enum:"exclude,include,only" default:"exclude" help:"Test handling: exclude (default), include, or only. Applies to both test files and test directories."`

	Ext  string `short:"e" name:"ext" help:"Comma-separated extension whitelist, for example 'go,py,md'. Files of these types are included. Empty means all."`
	Lang string `short:"l" name:"lang" help:"Comma-separated language whitelist, for example 'go,python,markdown'. Empty means all."`

	LicenseHeader string `short:"L" name:"license-header" enum:"keep,strip,collapse" default:"keep" help:"Detected license header handling: keep (default), strip, or collapse to a one-line SPDX notice."`
	Generated     string `short:"G" name:"generated" enum:"skip,label,include" default:"label" help:"Detected generated/minified files: label (default) includes and labels them, skip omits them, include renders them without a label."`

	MaxFileSize   string `short:"s" name:"max-file-size" default:"1MiB" help:"Maximum file size to scan (for example 512KiB, 1MiB, 10MB). 0 means no limit."`
	MaxTotalSize  string `short:"S" name:"max-total-size" default:"0" help:"Stop adding files once their combined source size exceeds this value (for example 8MiB). 0 means no limit."`
	MaxFiles      int    `name:"max-files" default:"0" help:"Stop adding files after this many files. 0 means no limit."`
	MaxLineLength int    `short:"w" name:"max-line-length" default:"0" help:"Truncate source lines longer than this many characters in the document. 0 keeps lines intact."`
	IncludeBinary bool   `short:"b" name:"include-binary" help:"Include files that look binary instead of skipping them."`

	Check         bool   `short:"c" name:"check" help:"Check whether the generated documentation is up to date. Writes nothing and exits non-zero when stale."`
	DryRun        bool   `short:"n" name:"dry-run" help:"Print the files and totals that would be written, without writing anything."`
	Manifest      string `short:"M" name:"manifest" help:"Write a JSON manifest of included and skipped files. Use '-' for stdout."`
	Force         bool   `short:"f" name:"force" help:"Allow overwriting a hand-written file or a scanned source file."`
	FailOnWarning bool   `short:"W" name:"fail-on-warning" help:"Exit non-zero when the scan produces any warning."`
	FailOnSecrets bool   `name:"fail-on-secrets" help:"Exit non-zero when an included file looks like it may contain credentials."`

	Quiet       bool             `short:"q" name:"quiet" help:"Suppress completion and up-to-date summaries, and the per-file list in --dry-run."`
	Version     kong.VersionFlag `short:"v" name:"version" help:"Print version information and exit."`
	VersionText string           `kong:"-"` // populated by Execute for manifests and headers
}

// Execute parses args, runs the command, and returns a process exit code.
func Execute(version string, args []string) int {
	cli := &CLI{VersionText: version}
	parser, err := kong.New(
		cli,
		kong.Name("slate"),
		kong.Description("Scan a codebase and generate Markdown documentation from its source files."),
		kong.UsageOnError(),
		kong.ConfigureHelp(kong.HelpOptions{Compact: true, WrapUpperBound: 100}),
		kong.Vars{"version": version},
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "slate: %v\n", err)
		return 1
	}
	if _, err := parser.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "slate: %v\n", err)
		return 2
	}
	if err := cli.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "slate: %v\n", err)
		var exit *ExitError
		if errors.As(err, &exit) {
			return exit.Code
		}
		return 1
	}
	return 0
}
