package cli

import (
	"path/filepath"
	"strings"

	"github.com/tassok-wasi/slate/internal/pathx"
)

func resolveIgnoreFiles(specs []string, wd string, resolver pathx.Resolver) ([]string, error) {
	out := make([]string, 0, len(specs))
	for _, spec := range specs {
		expanded, err := resolver.Expand(spec)
		if err != nil {
			return nil, err
		}
		abs, err := absFrom(wd, expanded)
		if err != nil {
			return nil, err
		}
		out = append(out, abs)
	}
	return out, nil
}

func resolveManifest(raw, wd string, resolver pathx.Resolver) (string, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false, nil
	}
	if raw == "-" {
		return "", true, nil
	}
	expanded, err := resolver.Expand(raw)
	if err != nil {
		return "", false, err
	}
	abs, err := absFrom(wd, expanded)
	if err != nil {
		return "", false, err
	}
	return abs, false, nil
}

func absFrom(wd, p string) (string, error) {
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	return filepath.Abs(filepath.Join(wd, p))
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func splitList(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
