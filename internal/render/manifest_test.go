package render

import (
	"encoding/json"
	"testing"

	"github.com/tassok-wasi/slate/internal/detect"
	"github.com/tassok-wasi/slate/internal/scan"
)

func TestBuild(t *testing.T) {
	result := &scan.Result{
		BaseKind:   "git",
		ReportBase: "/repo",
		WorkDir:    "/repo/pkg",
		GitRoot:    "/repo",
		InGit:      true,
		Warnings:   []string{"cannot read x"},
		Files: []scan.File{
			{
				RelPath:  "pkg/main.go",
				Language: detect.Language{Name: "Go", ID: "go"},
				Size:     12,
				Lines:    3,
				SHA256:   "abc",
				Content:  "package pkg\n",
				Secret:   "credential file name",
			},
		},
		Skipped: []scan.Skip{
			{RelPath: "pkg/bin.go", Reason: scan.SkipBinary, Size: 9},
		},
	}
	data, err := Build(result, "1.2.3", "consolidated", scan.Options{
		Depth:    -1,
		TestMode: scan.ExcludeTests,
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, data)
	}
	if doc.Tool != "slate" || doc.Version != "1.2.3" || !doc.InGit || doc.PathBase != "git" {
		t.Errorf("header = %+v", doc)
	}
	if doc.Totals.Files != 1 || doc.Totals.Bytes != 12 || doc.Totals.Lines != 3 {
		t.Errorf("totals = %+v", doc.Totals)
	}
	if doc.Totals.SecretRiskFiles != 1 || doc.Totals.Skipped != 1 || doc.Totals.Warnings != 1 {
		t.Errorf("totals = %+v", doc.Totals)
	}
	if len(doc.Files) != 1 || doc.Files[0].SHA256 != "abc" || doc.Files[0].Secret == "" {
		t.Errorf("files = %+v", doc.Files)
	}
	if len(doc.Skipped) != 1 || doc.Skipped[0].Reason != "binary" {
		t.Errorf("skipped = %+v", doc.Skipped)
	}
}
