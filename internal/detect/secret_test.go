package detect

import "testing"

func TestSensitiveNames(t *testing.T) {
	cases := map[string]bool{
		".env":                true,
		".env.local":          true,
		"config/secrets.yaml": true,
		"credentials.json":    true,
		"id_rsa":              true,
		"server.pem":          true,
		"app.tfvars":          true,
		"main.go":             false,
		"secret_test.go":      false,
		"README.md":           false,
	}
	for name, want := range cases {
		if got := SecretFromName(name) != ""; got != want {
			t.Errorf("SecretFromName(%q) risk = %v, want %v", name, got, want)
		}
	}
}

func TestSensitiveContent(t *testing.T) {
	cases := map[string]bool{
		"-----BEGIN RSA PRIVATE KEY-----\n...":  true,
		"aws = AKIAIOSFODNN7EXAMPLE\n":          true,
		"token: ghp_abcdefghijklmnopqrstuvwxyz": true,
		"package main\n":                        false,
	}
	for content, want := range cases {
		if got := DetectSecret("main.txt", content) != ""; got != want {
			t.Errorf("DetectSecret(content=%q) risk = %v, want %v", content, got, want)
		}
	}
}

func TestPublicKeyAndTestNamesAreSafe(t *testing.T) {
	for _, name := range []string{"id_rsa.pub", "main_test.go", "notes.txt"} {
		if SecretFromName(name) != "" {
			t.Errorf("SecretFromName(%q) reported a risk", name)
		}
	}
}
