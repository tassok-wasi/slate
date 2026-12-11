// Package license detects common license headers at the top of source files.
// Detection is intentionally conservative: only a leading comment block is
// considered, so license names mentioned later in code are ignored.
package license

import (
	"regexp"
	"strings"
)

// Mode controls what happens to a detected header when the file is rendered.
type Mode string

const (
	// Keep preserves the header verbatim and labels it in the Markdown.
	Keep Mode = "keep"
	// Strip removes the detected header.
	Strip Mode = "strip"
	// Collapse replaces the header with a single SPDX-style notice.
	Collapse Mode = "collapse"
)

// ParseMode validates a CLI value.
func ParseMode(value string) (Mode, bool) {
	switch Mode(strings.ToLower(value)) {
	case Keep:
		return Keep, true
	case Strip:
		return Strip, true
	case Collapse:
		return Collapse, true
	default:
		return Keep, false
	}
}

// Detection describes a license header found at the top of a file.
type Detection struct {
	Detected bool
	Name     string
	SPDX     string
	// Start and End are byte offsets delimiting the header, [Start, End).
	Start int
	End   int
	// Lines is the number of non-blank header lines.
	Lines int
	// Prefix is the leading comment marker, used when collapsing.
	Prefix string
}

var spdxPattern = regexp.MustCompile(`(?i)SPDX-License-Identifier:\s*([A-Za-z0-9.+\-]+)`)
var gplSPDXPattern = regexp.MustCompile(`(?i)\bgpl-\d`)
var gplWordPattern = regexp.MustCompile(`(?i)\bgpl\b`)

type line struct {
	text  string
	start int
	end   int
}

// Detect finds a license header in content. It only examines a leading
// comment region of at most 100 lines.
func Detect(content string) Detection {
	lines := splitLines(content)
	if len(lines) == 0 {
		return Detection{}
	}

	start := 0
	bom := false
	if strings.HasPrefix(content, "\ufeff") {
		bom = true
	}
	// Skip blanks and a shebang or common preamble directive.
	for start < len(lines) {
		text := strings.TrimSpace(stripBOM(lines[start].text, bom && start == 0))
		if text == "" {
			start++
			continue
		}
		if start < 8 && (strings.HasPrefix(text, "#!") ||
			strings.HasPrefix(strings.ToLower(text), "<?xml") ||
			strings.HasPrefix(strings.ToLower(text), "<?php")) {
			start++
			continue
		}
		break
	}
	if start >= len(lines) {
		return Detection{}
	}
	firstText := stripBOM(lines[start].text, bom && start == 0)
	if !startsHeader(firstText) {
		return Detection{}
	}

	limit := start + 100
	if limit > len(lines) {
		limit = len(lines)
	}
	closeBlock := ""
	lastNonBlank := start - 1
	prefix := headerPrefix(firstText)
	for i := start; i < limit; i++ {
		text := stripBOM(lines[i].text, bom && i == 0)
		trimmed := strings.TrimSpace(text)
		if closeBlock != "" {
			if trimmed != "" {
				lastNonBlank = i
			}
			if strings.Contains(trimmed, closeBlock) {
				closeBlock = ""
			}
			continue
		}
		if trimmed == "" {
			continue
		}
		if closer := blockCloserFor(trimmed); closer != "" {
			closeBlock = closer
			lastNonBlank = i
			// Handle a block that opens and closes on the same line.
			if strings.Count(trimmed, closer) > 1 || closesSameLine(trimmed, closer) {
				closeBlock = ""
			}
			continue
		}
		if isLineComment(trimmed) {
			lastNonBlank = i
			continue
		}
		break
	}
	if lastNonBlank < start {
		return Detection{}
	}

	var raw strings.Builder
	headerLines := 0
	for i := start; i <= lastNonBlank; i++ {
		raw.WriteString(stripBOM(lines[i].text, bom && i == 0))
		raw.WriteByte('\n')
		if strings.TrimSpace(lines[i].text) != "" {
			headerLines++
		}
	}
	text := raw.String()
	lower := strings.ToLower(text)

	name, spdx := classify(text, lower)
	if name == "" {
		return Detection{}
	}
	return Detection{
		Detected: true,
		Name:     name,
		SPDX:     spdx,
		Start:    lines[start].start,
		End:      lines[lastNonBlank].end,
		Lines:    headerLines,
		Prefix:   prefix,
	}
}

