# slate

`slate` is a cross-platform Go CLI that scans a codebase and generates Markdown
documentation from its source files. It uses
[kong](https://github.com/alecthomas/kong) for argument parsing, respects
`.gitignore`, skips tests/binaries/oversized files by default, detects license
headers, and reports every file relative to the Git repository root when
possible.

## Features

- Consolidated `slate.md` output by default, with an optional per-file mode.
- Recursive scanning with a configurable depth (unlimited by default).
- Git-root-relative paths, even when invoked from a nested subdirectory;
  working-directory-relative paths outside Git.
- Repository tree and a small location tree for every file.
- Language detection for a wide range of file extensions, mapped to Markdown
  fence identifiers.
- C/C++ ordering: matching headers (`.h`, `.hpp`, `.hh`, `.hxx`) are emitted
  immediately before their implementations (`.c`, `.cpp`, `.cc`, `.cxx`).
- License header detection (Apache, MIT, GPL family, BSD, ISC, MPL, Unlicense,
  CC0, EPL, zlib, Boost, Artistic, SPDX identifiers, and more) with `keep`,
  `strip`, and `collapse` modes.
- Binary and file-size guardrails: binary files and files over 1 MiB are
  skipped by default.
- Context budgets: cap total source size, file count, and line width, with
  deterministic omission reporting and an approximate token count.
- Generated/minified file detection with `label`, `skip`, and `include` modes.
- `.gitignore` support including nested files, negation, anchors, `**`, and
  directory-only patterns, plus explicit include overrides and `.slateignore`
  files.
- Dependency/build directory defaults (`node_modules`, `vendor`, `target`,
  `dist`, ...) that can be re-enabled with `--vendor`.
- Secret-risk warnings for credential-like files and content, with optional
  `--fail-on-secrets`.
- `--check` (docs-as-code drift detection), `--dry-run`, and a JSON manifest
  for pipelines.
- Test-file and test-directory filtering.
- Cross-platform path handling with `~`, `$HOME`, `${HOME}`, and Windows
  `%VAR%` expansion.

## Requirements

- Go 1.27 or newer.

## Build and install

```sh
# Build all release binaries into build/
make build

# Or use the default target (same as `make all` and `make build`)
make

# Build only the current host platform
make host

# Install the binary into GOBIN
make install

# Or build directly
go build -o slate ./cmd/slate
```

Binaries are written to `build/`:

```text
build/slate-linux-amd64
build/slate-linux-arm64
build/slate-windows-amd64.exe
build/slate-windows-arm64.exe
build/slate-darwin-amd64
build/slate-darwin-arm64
```

### Makefile targets

| Target | Description |
| --- | --- |
| `make` / `make all` / `make default` | Build all six release binaries. |
| `make build` | Alias for `make all`. |
| `make linux` | Build Linux `amd64` and `arm64`. |
| `make windows` | Build Windows `amd64` and `arm64` (`.exe`). |
| `make darwin` | Build macOS `amd64` and `arm64`. |
| `make host` | Build only the host platform. |
| `make test` | Run all unit tests. |
| `make vet` | Run `go vet`. |
| `make fmt` | Format the Go tree with `gofmt`. |
| `make install` | Install via `go install`. |
| `make clean` | Remove `build/`. |
| `make help` | List all available targets. |

Pass a version to embed with `make all VERSION=1.2.3`; `slate --version`
prints it.

## Usage

```text
slate [<path>] [flags]
```

With no arguments, `slate` scans the current working directory and writes
`slate.md` there.

```sh
slate                         # scan "." and write ./slate.md
slate -o CODE.md              # custom output file
slate -o docs                 # writes docs/slate.md
slate ../other-project        # scan a different tree
slate -o -                    # print the consolidated document to stdout
```

### Output modes

**Consolidated** (default) writes one document containing the repository tree,
a contents list, and every source file in a fenced code block.

```sh
slate --mode=consolidated -o CODE.md
```

`--output` may be a `.md`/`.markdown`/`.mdx` file, an existing directory, or a
path without an extension (treated as a directory). `-o -` writes to stdout.

**Per-file** writes an `index.md` and one `.md` file per source file, mirroring
the reported hierarchy:

```sh
slate --mode=files -o api-docs
# api-docs/index.md
# api-docs/src/main.go.md
# api-docs/src/pkg/service.go.md
```

The output directory is excluded from the scan. It must not be the scan root or
an ancestor of it.

## CLI flags

| Flag | Default | Description |
| --- | --- | --- |
| `-o, --output` | `slate.md` (consolidated), `slate-docs/` (files) | Output file or directory. Use `-` for stdout in consolidated mode. |
| `-m, --mode` | `consolidated` | `consolidated` or `files`. |
| `-d, --depth` | `-1` | Recursion depth. Negative means unlimited, `0` scans only the starting directory, `N` descends up to `N` subdirectory levels. |
| `-g, --[no-]gitignore` | `true` | Respect `.gitignore`; use `--no-gitignore` to disable ignore rules. `.slateignore` files are always respected. |
| `-i, --ignore-file` | none | Additional ignore file using gitignore syntax. Repeatable. Patterns are relative to the file's directory. |
| `-I, --include` | none | Path or glob to include even if ignored, or an explicit path inside a default-skipped vendor/build tree. Repeatable; paths are relative to the reported root. |
| `-x, --exclude` | none | Path or glob to skip unconditionally. Repeatable; same relative-path rules as `--include`. |
| `-V, --vendor` | `false` | Include dependency/build directories such as `node_modules`, `vendor`, `.venv`, `target`, `dist`, and `build`. |
| `-t, --tests` | `exclude` | `exclude`, `include`, or `only` test files and test directories. |
| `-e, --ext` | none | Comma-separated extension whitelist, for example `go,py,md`. |
| `-l, --lang` | none | Comma-separated language whitelist, for example `go,python,markdown`. |
| `-L, --license-header` | `keep` | `keep`, `strip`, or `collapse` a detected license header. |
| `-G, --generated` | `label` | `label` includes detected generated/minified files with a note, `skip` omits them, `include` renders them without a note. |
| `-s, --max-file-size` | `1MiB` | Maximum file size (`512KiB`, `10MB`, etc.). `0` means unlimited. |
| `-S, --max-total-size` | `0` | Stop adding files once their combined source size exceeds this value (`8MiB`, `1MB`, etc.). `0` means unlimited. |
| `--max-files` | `0` | Stop adding files after this many files. `0` means unlimited. |
| `-w, --max-line-length` | `0` | Truncate source lines longer than this many characters in the document. `0` keeps lines intact. |
| `-b, --include-binary` | `false` | Include binary-looking files instead of skipping them. |
| `-M, --manifest` | none | Write a JSON manifest of included/skipped files. Use `-` for stdout. |
| `-c, --check` | `false` | Compare generated documentation with the existing output; write nothing and exit non-zero when stale. |
| `-n, --dry-run` | `false` | Print selected files and totals without writing. |
| `-f, --force` | `false` | Allow overwriting a hand-written file or a scanned source file. |
| `-W, --fail-on-warning` | `false` | Exit non-zero if the scan produced any warning. |
| `--fail-on-secrets` | `false` | Exit non-zero if an included file looks like it may contain credentials. |
| `-q, --quiet` | `false` | Suppress completion and up-to-date summaries, and the per-file list in `--dry-run`. |
| `-v, --version` | | Print the version and exit. |
| `-h, --help` | | Show help. |

### Depth semantics

The starting directory is level `0`.

- `--depth=-1` (default) or any negative value: unlimited recursion.
- `--depth=0`: only files directly inside the starting directory; no
  subdirectories are entered.
- `--depth=1`: the starting directory plus level-1 subdirectories.
- `--depth=N`: up to `N` levels of subdirectories below the starting
  directory.

### Path reporting

Paths are always relative to the **Git repository root** when the invocation
working directory is inside a Git repository, even if `slate` was launched from
a deeply nested subdirectory. Outside Git, paths are relative to the invocation
working directory. Generated Markdown uses `/` separators for portability.

Each file section contains both its full path and a mini-tree showing its
location:

```text
src/
└── pkg/
    └── service.go
```

### Ignore rules and include overrides

`.gitignore` files are respected by default, including nested files and rules
loaded from repository ancestors of a nested working directory. `.slateignore`
files use the same syntax and are always respected (even with
`--no-gitignore`). Additional ignore files can be supplied explicitly:

```sh
slate --ignore-file .slateignore
slate --ignore-file config/slate.ignore
```

`.git/info/exclude` is also honored when Git is present. `--include` overrides
ignore rules for a specific file or directory:

```sh
slate --include vendor/
slate --include 'generated/**'
slate --include src/generated/client.pb.go
```

`--include` overrides `.gitignore`/`.slateignore` rules. It does not override the
test filter, binary guardrail, or size limit; use `--tests=include`,
`--include-binary`, or `--max-file-size` for those. A specific `--include`
path can opt a file or directory back into a default-skipped vendor/build
tree; broad basename globs cannot. Use `--vendor` to include all such
directories.

Like Git, a directory that is ignored is not descended into even if a child is
negated; unignore the parent, or select the child with `--include`.

### Default skipped directories

Dependency and build directories are skipped by default so that a scan of a
real project does not drown in third-party code. The list includes
`node_modules`, `vendor`, `third_party`, `bower_components`, `.venv`, `venv`,
`__pycache__`, `.mypy_cache`, `.pytest_cache`, `.tox`, `target`, `dist`,
`build`, `out`, `.next`, `.nuxt`, `.terraform`, `Pods`, and `DerivedData`.
Pass `--vendor` to include them, or name a specific file or directory with
`--include`. VCS metadata (`.git`, `.hg`, `.svn`, `.jj`) is always skipped.

### Language and extension whitelists

`--ext` and `--lang` restrict the scan. They form a union: a file is included
when its extension matches any `--ext` value or its language matches any
`--lang` value.

```sh
slate --ext go,mod,sum
slate --lang go,python
slate --lang go --ext md        # Go files plus Markdown files
```

### Generated and minified files

Generated files are detected from conventional markers (`Code generated ...
DO NOT EDIT`, `@generated`, `<auto-generated>`) near the top of a file, and
minified files from an extreme line-length profile.

- `--generated=label` (default) includes them and records the detection in the
  file metadata.
- `--generated=skip` omits them and reports the count in the summary.
- `--generated=include` includes them without a metadata note.

```sh
slate --generated=skip          # recommended when building AI context
```

`--max-line-length N` truncates longer lines with a visible marker, which is
useful for accidentally committed bundles.

### Context budgets

For uploads and LLM context windows, cap the document deterministically:

```sh
slate --max-total-size 8MiB --max-files 500
slate --max-total-size 2000000 --max-line-length 500 --generated=skip
```

Files are admitted in normal scan order until the next file would exceed the
budget; remaining files are reported as `budget limit` in the summary and in
an `Omitted` section (the first 20 paths, with the full list in the manifest).
The header and manifest include an estimated token count (roughly `bytes / 4`,
labelled as an estimate). Budgets apply to source bytes, not Markdown
formatting overhead.

### Secret-risk warnings

Because generated documents are often shared or uploaded, `slate` warns about
included files with credential-like names (`.env`, `credentials*`, `secrets*`,
`*.tfvars`, ...) and content patterns such as private-key blocks and common
token prefixes.

```sh
slate --fail-on-secrets
```

Warnings go to stderr and appear as a count in the document header. Files are
not modified or redacted; review the output before sharing it.

### JSON manifest

`--manifest` writes a machine-readable snapshot for pipelines, chunking, or
incremental builds:

```sh
slate --manifest docs.json
slate --manifest -             # JSON on stdout
```

The manifest contains the tool version, path base, scan options, totals,
per-file language/size/line count/SHA-256/license/generated/secret metadata,
and every file skipped with its reason. It is not written during `--check` or
`--dry-run`.

### Check mode and exit codes

`--check` renders the document in memory and compares it with the existing
output without writing. This makes documentation drift a CI failure:

```sh
slate --check
slate --mode=files -o api-docs --check
```

In per-file mode, missing or differing documents and stale slate-generated
`.md` files are reported. `--dry-run` lists what would be selected and written
instead. Use the same flags for generation and checking (including `--manifest`,
`--ext`, `--lang`, and budget flags); the current output and manifest paths are
excluded from the scan so a rerun does not document its own artifacts.

Exit codes:

- `0`: success, or documentation is up to date.
- `1`: runtime error, scan failure, stale documentation, or a `--fail-on-*`
  condition.
- `2`: command-line parsing error.

### Safe output

Output files are written atomically (temporary file in the target directory,
then rename), so an interrupted run does not truncate existing documentation.
`slate` refuses to overwrite an existing file unless it already looks like
slate-generated documentation, and refuses to overwrite a scanned source file.
Previously generated slate documents and manifests are recognized and skipped
on later runs (unless explicitly named with `--include`), so the scan does not
recurse into old output. Use `--force` only when you deliberately want to
replace a hand-written or source file.

### Test filtering

Test filtering is controlled by `--tests`:

- `exclude` (default): skips common test files (`*_test.go`, `*.test.ts`,
  `*.spec.js`, `test_*.py`, `*_test.rb`, `*Test.java`, and similar) and test
  directories (`test`, `tests`, `testdata`, `__tests__`, `spec`, and similar).
- `include`: scans tests like any other source.
- `only`: scans only files recognized as tests, including files inside test
  directories.

```sh
slate --tests=include
slate --tests=only --depth 2
```

### License headers

Detected headers are labelled above the code block and kept intact by default.
`--license-header=strip` removes the header; `--license-header=collapse`
replaces it with a one-line `SPDX-License-Identifier` notice using the original
comment style.

```sh
slate --license-header=strip
```

Detection is limited to a leading comment block (up to 100 lines), so license
names mentioned later in code are ignored. SPDX identifiers are honored when
present.

### Binary and size guardrails

Files containing NUL bytes, invalid UTF-8, or a high ratio of control
characters are treated as binary and skipped. Files larger than
`--max-file-size` (default `1MiB`) are also skipped. Both guardrails are
reported in the document summary.

```sh
slate --max-file-size 512KiB
slate --max-file-size 0          # no size limit
slate --include-binary
```

### C and C++ ordering

Within each directory, matching C/C++ headers are placed immediately before
their implementation files. Unpaired files retain a deterministic
lexicographic order after the paired groups.

```text
pkg/foo.h
pkg/foo.c
pkg/bar.hpp
pkg/bar.cpp
```

## Language support

Extensions are matched case-insensitively. The mapping covers, among others:
Go, Rust, C, C++, C#, Objective-C/C++, Java, Kotlin, Scala, Swift, Dart,
Python, Ruby, PHP, Perl, Lua, R, Julia, JavaScript/TypeScript/JSX/TSX, Vue,
Svelte, Astro, HTML/CSS/SCSS/Sass/Less, SQL, GraphQL, Protobuf, Thrift,
Solidity, Terraform/HCL, YAML, TOML, JSON/JSON5/JSONC, XML, Markdown,
reStructuredText, AsciiDoc, LaTeX, shell/PowerShell/Batch, Assembly, Fortran,
COBOL, Ada, Pascal, Haskell, Erlang, Elixir, Clojure, Lisp, Scheme, Racket,
OCaml, Reason, Elm, Nim, Zig, Verilog/SystemVerilog/VHDL, CMake, Make, Docker,
and Meson. Files with unrecognized extensions are skipped.

## Project layout

```text
cmd/slate/            CLI entrypoint
internal/cli/         kong command definition, output planning, atomic writes
internal/scanner/     traversal, filtering, ordering, reading, budgets
internal/gitroot/     Git root discovery (.git directory or worktree file)
internal/ignore/      .gitignore engine and include/exclude path sets
internal/pathx/       path abstraction, home/env expansion, POSIX/Windows helpers
internal/lang/        extension and filename to language mapping
internal/ccsort/      C/C++ header-before-implementation ordering
internal/license/     license header detection and transformation
internal/filter/      test file/directory filtering
internal/binary/      binary detection and size parsing/formatting
internal/generated/   generated/minified file detection
internal/secret/      credential-like name and content warnings
internal/manifest/    JSON manifest rendering
internal/markdown/    Markdown rendering
```

## Development

```sh
make test
make vet
```

Tests cover home/environment expansion, POSIX and Windows path semantics,
Git vs. non-Git relative paths, nested `.gitignore` rules, `.slateignore` and
explicit ignore files, include overrides, vendor defaults, test filtering modes,
every depth convention, C/C++ ordering, binary/oversized guardrails, context
budgets, language/extension whitelists, generated/minified detection, license
recognition and transformation, secret warnings, manifests, Markdown rendering,
atomic output, check mode, and CLI output planning.

Symlinks and special files are not followed. The configured output file (or
per-file output directory) and the `--manifest` path are excluded from the
scan, so rerunning `slate` does not document its own generated artifacts.
Output files are written atomically.
