package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: #8811
func TestScanStartup(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("DESK_LOOP", "")
	t.Setenv("ASSAY_CELL", "")
	t.Setenv("DESK_TOOLS_DISABLED", "1")
	t.Setenv(deskkit.EnvUntrustscanCallout, "")
	t.Setenv("PATH", dir) // No external scanner. A scan still writes its rendering.

	for _, flag := range []string{"--help", "--version"} {
		if rc := run([]string{flag}); rc != deskkit.ExitOK {
			t.Fatalf("%s returned %d while disabled", flag, rc)
		}
	}

	const text = "sample text"
	name := filepath.Join(dir, "input.txt")
	if err := os.WriteFile(name, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = input
	t.Cleanup(func() { os.Stdin = old; _ = input.Close() })

	output := filepath.Join(dir, "rendered.txt")
	args := []string{"--input", "-", "--neutralized-out", output}
	if rc := run(args); rc != exitCNC {
		t.Fatalf("disabled scan returned %d, want could-not-check", rc)
	}
	if pos, err := input.Seek(0, io.SeekCurrent); err != nil || pos != 0 {
		t.Errorf("disabled scan moved stdin to %d (err %v)", pos, err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("disabled scan should leave output absent, got %v", err)
	}

	t.Setenv("DESK_TOOLS_DISABLED", "")
	if rc := run(args); rc != exitCNC {
		t.Fatalf("without an external scanner got %d, want could-not-check", rc)
	}
	if got, err := os.ReadFile(output); err != nil || !strings.Contains(string(got), text) {
		t.Fatalf("enabled scan did not render the input: %q (err %v)", got, err)
	}
}
