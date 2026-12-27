# slate

`slate` scans a codebase and turns its source files into Markdown. It is meant
for the case where you want to hand a repository to a person or an LLM without
manually collecting the files you care about.

Point it at a directory and it walks the tree, skips the noisy parts (tests,
binaries, oversized files, vendored dependencies, and anything in `.gitignore`),
and writes `slate.md`. When you are inside a Git repository, paths are reported
relative to the Git root, so the output stays the same whether you run `slate`
from the repo root or from a nested directory.

## Install

You need Go 1.27 or newer.

```sh
make build       # release binaries in build/
make host        # just the current platform
make install     # go install
```

You can also build it directly:

```sh
go build -o slate ./cmd/slate
```

The build version is taken from `git describe` when available, so building from
a tagged commit embeds that tag. Override it with `make build VERSION=1.2.3` if
needed.

## Usage

```text
slate [<path>] [flags]
```

A few common invocations:

```sh
slate                              # scan "." and write ./slate.md
slate -o CODE.md                   # write to a different file
slate -o - > CODE.md               # write the document to stdout
slate ../other-project --depth 2   # scan another tree, two levels deep
slate --mode=files -o docs         # one Markdown file per source file
slate --manifest docs.json         # also write a JSON manifest
slate --check                      # fail if the generated output is stale
```

The default consolidated mode produces one document with a repository tree, a
contents list, and each source file in a fenced code block. Files mode writes an
`index.md` plus one `.md` file per source file. Output is written atomically and
`slate` will not overwrite a hand-written file or a source file unless `--force`
is set.

Useful options include `--tests`, `--ext`, `--lang`, `--license-header`,
`--generated`, `--max-total-size`, `--max-files`, and `--include-binary`. Use
`--include` or `--exclude` for one-off path overrides, and `--manifest` or
`--check` in scripts and CI.

## Documentation

Run `slate --help`. It lists every flag grouped by purpose, with accepted values,
defaults, examples, path behavior, and exit codes. The idea is to keep the
documentation next to the command so it stays up to date with the code.

## Contributing

Before opening a pull request, run:

```sh
make fmt
make test
make vet
```
