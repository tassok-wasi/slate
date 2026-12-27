package cli

import (
	"strings"

	"github.com/tassok-wasi/slate/internal/render"
	"github.com/tassok-wasi/slate/internal/scan"
)

func buildManifest(result *scan.Result, c *CLI, mode string, opts scan.Options) ([]byte, error) {
	if strings.TrimSpace(c.Manifest) == "" {
		return nil, nil
	}
	return render.Build(result, c.VersionText, mode, opts)
}
