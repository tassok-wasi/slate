package detect

import "testing"

func TestDetectCommonLanguages(t *testing.T) {
	cases := map[string]struct {
		name string
		id   string
	}{
		"main.go":        {"Go", "go"},
		"lib.rs":         {"Rust", "rust"},
		"script.py":      {"Python", "python"},
		"app.tsx":        {"TypeScript", "tsx"},
		"Component.vue":  {"Vue", "vue"},
		"Main.java":      {"Java", "java"},
		"kernel.c":       {"C", "c"},
		"kernel.h":       {"C", "c"},
		"engine.cpp":     {"C++", "cpp"},
		"engine.hpp":     {"C++", "cpp"},
		"service.cs":     {"C#", "csharp"},
		"index.html":     {"HTML", "html"},
		"style.scss":     {"SCSS", "scss"},
		"query.sql":      {"SQL", "sql"},
		"schema.graphql": {"GraphQL", "graphql"},
		"API.PROTO":      {"Protocol Buffers", "protobuf"},
		"Dockerfile":     {"Dockerfile", "dockerfile"},
		"Dockerfile.dev": {"Dockerfile", "dockerfile"},
		"Makefile":       {"Makefile", "makefile"},
		"CMakeLists.txt": {"CMake", "cmake"},
		"Rakefile":       {"Ruby", "ruby"},
		".bashrc":        {"Shell", "bash"},
		".zshrc":         {"Shell", "zsh"},
		".env.local":     {"Dotenv", "dotenv"},
		"README.md":      {"Markdown", "markdown"},
	}
	for name, want := range cases {
		got, ok := DetectLanguage(name)
		if !ok {
			t.Errorf("DetectLanguage(%q) failed", name)
			continue
		}
		if got.Name != want.name || got.ID != want.id {
			t.Errorf("DetectLanguage(%q) = %+v, want name=%q id=%q", name, got, want.name, want.id)
		}
	}
}

func TestDetectUnknown(t *testing.T) {
	for _, name := range []string{"notes.txt", "image.png", "archive.zip", "noextension"} {
		if l, ok := DetectLanguage(name); ok {
			t.Errorf("DetectLanguage(%q) = %+v, want unknown", name, l)
		}
	}
}

func TestDetectCaseInsensitiveExtension(t *testing.T) {
	for _, name := range []string{"main.GO", "Main.Py", "App.JS"} {
		if _, ok := DetectLanguage(name); !ok {
			t.Errorf("DetectLanguage(%q) failed", name)
		}
	}
}

func TestExtensionsList(t *testing.T) {
	exts := LanguageExtensions()
	if len(exts) < 50 {
		t.Errorf("only %d extensions recognized", len(exts))
	}
}

func TestMatchesAndKnown(t *testing.T) {
	goLang, _ := DetectLanguage("main.go")
	for _, value := range []string{"go", "Go", " GO "} {
		if !MatchesLanguage(goLang, value) {
			t.Errorf("MatchesLanguage(Go, %q) = false", value)
		}
	}
	if MatchesLanguage(goLang, "python") {
		t.Error("MatchesLanguage accepted a different language")
	}
	for _, value := range []string{"go", "c++", "typescript", "dotenv", "makefile", "tsx"} {
		if !KnownLanguage(value) {
			t.Errorf("KnownLanguage(%q) = false", value)
		}
	}
	for _, value := range []string{"", "golang", "not-a-language"} {
		if KnownLanguage(value) {
			t.Errorf("KnownLanguage(%q) = true", value)
		}
	}
}
