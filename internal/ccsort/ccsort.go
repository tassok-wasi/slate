// Package ccsort orders C and C++ files so headers appear immediately before
// their matching implementation files.
package ccsort

import (
	"path/filepath"
	"sort"
	"strings"
)

var headerExts = map[string]bool{
	".h": true, ".hh": true, ".hpp": true, ".hxx": true, ".h++": true,
}

var implExts = map[string]bool{
	".c": true, ".cc": true, ".cpp": true, ".cxx": true, ".c++": true,
}

// IsHeader reports whether name has a C/C++ header extension.
func IsHeader(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return headerExts[ext]
}

// IsImplementation reports whether name has a C/C++ implementation extension.
func IsImplementation(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return implExts[ext]
}

// OrderNames returns names with matching header/implementation pairs moved
// together, headers first. All paired groups are sorted by base name. Files
// that are not part of a pair retain a deterministic lexicographic order after
// the paired groups.
func OrderNames(names []string) []string {
	type file struct {
		name string
		base string
	}
	headers := map[string][]string{}
	impls := map[string][]string{}
	others := make([]string, 0, len(names))

	for _, name := range names {
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
		switch {
		case IsHeader(name):
			headers[base] = append(headers[base], name)
		case IsImplementation(name):
			impls[base] = append(impls[base], name)
		default:
			others = append(others, name)
		}
	}

	bases := make([]string, 0)
	for base := range headers {
		if len(impls[base]) > 0 {
			bases = append(bases, base)
		}
	}
	sort.Strings(bases)

	out := make([]string, 0, len(names))
	used := map[string]bool{}
	for _, base := range bases {
		hs := append([]string(nil), headers[base]...)
		is := append([]string(nil), impls[base]...)
		sort.Strings(hs)
		sort.Strings(is)
		out = append(out, hs...)
		out = append(out, is...)
		used[base] = true
	}

	remaining := make([]string, 0, len(names))
	for _, name := range names {
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
		if used[base] && (IsHeader(name) || IsImplementation(name)) {
			continue
		}
		remaining = append(remaining, name)
	}
	sort.Strings(remaining)
	return append(out, remaining...)
}

// SortEntries orders arbitrary directory entries using OrderNames. nameOf
// returns the entry's file name. The input order is not modified.
func SortEntries[T any](items []T, nameOf func(T) string) []T {
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = nameOf(item)
	}
	ordered := OrderNames(names)
	byName := make(map[string][]T, len(items))
	for _, item := range items {
		byName[nameOf(item)] = append(byName[nameOf(item)], item)
	}
	out := make([]T, 0, len(items))
	for _, name := range ordered {
		queue := byName[name]
		out = append(out, queue[0])
		byName[name] = queue[1:]
	}
	return out
}