// Apply transforms content according to mode. It is a no-op when no header was
// detected.
func Apply(content string, det Detection, mode Mode) string {
	if !det.Detected || mode == Keep || mode == "" {
		return content
	}
	if det.Start < 0 || det.End > len(content) || det.Start > det.End {
		return content
	}
	end := det.End
	// Remove blank lines between the header and the first code line.
	for end < len(content) {
		next := strings.IndexByte(content[end:], '\n')
		lineEnd := len(content)
		if next >= 0 {
			lineEnd = end + next + 1
		}
		if strings.TrimSpace(content[end:lineEnd]) != "" {
			break
		}
		end = lineEnd
	}
	rest := content[end:]
	if mode == Strip {
		return content[:det.Start] + rest
	}
	return content[:det.Start] + collapseNotice(det) + rest
}

func collapseNotice(det Detection) string {
	id := det.SPDX
	if id == "" {
		id = det.Name
	}
	inner := "SPDX-License-Identifier: " + id
	switch det.Prefix {
	case "/*":
		return "/* " + inner + " */\n"
	case "<!--":
		return "<!-- " + inner + " -->\n"
	case "{-":
		return "{- " + inner + " -}\n"
	case "(*":
		return "(* " + inner + " *)\n"
	case "//":
		return "// " + inner + "\n"
	case "#":
		return "# " + inner + "\n"
	case "--":
		return "-- " + inner + "\n"
	case ";":
		return "; " + inner + "\n"
	case "%":
		return "% " + inner + "\n"
	case "!":
		return "! " + inner + "\n"
	case "REM":
		return "REM " + inner + "\n"
	default:
		return inner + "\n"
	}
}

func splitLines(content string) []line {
	if content == "" {
		return nil
	}
	out := make([]line, 0, strings.Count(content, "\n")+1)
	start := 0
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			text := strings.TrimSuffix(content[start:i], "\r")
			out = append(out, line{text: text, start: start, end: i + 1})
			start = i + 1
		}
	}
	if start < len(content) {
		text := strings.TrimSuffix(content[start:], "\r")
		out = append(out, line{text: text, start: start, end: len(content)})
	}
	return out
}

func stripBOM(s string, strip bool) string {
	if strip {
		return strings.TrimPrefix(s, "\ufeff")
	}
	return s
}

func startsHeader(text string) bool {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false
	}
	if blockCloserFor(trimmed) != "" {
		return true
	}
	return isLineComment(trimmed)
}

func blockCloserFor(trimmed string) string {
	switch {
	case strings.HasPrefix(trimmed, "/*"):
		return "*/"
	case strings.HasPrefix(trimmed, "<!--"):
		return "-->"
	case strings.HasPrefix(trimmed, "{-"):
		return "-}"
	case strings.HasPrefix(trimmed, "(*"):
		return "*)"
	case strings.HasPrefix(trimmed, `"""`):
		return `"""`
	case strings.HasPrefix(trimmed, `'''`):
		return `'''`
	case strings.HasPrefix(trimmed, "--[["):
		return "]]"
	case strings.HasPrefix(strings.ToLower(trimmed), "=begin"):
		return "=end"
	}
	return ""
}

func closesSameLine(trimmed, closer string) bool {
	switch closer {
	case "*/":
		return strings.Contains(trimmed[2:], "*/")
	case "-->":
		return strings.Contains(trimmed[4:], "-->")
	case "-}":
		return strings.Contains(trimmed[2:], "-}")
	case "*)":
		return strings.Contains(trimmed[2:], "*)")
	case "]]":
		return strings.Contains(trimmed[4:], "]]")
	case "=end":
		return false
	default: // triple quotes
		rest := trimmed[3:]
		return strings.Contains(rest, closer)
	}
}

var preprocessor = regexp.MustCompile(`(?i)^#\s*(include|define|if|ifdef|ifndef|else|elif|endif|pragma|undef|import|line|error|warning|using|region|endregion)\b`)

