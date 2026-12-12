package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: F-output-publication
func TestReviewObservationPrivateAtomicOutput(t *testing.T) {
	for _, verb := range []string{"prs", "review-queue"} {
		t.Run(verb, func(t *testing.T) {
			r := cliRecord(t)
			code, stdout, stderr := r.exec("scratch")
			if code != 0 || r.calls != 0 {
				t.Fatalf("scratch: %d %s", code, stderr)
			}
			dir := strings.TrimSpace(stdout)
			out := filepath.Join(dir, "report.json")
			if code, _, stderr := r.exec(verb, "--out", out); code != 0 {
				t.Fatalf("fresh file: %d %s", code, stderr)
			}
			info, err := os.Lstat(out)
			if err != nil || !info.Mode().IsRegular() {
				t.Fatalf("missing regular output: %v", err)
			}
			if err := deskkit.VerifyCustodyOwnerOnly(out, info); err != nil {
				t.Fatalf("artifact not a private regular file: %v", err)
			}
			if err := os.WriteFile(out, []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(t.TempDir(), "other")
			for _, path := range []string{out, outside, filepath.Join(dir, "sub", "other")} {
				if code, _, _ := r.exec(verb, "--out", path); code == 0 {
					t.Fatalf("accepted %s", path)
				}
			}
			if _, err := os.Lstat(outside); !os.IsNotExist(err) {
				t.Fatalf("unexpected file outside scratch: %v", err)
			}
			if err := writeReviewObservation(filepath.Join(dir, "bad"), make(chan int)); err == nil {
				t.Fatal("encoding error ignored")
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
				t.Fatalf("unexpected partials: %v %v", entries, err)
			}
			if b, err := os.ReadFile(out); err != nil || string(b) != "original" {
				t.Fatalf("changed existing file: %q %v", b, err)
			}
			if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(dir, "linked")
			if err := os.Symlink(outside, link); err != nil {
				t.Skip(err)
			}
			if code, _, _ := r.exec(verb, "--out", link); code == 0 {
				t.Fatal("accepted linked destination")
			}
			if _, err := os.Readlink(link); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(outside); err != nil || string(b) != "keep" {
				t.Fatalf("changed external target: %q %v", b, err)
			}
			if err := os.Rename(dir, dir+".old"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Dir(outside), dir); err != nil {
				t.Fatal(err)
			}
			if code, _, _ := r.exec(verb, "--out", out); code == 0 {
				t.Fatal("accepted linked scratch")
			}
		})
	}
}

// regression: F-output-publication
func TestBoardPreservesExistingFile(t *testing.T) {
	for _, verb := range []string{"prs", "review-queue"} {
		t.Run(verb, func(t *testing.T) {
			r := cliRecord(t)
			out := filepath.Join(t.TempDir(), "report")
			if err := os.WriteFile(out, []byte("prior"), 0o600); err != nil {
				t.Fatal(err)
			}
			if code, _, _ := r.exec(verb, "--out", out); code == 0 {
				t.Error("accepted an existing output file")
			}
			if got, err := os.ReadFile(out); err != nil || string(got) != "prior" {
				t.Errorf("did not preserve previous output: %v", err)
			}
		})
	}
}
