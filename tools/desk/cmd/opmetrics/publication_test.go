package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// regression: F-output-publication
func TestDayFilePublication(t *testing.T) {
	const date = "2026-07-22"
	root := t.TempDir()
	for _, schema := range []string{"initial", "replacement"} {
		path, data, err := WriteReport(root, date, Report{Schema: schema})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
			t.Fatalf("unexpected day file for %s: %v", schema, err)
		}
	}
	if _, _, err := WriteReport(root, "../other", Report{}); err == nil {
		t.Error("accepted invalid day")
	}
	for _, name := range []string{"docs", "docs/reports", "docs/reports/daily", "docs/reports/daily/" + date, "docs/reports/daily/" + date + "/opmetrics.json"} {
		t.Run(name, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			link := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(link, DayFilePath(root, date))
			if err != nil {
				t.Fatal(err)
			}
			target := outside
			if rel == "." {
				target = filepath.Join(outside, "report")
			}
			sentinel := filepath.Join(target, rel)
			if err := os.MkdirAll(filepath.Dir(sentinel), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(sentinel, []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Skip(err)
			}
			if _, _, err := WriteReport(root, date, Report{}); err == nil {
				t.Fatal("accepted link")
			}
			if got, err := os.ReadFile(sentinel); err != nil || string(got) != "original" {
				t.Fatalf("unexpected external file %q, %v", got, err)
			}
			if _, err := os.Readlink(link); err != nil {
				t.Fatal(err)
			}
		})
	}
}