func isLineComment(trimmed string) bool {
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "//") ||
		strings.HasPrefix(trimmed, "--") ||
		strings.HasPrefix(trimmed, ";") ||
		strings.HasPrefix(trimmed, "%") ||
		strings.HasPrefix(trimmed, "!") {
		return true
	}
	if strings.HasPrefix(trimmed, "#") {
		if strings.HasPrefix(trimmed, "#!") {
			return false
		}
		return !preprocessor.MatchString(trimmed)
	}
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "rem ")
}

func headerPrefix(text string) string {
	trimmed := strings.TrimSpace(text)
	switch {
	case strings.HasPrefix(trimmed, "/*"):
		return "/*"
	case strings.HasPrefix(trimmed, "<!--"):
		return "<!--"
	case strings.HasPrefix(trimmed, "{-"):
		return "{-"
	case strings.HasPrefix(trimmed, "(*"):
		return "(*"
	case strings.HasPrefix(trimmed, "//"):
		return "//"
	case strings.HasPrefix(trimmed, "#"):
		return "#"
	case strings.HasPrefix(trimmed, "--"):
		return "--"
	case strings.HasPrefix(trimmed, ";"):
		return ";"
	case strings.HasPrefix(trimmed, "%"):
		return "%"
	case strings.HasPrefix(trimmed, "!"):
		return "!"
	case strings.HasPrefix(trimmed, `"""`), strings.HasPrefix(trimmed, `'''`):
		return "#"
	case strings.HasPrefix(strings.ToLower(trimmed), "=begin"):
		return "#"
	case strings.HasPrefix(strings.ToLower(trimmed), "rem "):
		return "REM"
	default:
		return ""
	}
}

func classify(text, lower string) (string, string) {
	if m := spdxPattern.FindStringSubmatch(text); m != nil {
		id := m[1]
		return nameForSPDX(id), id
	}

	orLater := strings.Contains(lower, "or later") || strings.Contains(lower, "any later version")
	switch {
	case strings.Contains(lower, "affero general public license"), strings.Contains(lower, "agpl"):
		v := gplVersion(lower, "3")
		spdx := "AGPL-" + v
		if orLater {
			spdx += "-or-later"
		} else {
			spdx += "-only"
		}
		return "GNU Affero General Public License v" + v, spdx
	case strings.Contains(lower, "lesser general public license"), strings.Contains(lower, "lgpl"):
		v := gplVersion(lower, "2.1")
		spdx := "LGPL-" + v
		if orLater {
			spdx += "-or-later"
		} else {
			spdx += "-only"
		}
		return "GNU Lesser General Public License v" + v, spdx
	case strings.Contains(lower, "gnu general public license"), strings.Contains(lower, "gplv"), gplSPDXPattern.MatchString(text), gplWordPattern.MatchString(text):
		v := gplVersion(lower, "2")
		spdx := "GPL-" + v
		if orLater {
			spdx += "-or-later"
		} else {
			spdx += "-only"
		}
		return "GNU General Public License v" + v, spdx
	case strings.Contains(lower, "apache license"):
		if strings.Contains(lower, "1.1") {
			return "Apache License 1.1", "Apache-1.1"
		}
		return "Apache License 2.0", "Apache-2.0"
	case strings.Contains(lower, "mozilla public license"):
		if strings.Contains(lower, "2.0") {
			return "Mozilla Public License 2.0", "MPL-2.0"
		}
		return "Mozilla Public License 1.1", "MPL-1.1"
	case strings.Contains(lower, "redistribution and use in source and binary forms"):
		if strings.Contains(lower, "all advertising materials") {
			return "BSD 4-Clause License", "BSD-4-Clause"
		}
		if strings.Contains(lower, "neither the name") || strings.Contains(lower, "names of its contributors") {
			return "BSD 3-Clause License", "BSD-3-Clause"
		}
		return "BSD 2-Clause License", "BSD-2-Clause"
	case strings.Contains(lower, "isc license"), strings.Contains(lower, "permission to use, copy, modify, and/or distribute this software"):
		return "ISC License", "ISC"
	case strings.Contains(lower, "mit license"):
		return "MIT License", "MIT"
	case strings.Contains(lower, "permission is hereby granted, free of charge") && strings.Contains(lower, "the software is provided"):
		return "MIT License", "MIT"
	case strings.Contains(lower, "this is free and unencumbered software released into the public domain"):
		return "The Unlicense", "Unlicense"
	case strings.Contains(lower, "creative commons zero"), strings.Contains(lower, "cc0"):
		return "Creative Commons Zero v1.0 Universal", "CC0-1.0"
	case strings.Contains(lower, "do what the fuck you want"):
		return "WTFPL", "WTFPL"
	case strings.Contains(lower, "eclipse public license"):
		if strings.Contains(lower, "1.0") && !strings.Contains(lower, "2.0") {
			return "Eclipse Public License 1.0", "EPL-1.0"
		}
		return "Eclipse Public License 2.0", "EPL-2.0"
	case strings.Contains(lower, "boost software license"):
		return "Boost Software License 1.0", "BSL-1.0"
	case strings.Contains(lower, "zlib license"):
		return "zlib License", "Zlib"
	case strings.Contains(lower, "artistic license"):
		return "Artistic License 2.0", "Artistic-2.0"
	case strings.Contains(lower, "university of illinois/ncsa"):
		return "NCSA Open Source License", "NCSA"
	case strings.Contains(lower, "python software foundation license"):
		return "Python Software Foundation License 2.0", "PSF-2.0"
	case strings.Contains(lower, "sil open font license"), strings.Contains(lower, "open font license"):
		return "SIL Open Font License 1.1", "OFL-1.1"
	case strings.Contains(lower, "business source license"):
		return "Business Source License", "BUSL-1.1"
	case strings.Contains(lower, "server side public license"):
		return "Server Side Public License", "SSPL-1.0"
	case strings.Contains(lower, "public domain"):
		return "Public Domain", ""
	}
	return "", ""
}

