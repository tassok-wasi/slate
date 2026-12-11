package lang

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
		got, ok := Detect(name)
		if !ok {
			t.Errorf("Detect(%q) failed", name)
			continue
		}
		if got.Name != want.name || got.ID != want.id {
			t.Errorf("Detect(%q) = %+v, want name=%q id=%q", name, got, want.name, want.id)
		}
	}
}

func TestDetectUnknown(t *testing.T) {
	for _, name := range []string{"notes.txt", "image.png", "archive.zip", "noextension"} {
		if l, ok := Detect(name); ok {
			t.Errorf("Detect(%q) = %+v, want unknown", name, l)
		}
	}
}

func TestDetectCaseInsensitiveExtension(t *testing.T) {
	for _, name := range []string{"main.GO", "Main.Py", "App.JS"} {
		if _, ok := Detect(name); !ok {
			t.Errorf("Detect(%q) failed", name)
		}
	}
}

func TestExtensionsList(t *testing.T) {
	exts := Extensions()
	if len(exts) < 50 {
		t.Errorf("only %d extensions recognized", len(exts))
	}
}

func TestMatchesAndKnown(t *testing.T) {
	goLang, _ := Detect("main.go")
	for _, value := range []string{"go", "Go", " GO "} {
		if !Matches(goLang, value) {
			t.Errorf("Matches(Go, %q) = false", value)
		}
	}
	if Matches(goLang, "python") {
		t.Error("Matches accepted a different language")
	}
	for _, value := range []string{"go", "c++", "typescript", "dotenv", "makefile", "tsx"} {
		if !Known(value) {
			t.Errorf("Known(%q) = false", value)
		}
	}
	for _, value := range []string{"", "golang", "not-a-language"} {
		if Known(value) {
			t.Errorf("Known(%q) = true", value)
		}
	}
}
