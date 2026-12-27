package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/alecthomas/kong"
)

type CLI struct {
	Path string `arg:"" optional:"" help:"File or directory to scan. Defaults to the current working directory. When inside a Git repository, paths are reported relative to the repository root."`

	Output   string `short:"o" name:"output" group:"output" help:"Output file or directory. Defaults to slate.md in consolidated mode and slate-docs/ in files mode. Accepts a .md/.markdown/.mdx file, an existing directory, or a path without an extension (treated as a directory). Use '-' to write the consolidated document to stdout."`
	Mode     string `short:"m" name:"mode" enum:"consolidated,files" default:"consolidated" group:"output" help:"Output layout. consolidated: one document with the tree, contents, and all source files. files: one .md file per source file plus index.md."`
	Manifest string `short:"M" name:"manifest" group:"output" help:"Write a JSON manifest of scan options, totals, per-file metadata, and skipped files. Use '-' for stdout. Not written with --check or --dry-run."`

	Depth      int      `short:"d" name:"depth" default:"-1" group:"scanning" help:"Directory recursion depth. -1 (default) means unlimited; 0 scans only files in the starting directory; N descends up to N subdirectory levels."`
	Gitignore  bool     `short:"g" name:"gitignore" default:"true" negatable:"" group:"scanning" help:"Respect .gitignore files, nested .gitignore files, and .git/info/exclude. Use --no-gitignore to disable. .slateignore files are always respected."`
	IgnoreFile []string `short:"i" name:"ignore-file" group:"scanning" help:"Read an additional ignore file using .gitignore syntax. May be repeated; patterns are relative to that file's directory."`
	Include    []string `short:"I" name:"include" group:"scanning" help:"Path or glob to include even when ignored, relative to the reported root. Can also re-include a specific path inside a default-skipped vendor directory. May be repeated."`
	Exclude    []string `short:"x" name:"exclude" group:"scanning" help:"Path or glob to skip unconditionally, relative to the reported root. May be repeated."`
	Vendor     bool     `short:"V" name:"vendor" group:"scanning" help:"Include dependency and build directories that are skipped by default (node_modules, vendor, .venv, target, dist, build, ...)."`
	Tests      string   `short:"t" name:"tests" enum:"exclude,include,only" default:"exclude" group:"scanning" help:"Test files and directories: exclude skips them (default), include scans them normally, only scans only tests."`

	Ext           string `short:"e" name:"ext" group:"filtering" help:"Comma-separated extension whitelist, for example 'go,py,md'. When --ext or --lang is set, files must match at least one. Empty means all."`
	Lang          string `short:"l" name:"lang" group:"filtering" help:"Comma-separated language name or fence-ID whitelist, for example 'go,python,markdown'. When --ext or --lang is set, files must match at least one. Empty means all."`
	LicenseHeader string `short:"L" name:"license-header" enum:"keep,strip,collapse" default:"keep" group:"filtering" help:"Detected license headers: keep leaves them in place (default), strip removes them, collapse replaces them with a one-line SPDX notice in the original comment style."`
	Generated     string `short:"G" name:"generated" enum:"label,skip,include" default:"label" group:"filtering" help:"Detected generated/minified files: label includes them with a note (default), skip omits them, include renders them without a note."`
	MaxFileSize   string `short:"s" name:"max-file-size" default:"1MiB" group:"filtering" help:"Skip files larger than this size. Accepts B, KiB/KB, MiB/MB, GiB/GB (for example 512KiB, 1MiB, 10MB). 0 disables the limit."`
	MaxTotalSize  string `short:"S" name:"max-total-size" default:"0" group:"filtering" help:"Stop adding files once their combined source size would exceed this limit (for example 8MiB, 1MB). 0 disables the limit; omitted files are reported."`
	MaxFiles      int    `name:"max-files" default:"0" group:"filtering" help:"Stop adding files after this many files. 0 disables the limit."`
	MaxLineLength int    `short:"w" name:"max-line-length" default:"0" group:"filtering" help:"Truncate source lines longer than this many characters in the document. 0 keeps lines intact."`
	IncludeBinary bool   `short:"b" name:"include-binary" group:"filtering" help:"Include files that look binary (NUL bytes, invalid UTF-8, or many control characters) instead of skipping them."`

	Check         bool `short:"c" name:"check" group:"workflow" help:"Check whether the generated documentation is up to date. Writes nothing and exits non-zero when files are missing or stale."`
	DryRun        bool `short:"n" name:"dry-run" group:"workflow" help:"Print the files and totals that would be written without writing anything."`
	Force         bool `short:"f" name:"force" group:"workflow" help:"Allow overwriting a hand-written file or a scanned source file. Normally slate only overwrites files that look like slate output."`
	FailOnWarning bool `short:"W" name:"fail-on-warning" group:"workflow" help:"Exit non-zero if the scan produces any warning."`
	FailOnSecrets bool `name:"fail-on-secrets" group:"workflow" help:"Exit non-zero if an included file looks like it may contain credentials."`
	Quiet         bool `short:"q" name:"quiet" group:"workflow" help:"Suppress completion and up-to-date summaries, and the per-file list in --dry-run."`

	Version     kong.VersionFlag `short:"v" name:"version" group:"workflow" help:"Print version information and exit."`
	VersionText string           `kong:"-"`
}

func (c *CLI) Help() string {
	return `Examples:

    slate
    slate -o CODE.md
    slate -o - > CODE.md
    slate ../other-project --depth 2
    slate --mode=files -o docs
    slate --generated=skip --max-files 500
    slate --manifest docs.json
    slate --manifest - > docs.json

Output:

Consolidated mode (default) writes one Markdown file. Files mode writes
index.md plus one .md file per source file. Output is written atomically.
Previously generated slate documents and manifests are recognized and skipped
on later scans so they do not become part of the source.

Paths are relative to the Git repository root when the working directory is
inside a Git repository; otherwise they are relative to the working directory.
Generated paths use forward slashes.

Default skipped directories include node_modules, vendor, third_party,
bower_components, .venv, venv, __pycache__, target, dist, build, out, .next,
.nuxt, .terraform, Pods, and DerivedData. VCS directories are always skipped.

Exit status:

    0  success or up to date
    1  error, stale docs, or --fail-on-*
    2  invalid command-line usage`
}

func Execute(version string, args []string) int {
	cli := &CLI{VersionText: version}
	parser, err := kong.New(
		cli,
		kong.Name("slate"),
		kong.Description("Scan a codebase and generate Markdown documentation from its source files."),
		kong.UsageOnError(),
		kong.ConfigureHelp(kong.HelpOptions{Compact: true}),
		kong.Groups{
			"output":    "Output options:\nWhere and how documentation is written.",
			"scanning":  "Scanning options:\nWhich files and directories are visited.",
			"filtering": "Content options:\nWhich files are included and how much content is written.",
			"workflow":  "Automation and output control:",
		},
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
