package scan

import ()

func (r *Result) CountByReason() map[SkipReason]int {
	out := make(map[SkipReason]int)
	for _, s := range r.Skipped {
		out[s.Reason]++
	}
	return out
}

func (r *Result) LanguageCounts() map[string]int {
	out := make(map[string]int)
	for _, f := range r.Files {
		out[f.Language.Name]++
	}
	return out
}

func (r *Result) TotalSize() int64 {
	var total int64
	for _, f := range r.Files {
		total += f.Size
	}
	return total
}

func (r *Result) TotalLines() int {
	total := 0
	for _, f := range r.Files {
		total += f.Lines
	}
	return total
}

func (r *Result) SecretRiskFiles() int {
	count := 0
	for _, f := range r.Files {
		if f.Secret != "" {
			count++
		}
	}
	return count
}

func (r *Result) EstimatedTokens() int64 {
	return (r.TotalSize() + 3) / 4
}
