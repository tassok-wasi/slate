package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/tassok-wasi/slate/internal/binary"
	"github.com/tassok-wasi/slate/internal/scanner"
)

func printDryRun(result *scanner.Result, mode, outputAbs, outputDir string, quiet bool) {
	target := outputAbs
	if mode == "files" {
		target = outputDir
	} else if target == "" {
		target = "stdout"
	}
	fmt.Fprintf(os.Stdout, "slate: would write %d source files (%s, ~%d tokens) to %s\n",
		len(result.Files), binary.FormatSize(result.TotalSize()), result.EstimatedTokens(), target)
	if !quiet {
		for _, f := range result.Files {
			fmt.Fprintf(os.Stdout, "  %s\n", f.RelPath)
		}
	}
	if skipped := skipSummary(result); skipped != "" {
		fmt.Fprintf(os.Stdout, "slate: skipped by guardrails: %s\n", skipped)
	}
}

func skipSummary(result *scanner.Result) string {
	counts := result.CountByReason()
	labels := map[scanner.SkipReason]string{
		scanner.SkipBinary:     "binary",
		scanner.SkipTooLarge:   "oversized",
		scanner.SkipUnreadable: "unreadable",
		scanner.SkipGenerated:  "generated",
		scanner.SkipBudget:     "budget limit",
		scanner.SkipOutput:     "slate output",
	}
	order := []scanner.SkipReason{
		scanner.SkipBinary, scanner.SkipTooLarge, scanner.SkipUnreadable,
		scanner.SkipGenerated, scanner.SkipBudget, scanner.SkipOutput,
	}
	var parts []string
	for _, reason := range order {
		if n := counts[reason]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, labels[reason]))
		}
	}
	return strings.Join(parts, ", ")
}
