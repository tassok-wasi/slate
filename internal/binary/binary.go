// Package binary provides conservative detection of binary files and
// human-readable size parsing/formatting for the size guardrail.
package binary

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// IsBinary reports whether data looks like a binary file. It checks for NUL
// bytes, invalid UTF-8, and a high ratio of disallowed control characters.
func IsBinary(data []byte) bool {
	if bytes.IndexByte(data, 0) >= 0 {
		return true
	}
	if !utf8.Valid(data) {
		return true
	}
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	control := 0
	total := 0
	for len(sample) > 0 {
		r, size := utf8.DecodeRune(sample)
		sample = sample[size:]
		total++
		switch {
		case r == '\n', r == '\r', r == '\t', r == '\f', r == '\b':
			continue
		case r < 0x20, r == 0x7f:
			control++
		}
	}
	if total == 0 {
		return false
	}
	return float64(control)/float64(total) > 0.10
}

// ParseSize parses a size such as "512", "10KB", "1MiB", or "2GiB". A value of
// 0 means unlimited. Bare numbers are bytes. Decimal (KB, MB, GB) and binary
// (KiB, MiB, GiB) units are supported, case-insensitively.
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}
	lower := strings.ToLower(s)
	units := []struct {
		suffix string
		mult   float64
	}{
		{"gib", 1 << 30}, {"mib", 1 << 20}, {"kib", 1 << 10},
		{"gb", 1e9}, {"mb", 1e6}, {"kb", 1e3},
		{"g", 1e9}, {"m", 1e6}, {"k", 1e3},
		{"b", 1},
	}
	mult := float64(1)
	number := lower
	for _, u := range units {
		if strings.HasSuffix(lower, u.suffix) {
			mult = u.mult
			number = strings.TrimSpace(strings.TrimSuffix(lower, u.suffix))
			break
		}
	}
	value, err := strconv.ParseFloat(number, 64)
	if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	bytes := value * mult
	if bytes > math.MaxInt64 {
		return 0, fmt.Errorf("size %q is too large", s)
	}
	return int64(bytes), nil
}

// FormatSize renders a byte count using IEC units.
func FormatSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	value := float64(n)
	for _, unit := range units {
		value /= 1024
		if value < 1024 {
			if value >= 100 {
				return fmt.Sprintf("%.0f %s", value, unit)
			}
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%.0f PiB", value/1024)
}
