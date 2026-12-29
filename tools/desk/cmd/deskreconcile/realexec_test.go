package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// regression: #1515
func TestRealExecReadsTheAnswerOnly(t *testing.T) {
	bin := t.TempDir()
	put := func(body string) {
		if err := os.WriteFile(filepath.Join(bin, "statusgen"), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	put(`echo "reconcile: a notice" >&2; echo '{"applied":[{"id":"s/1"}]}'`)
	out, err := RealExec(bin, "statusgen", "reconcile")
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := parseApplied(out); err != nil || len(rows) != 1 {
		t.Errorf("a notice on stderr came into the answer: %v, %v", rows, err)
	}
	put("echo the reason >&2; exit 2")
	if _, err := RealExec(bin, "statusgen", "reconcile"); err == nil || !strings.Contains(err.Error(), "the reason") {
		t.Errorf("the reason of a failure is lost: %v", err)
	}
}
