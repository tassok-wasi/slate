// Package lang maps source file names and extensions to human-readable
// language names and fenced-code-block identifiers.
package lang

import (
	"path/filepath"
	"sort"
	"strings"
)

// Language describes how a source file should be labelled in Markdown.
type Language struct {
	// Name is the display name, for example "C++" or "Python".
	Name string
	// ID is the fenced code block info string, for example "cpp" or "python".
	ID string
}

var byExtension = map[string]Language{
	".ada":          {"Ada", "ada"},
	".adb":          {"Ada", "ada"},
	".ads":          {"Ada", "ada"},
	".adoc":         {"AsciiDoc", "asciidoc"},
	".agda":         {"Agda", "agda"},
	".asm":          {"Assembly", "asm"},
	".astro":        {"Astro", "astro"},
	".awk":          {"AWK", "awk"},
	".bash":         {"Shell", "bash"},
	".bat":          {"Batch", "bat"},
	".bib":          {"BibTeX", "bibtex"},
	".bzl":          {"Starlark", "starlark"},
	".c":            {"C", "c"},
	".cbl":          {"COBOL", "cobol"},
	".cc":           {"C++", "cpp"},
	".cfg":          {"INI", "ini"},
	".clj":          {"Clojure", "clojure"},
	".cljc":         {"Clojure", "clojure"},
	".cljs":         {"Clojure", "clojure"},
	".cmake":        {"CMake", "cmake"},
	".cmd":          {"Batch", "bat"},
	".cob":          {"COBOL", "cobol"},
	".coffee":       {"CoffeeScript", "coffeescript"},
	".conf":         {"Configuration", "ini"},
	".cpp":          {"C++", "cpp"},
	".cr":           {"Crystal", "crystal"},
	".cs":           {"C#", "csharp"},
	".css":          {"CSS", "css"},
	".cxx":          {"C++", "cpp"},
	".d":            {"D", "d"},
	".dart":         {"Dart", "dart"},
	".dockerfile":   {"Dockerfile", "dockerfile"},
	".editorconfig": {"EditorConfig", "ini"},
	".ejs":          {"EJS", "html"},
	".el":           {"Emacs Lisp", "elisp"},
	".elm":          {"Elm", "elm"},
	".env":          {"Dotenv", "dotenv"},
	".erl":          {"Erlang", "erlang"},
	".ex":           {"Elixir", "elixir"},
	".exs":          {"Elixir", "elixir"},
	".f":            {"Fortran", "fortran"},
	".f03":          {"Fortran", "fortran"},
	".f08":          {"Fortran", "fortran"},
	".f77":          {"Fortran", "fortran"},
	".f90":          {"Fortran", "fortran"},
	".f95":          {"Fortran", "fortran"},
	".fish":         {"Fish", "fish"},
	".for":          {"Fortran", "fortran"},
	".fs":           {"F#", "fsharp"},
	".fsx":          {"F#", "fsharp"},
	".gemspec":      {"Ruby", "ruby"},
	".go":           {"Go", "go"},
	".gradle":       {"Groovy", "groovy"},
	".graphql":      {"GraphQL", "graphql"},
	".gql":          {"GraphQL", "graphql"},
	".groovy":       {"Groovy", "groovy"},
	".h":            {"C", "c"},
	".h++":          {"C++", "cpp"},
	".hh":           {"C++", "cpp"},
	".hpp":          {"C++", "cpp"},
	".hrl":          {"Erlang", "erlang"},
	".hs":           {"Haskell", "haskell"},
	".htm":          {"HTML", "html"},
	".html":         {"HTML", "html"},
	".hx":           {"Haxe", "haxe"},
	".hxx":          {"C++", "cpp"},
	".ini":          {"INI", "ini"},
	".ipynb":        {"Jupyter Notebook", "json"},
	".java":         {"Java", "java"},
	".jl":           {"Julia", "julia"},
	".js":           {"JavaScript", "javascript"},
	".json":         {"JSON", "json"},
	".json5":        {"JSON5", "json5"},
	".jsonc":        {"JSON with Comments", "jsonc"},
	".jsx":          {"JavaScript", "jsx"},
	".kt":           {"Kotlin", "kotlin"},
	".kts":          {"Kotlin", "kotlin"},
	".less":         {"Less", "less"},
	".lhs":          {"Haskell", "haskell"},
	".lisp":         {"Lisp", "lisp"},
	".lsp":          {"Lisp", "lisp"},
	".lua":          {"Lua", "lua"},
	".m":            {"Objective-C", "objectivec"},
	".mak":          {"Makefile", "makefile"},
	".markdown":     {"Markdown", "markdown"},
	".md":           {"Markdown", "markdown"},
	".mjs":          {"JavaScript", "javascript"},
	".mk":           {"Makefile", "makefile"},
	".ml":           {"OCaml", "ocaml"},
	".mli":          {"OCaml", "ocaml"},
	".mm":           {"Objective-C++", "objectivecpp"},
	".nim":          {"Nim", "nim"},
	".nix":          {"Nix", "nix"},
	".pas":          {"Pascal", "pascal"},
	".php":          {"PHP", "php"},
	".pl":           {"Perl", "perl"},
	".plist":        {"Property List", "xml"},
	".pm":           {"Perl", "perl"},
	".pp":           {"Pascal", "pascal"},
	".properties":   {"Properties", "properties"},
	".proto":        {"Protocol Buffers", "protobuf"},
	".ps1":          {"PowerShell", "powershell"},
	".psd1":         {"PowerShell", "powershell"},
	".psm1":         {"PowerShell", "powershell"},
	".purs":         {"PureScript", "purescript"},
	".py":           {"Python", "python"},
	".pyi":          {"Python", "python"},
	".pyw":          {"Python", "python"},
	".r":            {"R", "r"},
	".rake":         {"Ruby", "ruby"},
	".rb":           {"Ruby", "ruby"},
	".re":           {"Reason", "reason"},
	".rei":          {"Reason", "reason"},
	".rkt":          {"Racket", "racket"},
	".rs":           {"Rust", "rust"},
	".rst":          {"reStructuredText", "rst"},
	".s":            {"Assembly", "asm"},
	".sass":         {"Sass", "sass"},
	".scala":        {"Scala", "scala"},
	".scm":          {"Scheme", "scheme"},
	".scss":         {"SCSS", "scss"},
	".sh":           {"Shell", "bash"},
	".sol":          {"Solidity", "solidity"},
	".sql":          {"SQL", "sql"},
	".styl":         {"Stylus", "stylus"},
	".svelte":       {"Svelte", "svelte"},
	".sv":           {"SystemVerilog", "systemverilog"},
	".svg":          {"SVG", "xml"},
	".svh":          {"SystemVerilog", "systemverilog"},
	".swift":        {"Swift", "swift"},
	".tcl":          {"Tcl", "tcl"},
	".tex":          {"LaTeX", "latex"},
	".tf":           {"HCL", "hcl"},
	".tfvars":       {"HCL", "hcl"},
	".thrift":       {"Thrift", "thrift"},
	".toml":         {"TOML", "toml"},
	".ts":           {"TypeScript", "typescript"},
	".tsx":          {"TypeScript", "tsx"},
	".v":            {"Verilog", "verilog"},
	".vb":           {"Visual Basic", "vbnet"},
	".vhd":          {"VHDL", "vhdl"},
	".vhdl":         {"VHDL", "vhdl"},
	".vim":          {"Vim Script", "vim"},
	".vue":          {"Vue", "vue"},
	".xml":          {"XML", "xml"},
	".xsd":          {"XML Schema", "xml"},
	".xsl":          {"XSLT", "xml"},
	".xslt":         {"XSLT", "xml"},
	".xhtml":        {"HTML", "html"},
	".yaml":         {"YAML", "yaml"},
	".yml":          {"YAML", "yaml"},
	".zig":          {"Zig", "zig"},
}

