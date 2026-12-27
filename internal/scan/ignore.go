package scan

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type Rule struct {
	pattern  string
	base     string
	negated  bool
	dirOnly  bool
	anchored bool
	re       *regexp.Regexp
}

type Matcher struct {
	rules     []Rule
	negations bool
}

func NewMatcher() *Matcher { return &Matcher{} }

func (m *Matcher) Add(base string, data []byte) error {
	base = normalizeBase(base)
	for i, raw := range strings.Split(string(data), "\n") {
		raw = strings.TrimSuffix(raw, "\r")
		if i == 0 {
			raw = strings.TrimPrefix(raw, "\ufeff")
		}
		rule, ok, err := parseRule(base, raw)
		if err != nil {
			return fmt.Errorf("%s line %d: %w", base, i+1, err)
		}
		if !ok {
			continue
		}
		m.rules = append(m.rules, rule)
		if rule.negated {
			m.negations = true
		}
	}
	return nil
}

func (m *Matcher) HasNegations() bool { return m.negations }

func (m *Matcher) Len() int { return len(m.rules) }

func (m *Matcher) Ignored(rel string, isDir bool) bool {
	rel = normalizeRel(rel)
	if rel == "" || rel == "." {
		return false
	}
	ignored := false
	for _, rule := range m.rules {
		if rule.matches(rel, isDir) {
			ignored = !rule.negated
		}
	}
	return ignored
}

func (r Rule) matches(rel string, isDir bool) bool {
	sub := rel
	if r.base != "" {
		if rel == r.base {
			return false
		}
		if !strings.HasPrefix(rel, r.base+"/") {
			return false
		}
		sub = strings.TrimPrefix(rel, r.base+"/")
	}
	if sub == "" {
		return false
	}
	parts := strings.Split(sub, "/")
	for i := range parts {
		candidate := strings.Join(parts[:i+1], "/")
		candidateIsDir := i < len(parts)-1 || isDir
		if r.dirOnly && !candidateIsDir {
			continue
		}
		if r.re.MatchString(candidate) {
			return true
		}
	}
	return false
}

func parseRule(base, raw string) (Rule, bool, error) {
	if raw == "" || strings.HasPrefix(raw, "#") {
		return Rule{}, false, nil
	}
	raw = trimTrailingSpaces(raw)
	if raw == "" {
		return Rule{}, false, nil
	}
	negated := false
	if strings.HasPrefix(raw, "!") {
		negated = true
		raw = raw[1:]
	} else if strings.HasPrefix(raw, `\!`) {
		raw = raw[1:]
	}
	if raw == "" {
		return Rule{}, false, nil
	}
	dirOnly := false
	if strings.HasSuffix(raw, "/") {
		dirOnly = true
		raw = strings.TrimSuffix(raw, "/")
	}
	anchored := strings.HasPrefix(raw, "/")
	raw = strings.TrimPrefix(raw, "/")
	if raw == "" {
		return Rule{}, false, nil
	}
	if strings.Contains(raw, "/") {
		anchored = true
	}
	re, err := compileGlob(raw, !anchored, true)
	if err != nil {
		return Rule{}, false, err
	}
	return Rule{
		pattern:  raw,
		base:     base,
		negated:  negated,
		dirOnly:  dirOnly,
		anchored: anchored,
		re:       re,
	}, true, nil
}

func (r Rule) Pattern() string { return r.pattern }

