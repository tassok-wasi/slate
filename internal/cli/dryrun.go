package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/tassok-wasi/slate/internal/detect"
	"github.com/tassok-wasi/slate/internal/scan"
)

func printDryRun(result *scan.Result, mode, outputAbs, outputDir string, quiet bool) {
	target := outputAbs
	if mode == "files" {
		target = outputDir
	} else if target == "" {
		target = "stdout"
	}
	fmt.Fprintf(os.Stdout, "slate: would write %d source files (%s, ~%d tokens) to %s\n",
		len(result.Files), detect.FormatSize(result.TotalSize()), result.EstimatedTokens(), target)
	if !quiet {
		for _, f := range result.Files {
			fmt.Fprintf(os.Stdout, "  %s\n", f.RelPath)
		}
	}
	if skipped := skipSummary(result); skipped != "" {
		fmt.Fprintf(os.Stdout, "slate: skipped by guardrails: %s\n", skipped)
	}
}

func skipSummary(result *scan.Result) string {
	counts := result.CountByReason()
	labels := map[scan.SkipReason]string{
		scan.SkipBinary:     "binary",
		scan.SkipTooLarge:   "oversized",
		scan.SkipUnreadable: "unreadable",
		scan.SkipGenerated:  "generated",
		scan.SkipBudget:     "budget limit",
		scan.SkipOutput:     "slate output",
	}
	order := []scan.SkipReason{
		scan.SkipBinary, scan.SkipTooLarge, scan.SkipUnreadable,
		scan.SkipGenerated, scan.SkipBudget, scan.SkipOutput,
	}
	var parts []string
	for _, reason := range order {
		if n := counts[reason]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, labels[reason]))
		}
	}
	return strings.Join(parts, ", ")
}