var byName = map[string]Language{
	".bash_login":       {"Shell", "bash"},
	".bash_logout":      {"Shell", "bash"},
	".bash_profile":     {"Shell", "bash"},
	".bashrc":           {"Shell", "bash"},
	".profile":          {"Shell", "bash"},
	".zprofile":         {"Shell", "zsh"},
	".zshenv":           {"Shell", "zsh"},
	".zshrc":            {"Shell", "zsh"},
	"bashrc":            {"Shell", "bash"},
	"brewfile":          {"Ruby", "ruby"},
	"build":             {"Starlark", "starlark"},
	"cmakelists.txt":    {"CMake", "cmake"},
	"containerfile":     {"Dockerfile", "dockerfile"},
	"dockerfile":        {"Dockerfile", "dockerfile"},
	"fastfile":          {"Ruby", "ruby"},
	"gemfile":           {"Ruby", "ruby"},
	"gnumakefile":       {"Makefile", "makefile"},
	"jenkinsfile":       {"Groovy", "groovy"},
	"justfile":          {"Just", "just"},
	"snakefile":         {"Python", "python"},
	"sconstruct":        {"Python", "python"},
	"tiltfile":          {"Starlark", "starlark"},
	"makefile":          {"Makefile", "makefile"},
	"meson.build":       {"Meson", "meson"},
	"meson_options.txt": {"Meson", "meson"},
	"podfile":           {"Ruby", "ruby"},
	"procfile":          {"Procfile", "text"},
	"rakefile":          {"Ruby", "ruby"},
	"vagrantfile":       {"Ruby", "ruby"},
	"workspace":         {"Starlark", "starlark"},
	"zshrc":             {"Shell", "zsh"},
}

// Detect returns the language for a file name or path. Detection is
// case-insensitive for extensions and for known extensionless file names.
func Detect(name string) (Language, bool) {
	base := filepath.Base(name)
	lower := strings.ToLower(base)
	if l, ok := byName[lower]; ok {
		return l, true
	}
	switch {
	case strings.HasPrefix(lower, "dockerfile."):
		return Language{"Dockerfile", "dockerfile"}, true
	case strings.HasPrefix(lower, "makefile."):
		return Language{"Makefile", "makefile"}, true
	case strings.HasPrefix(lower, ".env."):
		return Language{"Dotenv", "dotenv"}, true
	}
	ext := strings.ToLower(filepath.Ext(base))
	if l, ok := byExtension[ext]; ok {
		return l, true
	}
	return Language{}, false
}

// Matches reports whether l matches a language name or fence identifier,
// case-insensitively.
func Matches(l Language, value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return false
	}
	return value == strings.ToLower(l.Name) || value == strings.ToLower(l.ID)
}

// Known reports whether value names any known language or fence identifier.
// It is used to reject typos in --lang early.
func Known(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return false
	}
	for _, l := range byExtension {
		if Matches(l, value) {
			return true
		}
	}
	for _, l := range byName {
		if Matches(l, value) {
			return true
		}
	}
	// Languages that are only produced by the prefix rules in Detect.
	for _, l := range []Language{
		{"Dockerfile", "dockerfile"},
		{"Makefile", "makefile"},
		{"Dotenv", "dotenv"},
	} {
		if Matches(l, value) {
			return true
		}
	}
	return false
}

// Extensions returns the sorted list of recognized extensions. It is useful
// for documentation and diagnostics.
func Extensions() []string {
	out := make([]string, 0, len(byExtension))
	for ext := range byExtension {
		out = append(out, ext)
	}
	sort.Strings(out)
	return out
}