func gplVersion(lower, fallback string) string {
	switch {
	case strings.Contains(lower, "version 2.1"), strings.Contains(lower, "2.1"):
		return "2.1"
	case strings.Contains(lower, "version 3"), strings.Contains(lower, "v3"), strings.Contains(lower, "3.0"):
		return "3.0"
	case strings.Contains(lower, "version 2"), strings.Contains(lower, "v2"), strings.Contains(lower, "2.0"):
		return "2.0"
	}
	return fallback
}

func nameForSPDX(id string) string {
	lower := strings.ToLower(id)
	switch {
	case strings.HasPrefix(lower, "apache-2"):
		return "Apache License 2.0"
	case strings.HasPrefix(lower, "apache-1"):
		return "Apache License 1.1"
	case lower == "mit":
		return "MIT License"
	case strings.HasPrefix(lower, "agpl-3"):
		return "GNU Affero General Public License v3.0"
	case strings.HasPrefix(lower, "lgpl-3"):
		return "GNU Lesser General Public License v3.0"
	case strings.HasPrefix(lower, "lgpl-2.1"):
		return "GNU Lesser General Public License v2.1"
	case strings.HasPrefix(lower, "gpl-3"):
		return "GNU General Public License v3.0"
	case strings.HasPrefix(lower, "gpl-2"):
		return "GNU General Public License v2.0"
	case strings.HasPrefix(lower, "bsd-3"):
		return "BSD 3-Clause License"
	case strings.HasPrefix(lower, "bsd-2"):
		return "BSD 2-Clause License"
	case strings.HasPrefix(lower, "bsd-4"):
		return "BSD 4-Clause License"
	case strings.HasPrefix(lower, "epl-1"):
		return "Eclipse Public License 1.0"
	case strings.HasPrefix(lower, "mpl-1"):
		return "Mozilla Public License 1.1"
	case lower == "isc":
		return "ISC License"
	case strings.HasPrefix(lower, "mpl-2"):
		return "Mozilla Public License 2.0"
	case strings.HasPrefix(lower, "unlicense"):
		return "The Unlicense"
	case strings.HasPrefix(lower, "cc0"):
		return "Creative Commons Zero v1.0 Universal"
	case strings.HasPrefix(lower, "epl-2"):
		return "Eclipse Public License 2.0"
	case strings.HasPrefix(lower, "bsl-1"):
		return "Boost Software License 1.0"
	case strings.HasPrefix(lower, "ofl-1.1"):
		return "SIL Open Font License 1.1"
	case strings.HasPrefix(lower, "psf-2"):
		return "Python Software Foundation License 2.0"
	default:
		return id
	}
}
