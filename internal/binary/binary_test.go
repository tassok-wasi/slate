package binary

import (
	"strings"
	"testing"
)

func TestIsBinary(t *testing.T) {
	if IsBinary([]byte("package main\n\nfunc main() {}\n")) {
		t.Error("valid UTF-8 source was classified as binary")
	}
	if !IsBinary([]byte("hello\x00world")) {
		t.Error("NUL-containing data was not classified as binary")
	}
	if !IsBinary([]byte{0x7f, 0x01, 0x02, 0x03, 0x04}) {
		t.Error("control-heavy data was not classified as binary")
	}
	if !IsBinary([]byte{0xff, 0xfe, 0xfd}) {
		t.Error("invalid UTF-8 was not classified as binary")
	}
	late := append([]byte(strings.Repeat("a", 9000)), 0)
	if !IsBinary(late) {
		t.Error("NUL after the old sample boundary was not detected")
	}
	if IsBinary(nil) {
		t.Error("empty data was classified as binary")
	}
}

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"0":     0,
		"1024":  1024,
		"1KB":   1000,
		"1KiB":  1024,
		"2MiB":  2 << 20,
		"1.5MB": 1500000,
		"1 GiB": 1 << 30,
		"512 B": 512,
	}
	for input, want := range cases {
		got, err := ParseSize(input)
		if err != nil {
			t.Fatalf("ParseSize(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("ParseSize(%q) = %d, want %d", input, got, want)
		}
	}
	for _, invalid := range []string{"", "abc", "-1", "1XB"} {
		if _, err := ParseSize(invalid); err == nil {
			t.Errorf("ParseSize(%q) unexpectedly succeeded", invalid)
		}
	}
}

func TestFormatSize(t *testing.T) {
	if got := FormatSize(512); got != "512 B" {
		t.Errorf("FormatSize(512) = %q", got)
	}
	if got := FormatSize(2048); got != "2.0 KiB" {
		t.Errorf("FormatSize(2048) = %q", got)
	}
}