func trimTrailingSpaces(s string) string {
	for len(s) > 0 && s[len(s)-1] == ' ' {
		if len(s) >= 2 && s[len(s)-2] == '\\' {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

func compileGlob(pattern string, basenameWhenRelative bool, escapes bool) (*regexp.Regexp, error) {
	var b strings.Builder
	slash := strings.Contains(pattern, "/")
	if !slash && basenameWhenRelative {
		b.WriteString(`(?:^|.*/)`)
	} else {
		b.WriteString(`^`)
	}
	translateGlob(&b, pattern, escapes)
	b.WriteString(`$`)
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, fmt.Errorf("invalid pattern %q: %w", pattern, err)
	}
	return re, nil
}

func translateGlob(b *strings.Builder, pattern string, escapes bool) {
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				for i+1 < len(pattern) && pattern[i+1] == '*' {
					i++
				}
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					b.WriteString(`(?:.*/)?`)
					i++
				} else {
					b.WriteString(`.*`)
				}
			} else {
				b.WriteString(`[^/]*`)
			}
		case '?':
			b.WriteString(`[^/]`)
		case '[':
			end := strings.IndexByte(pattern[i+1:], ']')
			if end < 0 {
				b.WriteString(`\[`)
				continue
			}
			end += i + 1
			class := pattern[i+1 : end]
			if class == "" {
				b.WriteString(`\[`)
				continue
			}
			if class[0] == '!' {
				class = "^" + class[1:]
			}
			b.WriteByte('[')
			b.WriteString(class)
			b.WriteByte(']')
			i = end
		case '\\':
			if escapes && i+1 < len(pattern) {
				i++
				b.WriteString(regexp.QuoteMeta(string(pattern[i])))
			} else {
				b.WriteString(`\\`)
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
}

func normalizeBase(base string) string {
	base = Slash(base)
	base = strings.TrimPrefix(base, "./")
	base = strings.Trim(base, "/")
	if base == "." {
		return ""
	}
	return base
}

func normalizeRel(rel string) string {
	rel = Slash(rel)
	rel = strings.TrimPrefix(rel, "./")
	for strings.HasPrefix(rel, "/") {
		rel = strings.TrimPrefix(rel, "/")
	}
	if rel == "." {
		return ""
	}
	return rel
}

func Slash(p string) string { return strings.ReplaceAll(p, `\`, "/") }

type PathSet struct {
	specs []pathSpec
}

type pathSpec struct {
	raw     string
	literal bool
	path    string
	re      *regexp.Regexp
	prefix  string
}

func ParsePaths(specs []string, base string) (*PathSet, error) {
	set := &PathSet{}
	for _, raw := range specs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		spec, err := normalizeSpec(raw, base)
		if err != nil {
			return nil, err
		}
		if spec == "" {
			continue
		}
		entry := pathSpec{raw: raw, path: spec}
		if !containsGlob(spec) {
			entry.literal = true
		} else {
			re, err := compileGlob(spec, true, false)
			if err != nil {
				return nil, fmt.Errorf("invalid path pattern %q: %w", raw, err)
			}
			entry.re = re
			entry.prefix = staticPrefix(spec)
		}
		set.specs = append(set.specs, entry)
	}
	return set, nil
}

func (s *PathSet) Empty() bool { return s == nil || len(s.specs) == 0 }

func (s *PathSet) Matches(rel string, isDir bool) bool {
	if s == nil {
		return false
	}
	rel = normalizeRel(rel)
	for _, spec := range s.specs {
		if spec.literal {
			if rel == spec.path || strings.HasPrefix(rel, spec.path+"/") {
				return true
			}
			continue
		}
		if spec.re.MatchString(rel) {
			return true
		}
	}
	return false
}

func (s *PathSet) CouldContain(rel string) bool {
	if s == nil || len(s.specs) == 0 {
		return false
	}
	rel = normalizeRel(rel)
	if rel == "" {
		return true
	}
	for _, spec := range s.specs {
		var prefix string
		if spec.literal {
			prefix = spec.path
		} else {
			prefix = spec.prefix
			if prefix == "" {
				return true
			}
		}
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") || strings.HasPrefix(prefix, rel+"/") {
			return true
		}
	}
	return false
}

func (s *PathSet) ExplicitlyCouldContain(rel string) bool {
	if s == nil || len(s.specs) == 0 {
		return false
	}
	rel = normalizeRel(rel)
	if rel == "" {
		return true
	}
	for _, spec := range s.specs {
		var prefix string
		if spec.literal {
			prefix = spec.path
		} else {
			prefix = spec.prefix
			if prefix == "" {
				continue
			}
		}
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") || strings.HasPrefix(prefix, rel+"/") {
			return true
		}
	}
	return false
}

func normalizeSpec(raw, base string) (string, error) {
	spec := Slash(raw)
	if filepath.IsAbs(raw) || isWindowsAbs(raw) {
		if base == "" {
			return strings.TrimPrefix(strings.TrimSpace(spec), "/"), nil
		}
		rel, err := filepath.Rel(base, raw)
		if err != nil {
			return "", fmt.Errorf("cannot make include path %q relative to %q: %w", raw, base, err)
		}
		spec = Slash(rel)
	}
	spec = strings.TrimPrefix(spec, "./")
	spec = path.Clean(spec)
	if spec == "." {
		return "", nil
	}
	for strings.HasPrefix(spec, "/") {
		spec = strings.TrimPrefix(spec, "/")
	}
	return spec, nil
}

func isWindowsAbs(p string) bool {
	p = Slash(p)
	if len(p) >= 3 && p[1] == ':' && p[2] == '/' {
		return true
	}
	return strings.HasPrefix(p, "//")
}

func containsGlob(s string) bool {
	return strings.ContainsAny(s, "*?[")
}

func staticPrefix(spec string) string {
	idx := strings.IndexAny(spec, "*?[")
	if idx < 0 {
		return path.Dir(spec)
	}
	prefix := spec[:idx]
	if strings.HasSuffix(prefix, "/") {
		prefix = strings.TrimSuffix(prefix, "/")
	} else {
		prefix = path.Dir(prefix)
	}
	if prefix == "." || prefix == "/" {
		return ""
	}

	if !strings.Contains(prefix, "/") && !strings.Contains(spec[:idx], "/") {
		return ""
	}
	return prefix
}

func MatchGlob(pattern, rel string) bool {
	re, err := compileGlob(pattern, true, false)
	if err != nil {
		return false
	}
	return re.MatchString(normalizeRel(rel))
}
