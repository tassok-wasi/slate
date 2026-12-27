package render

import (
	"encoding/json"

	"github.com/tassok-wasi/slate/internal/scan"
)

type ManifestOptions struct {
	Mode          string   `json:"mode"`
	Depth         int      `json:"depth"`
	Tests         string   `json:"tests"`
	LicenseHeader string   `json:"license_header"`
	Gitignore     bool     `json:"gitignore"`
	Vendor        bool     `json:"vendor"`
	Include       []string `json:"include,omitempty"`
	Exclude       []string `json:"exclude,omitempty"`
	IgnoreFiles   []string `json:"ignore_files,omitempty"`
	Exts          []string `json:"exts,omitempty"`
	Langs         []string `json:"langs,omitempty"`
	Generated     string   `json:"generated"`
	IncludeBinary bool     `json:"include_binary"`
	MaxFileSize   int64    `json:"max_file_size_bytes"`
	MaxTotalSize  int64    `json:"max_total_size_bytes"`
	MaxFiles      int      `json:"max_files"`
	MaxLineLength int      `json:"max_line_length"`
}

type Totals struct {
	Files           int   `json:"files"`
	Bytes           int64 `json:"bytes"`
	Lines           int   `json:"lines"`
	EstimatedTokens int64 `json:"estimated_tokens"`
	Skipped         int   `json:"skipped"`
	Warnings        int   `json:"warnings"`
	SecretRiskFiles int   `json:"secret_risk_files"`
}

type License struct {
	Detected    bool   `json:"detected"`
	Name        string `json:"name,omitempty"`
	SPDX        string `json:"spdx,omitempty"`
	HeaderLines int    `json:"header_lines,omitempty"`
}

type File struct {
	Path       string  `json:"path"`
	Language   string  `json:"language"`
	LanguageID string  `json:"language_id"`
	Bytes      int64   `json:"bytes"`
	Lines      int     `json:"lines"`
	SHA256     string  `json:"sha256"`
	License    License `json:"license"`
	Generated  string  `json:"generated,omitempty"`
	Secret     string  `json:"secret_risk,omitempty"`
	Truncated  bool    `json:"truncated,omitempty"`
}

type Skipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Bytes  int64  `json:"bytes"`
	Limit  int64  `json:"limit,omitempty"`
}

type Document struct {
	Tool       string          `json:"tool"`
	Version    string          `json:"version"`
	PathBase   string          `json:"path_base"`
	ReportBase string          `json:"report_base"`
	WorkDir    string          `json:"work_dir"`
	GitRoot    string          `json:"git_root,omitempty"`
	InGit      bool            `json:"in_git"`
	Options    ManifestOptions `json:"options"`
	Totals     Totals          `json:"totals"`
	Files      []File          `json:"files"`
	Skipped    []Skipped       `json:"skipped"`
	Warnings   []string        `json:"warnings,omitempty"`
}

func pathBase(kind string) string {
	if kind == "git" {
		return "git"
	}
	return "working_directory"
}

func manifestOptions(mode string, opts scan.Options) ManifestOptions {
	return ManifestOptions{
		Mode:          mode,
		Depth:         opts.Depth,
		Tests:         string(opts.TestMode),
		LicenseHeader: string(opts.LicenseMode),
		Gitignore:     opts.UseGitignore,
		Vendor:        opts.Vendor,
		Include:       opts.Include,
		Exclude:       opts.Exclude,
		IgnoreFiles:   opts.IgnoreFiles,
		Exts:          opts.Exts,
		Langs:         opts.Langs,
		Generated:     string(opts.GeneratedMode),
		IncludeBinary: opts.IncludeBinary,
		MaxFileSize:   opts.MaxFileSize,
		MaxTotalSize:  opts.MaxTotalSize,
		MaxFiles:      opts.MaxFiles,
		MaxLineLength: opts.MaxLineLength,
	}
}

func Build(result *scan.Result, version, mode string, opts scan.Options) ([]byte, error) {
	doc := Document{
		Tool:       "slate",
		Version:    version,
		PathBase:   pathBase(result.BaseKind),
		ReportBase: result.ReportBase,
		WorkDir:    result.WorkDir,
		GitRoot:    result.GitRoot,
		InGit:      result.InGit,
		Options:    manifestOptions(mode, opts),
		Totals: Totals{
			Files:           len(result.Files),
			Bytes:           result.TotalSize(),
			Lines:           result.TotalLines(),
			EstimatedTokens: result.EstimatedTokens(),
			Skipped:         len(result.Skipped),
			Warnings:        len(result.Warnings),
			SecretRiskFiles: result.SecretRiskFiles(),
		},
		Files:    make([]File, 0, len(result.Files)),
		Skipped:  make([]Skipped, 0, len(result.Skipped)),
		Warnings: result.Warnings,
	}
	for _, f := range result.Files {
		doc.Files = append(doc.Files, File{
			Path:       f.RelPath,
			Language:   f.Language.Name,
			LanguageID: f.Language.ID,
			Bytes:      f.Size,
			Lines:      f.Lines,
			SHA256:     f.SHA256,
			License: License{
				Detected:    f.License.Detected,
				Name:        f.License.Name,
				SPDX:        f.License.SPDX,
				HeaderLines: f.License.Lines,
			},
			Generated: string(f.Generated),
			Secret:    f.Secret,
			Truncated: f.Truncated,
		})
	}
	for _, s := range result.Skipped {
		doc.Skipped = append(doc.Skipped, Skipped{
			Path:   s.RelPath,
			Reason: string(s.Reason),
			Bytes:  s.Size,
			Limit:  s.Limit,
		})
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
