package pathx

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

var ErrNoHome = errors.New("cannot expand ~: home directory is not available")

type Resolver interface {
	Expand(path string) (string, error)
	Abs(path string) (string, error)
	Rel(base, target string) (string, error)
	Clean(path string) string
	ToSlash(path string) string
	FromSlash(path string) string
	Join(elem ...string) string
	IsAbs(path string) bool
	Base(path string) string
	Dir(path string) string
	Separator() string
	Style() string
}

type OSResolver struct {
	GOOS   string
	Home   string
	Getenv func(string) string
}

func New() *OSResolver {
	return NewFor(runtime.GOOS, defaultHome(runtime.GOOS), os.Getenv)
}

func NewFor(goos, home string, getenv func(string) string) *OSResolver {
	if goos == "" {
		goos = runtime.GOOS
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	if home == "" {
		home = homeFromEnv(goos, getenv)
	}
	return &OSResolver{GOOS: goos, Home: home, Getenv: getenv}
}

func (r *OSResolver) Expand(p string) (string, error) {
	return ExpandFor(p, r.GOOS, r.Home, r.Getenv)
}

func (r *OSResolver) Abs(p string) (string, error) {
	expanded, err := r.Expand(p)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(expanded) {
		abs, err := filepath.Abs(expanded)
		if err != nil {
			return "", err
		}
		return filepath.Clean(abs), nil
	}
	return filepath.Clean(expanded), nil
}

func (r *OSResolver) Rel(base, target string) (string, error) {
	return RelFor(base, target, r.GOOS)
}

func (r *OSResolver) Clean(p string) string { return CleanFor(p, r.GOOS) }

func (r *OSResolver) ToSlash(p string) string { return Slash(p) }

func (r *OSResolver) FromSlash(p string) string {
	if IsWindows(r.GOOS) {
		return strings.ReplaceAll(p, "/", `\`)
	}
	return p
}

func (r *OSResolver) Join(elem ...string) string { return JoinFor(r.GOOS, elem...) }

func (r *OSResolver) IsAbs(p string) bool { return IsAbsFor(p, r.GOOS) }

func (r *OSResolver) Base(p string) string { return path.Base(Slash(p)) }

func (r *OSResolver) Dir(p string) string {
	if IsWindows(r.GOOS) {
		cleaned := CleanFor(p, r.GOOS)
		dir := path.Dir(Slash(cleaned))
		if len(dir) == 2 && dir[1] == ':' {
			dir += "/"
		}
		if dir == "." && cleaned != "." {
			dir = ""
		}
		return strings.ReplaceAll(dir, "/", `\`)
	}
	return path.Dir(p)
}

func (r *OSResolver) Separator() string {
	if IsWindows(r.GOOS) {
		return `\`
	}
	return "/"
}

func (r *OSResolver) Style() string {
	if IsWindows(r.GOOS) {
		return "windows"
	}
	return "posix"
}

func IsWindows(goos string) bool { return strings.EqualFold(goos, "windows") }

func Slash(p string) string {
	return strings.ReplaceAll(p, `\`, "/")
}

func ExpandFor(p, goos, home string, getenv func(string) string) (string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	if p == "" {
		return "", nil
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home == "" {
			return "", ErrNoHome
		}
		if p == "~" {
			return CleanFor(home, goos), nil
		}
		p = home + p[1:]
	}
	p = expandEnv(p, getenv, IsWindows(goos))
	return CleanFor(p, goos), nil
}

func CleanFor(p, goos string) string {
	if p == "" {
		return "."
	}
	if !IsWindows(goos) {
		return path.Clean(p)
	}
	return cleanWindows(p)
}

func IsAbsFor(p, goos string) bool {
	if !IsWindows(goos) {
		return strings.HasPrefix(p, "/")
	}
	return isWindowsAbs(p)
}

func RelFor(base, target, goos string) (string, error) {
	b := cleanForRel(base, goos)
	t := cleanForRel(target, goos)
	if IsWindows(goos) {
		bv, tv := windowsVolume(b), windowsVolume(t)
		if bv != "" || tv != "" {
			if !strings.EqualFold(bv, tv) {
				return "", fmt.Errorf("cannot make %q relative to %q: different volumes", target, base)
			}
		}
	}
	rel, err := filepath.Rel(b, t)
	if err != nil {
		return "", err
	}
	return Slash(rel), nil
}

func JoinFor(goos string, elem ...string) string {
	if len(elem) == 0 {
		return ""
	}
	parts := make([]string, len(elem))
	for i, e := range elem {
		parts[i] = cleanForRel(e, goos)
	}
	joined := path.Join(parts...)
	if IsWindows(goos) {
		volume := windowsVolume(parts[0])
		if volume != "" {
			prefix := parts[0][:len(volume)]
			firstRest := parts[0][len(volume):]
			rest := append([]string{firstRest}, parts[1:]...)
			joinedRest := path.Join(rest...)
			joined = prefix
			if joinedRest != "" && joinedRest != "." {
				joined += "/" + strings.TrimPrefix(joinedRest, "/")
			}
		}
		return strings.ReplaceAll(joined, "/", `\`)
	}
	return joined
}

func cleanForRel(p, goos string) string {
	p = Slash(CleanFor(p, goos))
	if goos == "windows" && len(p) >= 2 && p[1] == ':' {
		p = strings.ToUpper(p[:1]) + p[1:]
	}
	return p
}

func cleanWindows(p string) string {
	p = Slash(p)
	unc := strings.HasPrefix(p, "//")
	drive := ""
	if len(p) >= 2 && p[1] == ':' && isAlpha(p[0]) {
		drive = strings.ToUpper(p[:2])
		p = p[2:]
	}
	var cleaned string
	if unc {
		cleaned = path.Clean("/" + strings.TrimPrefix(p, "//"))
		cleaned = "/" + cleaned
	} else {
		cleaned = path.Clean(p)
		if cleaned == "." && drive != "" {
			cleaned = ""
		}
	}
	if drive != "" {
		cleaned = drive + cleaned
	}
	if unc && !strings.HasPrefix(cleaned, "//") {
		cleaned = "/" + cleaned
	}
	return strings.ReplaceAll(cleaned, "/", `\`)
}

func isWindowsAbs(p string) bool {
	p = Slash(p)
	if strings.HasPrefix(p, "//") {
		parts := strings.SplitN(strings.TrimPrefix(p, "//"), "/", 2)
		return len(parts) == 2 && parts[0] != "" && parts[1] != ""
	}
	return len(p) >= 3 && isAlpha(p[0]) && p[1] == ':' && p[2] == '/'
}

func windowsVolume(p string) string {
	p = Slash(p)
	if len(p) >= 2 && p[1] == ':' && isAlpha(p[0]) {
		return strings.ToLower(p[:2])
	}
	if strings.HasPrefix(p, "//") {
		parts := strings.SplitN(strings.TrimPrefix(p, "//"), "/", 3)
		if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
			return strings.ToLower("//" + parts[0] + "/" + parts[1])
		}
	}
	return ""
}

func isAlpha(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }

func expandEnv(s string, getenv func(string) string, windows bool) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case s[i] == '$':
			if i+1 < len(s) && s[i+1] == '{' {
				if end := strings.IndexByte(s[i+2:], '}'); end >= 0 {
					name := s[i+2 : i+2+end]
					if isEnvName(name) {
						b.WriteString(getenv(name))
						i += 3 + end
						continue
					}
				}
				b.WriteByte('$')
				i++
				continue
			}
			if i+1 < len(s) && isEnvStart(s[i+1]) {
				j := i + 2
				for j < len(s) && isEnvChar(s[j]) {
					j++
				}
				b.WriteString(getenv(s[i+1 : j]))
				i = j
				continue
			}
			b.WriteByte('$')
			i++
		case windows && s[i] == '%':
			if end := strings.IndexByte(s[i+1:], '%'); end >= 0 {
				name := s[i+1 : i+1+end]
				if isEnvName(name) {
					b.WriteString(getenv(name))
					i += 2 + end
					continue
				}
			}
			b.WriteByte('%')
			i++
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

func isEnvStart(b byte) bool { return b == '_' || isAlpha(b) }
func isEnvChar(b byte) bool  { return isEnvStart(b) || (b >= '0' && b <= '9') }

func isEnvName(name string) bool {
	if name == "" || !isEnvStart(name[0]) {
		return false
	}
	for i := 1; i < len(name); i++ {
		if !isEnvChar(name[i]) {
			return false
		}
	}
	return true
}

func homeFromEnv(goos string, getenv func(string) string) string {
	if IsWindows(goos) {
		if h := getenv("USERPROFILE"); h != "" {
			return h
		}
		if d, p := getenv("HOMEDRIVE"), getenv("HOMEPATH"); d != "" && p != "" {
			return d + p
		}
	}
	if h := getenv("HOME"); h != "" {
		return h
	}
	return defaultHome(goos)
}

func defaultHome(goos string) string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	if IsWindows(goos) {
		if h := os.Getenv("USERPROFILE"); h != "" {
			return h
		}
	}
	return os.Getenv("HOME")
}

func Within(p, ancestor string) bool {
	rel, err := filepath.Rel(ancestor, p)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func PathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(p)
	}
	return p
}

func SamePath(a, b string) bool {
	return PathKey(a) == PathKey(b)
}
