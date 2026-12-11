package cli

import (
	"strings"

	"github.com/tassok-wasi/slate/internal/manifest"
	"github.com/tassok-wasi/slate/internal/scanner"
)

func buildManifest(result *scanner.Result, c *CLI, mode string, maxSize, maxTotal int64, exts, langs, ignoreFiles []string) ([]byte, error) {
	if strings.TrimSpace(c.Manifest) == "" {
		return nil, nil
	}
	opts := manifest.Options{
		Mode:          mode,
		Depth:         c.Depth,
		Tests:         defaultString(c.Tests, "exclude"),
		LicenseHeader: defaultString(c.LicenseHeader, "keep"),
		Gitignore:     c.Gitignore,
		Vendor:        c.Vendor,
		Include:       c.Include,
		Exclude:       c.Exclude,
		IgnoreFiles:   ignoreFiles,
		Exts:          exts,
		Langs:         langs,
		Generated:     defaultString(c.Generated, "label"),
		IncludeBinary: c.IncludeBinary,
		MaxFileSize:   maxSize,
		MaxTotalSize:  maxTotal,
		MaxFiles:      c.MaxFiles,
		MaxLineLength: c.MaxLineLength,
	}
	return manifest.Build(result, c.VersionText, opts)
}
