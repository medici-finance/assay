package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskfilestub"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/loopengine"
)

// The child runs the test binary as deskfile. Copy the body before the caller
// removes it, then return the requested deskfile result without a forge.
func TestMain(m *testing.M) {
	if name := filepath.Base(os.Args[0]); name == "deskfile" || name == "deskfile.exe" {
		label := slices.Index(os.Args, "--label")
		if label < 0 || label+1 == len(os.Args) || os.Args[label+1] != "help wanted" {
			os.Exit(1)
		}
		i := slices.Index(os.Args, "--body-file")
		if i < 0 || i+1 == len(os.Args) {
			os.Exit(1)
		}
		body, err := os.ReadFile(os.Args[i+1])
		if err != nil || os.WriteFile(os.Getenv("TIMEOUT_CAPTURE"), body, 0o600) != nil {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, os.Getenv("TIMEOUT_MESSAGE"))
		rc, err := strconv.Atoi(os.Getenv("TIMEOUT_EXIT"))
		if err != nil {
			os.Exit(1)
		}
		os.Exit(rc)
	}
	os.Exit(deskfilestub.Run(m))
}

// regression: #8720
func TestBlockedTimeoutFiling(t *testing.T) {
	dir := t.TempDir()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "deskfile"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.Link(bin, filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	claim := heartbeatDeadClaim()
	dup := deskkit.DedupeRefusalPrefix + `42 "desksupervise: x--01 blocked-timeout (wall-cap exceeded)" (score 1.00). Attach your observation there instead:`
	other := deskkit.DedupeRefusalPrefix + `43 "desksupervise: x--02 blocked-timeout (wall-cap exceeded)" (score 0.80). Attach your observation there instead:`
	for _, tc := range []struct {
		name      string
		code      int
		message   string
		wantError bool
	}{
		{"filed", 0, "created", false},
		{"duplicate", 5, "NOTICE: budget check\n" + dup, false},
		{"different claim", 5, other, true},
		{"different top match", 5, other + "\n" + dup, true},
		{"incomplete duplicate", 5, deskkit.DedupeRefusalPrefix + "42", true},
		{"invalid issue number", 5, strings.Replace(dup, "#42", "#?", 1), true},
		{"budget", 5, "refused: filing budget exhausted", true},
		{"evidence", 5, "refused: missing evidence", true},
		{"quoted", 5, "refused: unsupported title containing " + dup, true},
		{"second line", 5, "refused: filing budget exhausted\n" + dup, true},
		{"unavailable", 6, dup, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bodyPath := filepath.Join(t.TempDir(), "body.md")
			t.Setenv("TIMEOUT_CAPTURE", bodyPath)
			t.Setenv("TIMEOUT_MESSAGE", tc.message)
			t.Setenv("TIMEOUT_EXIT", strconv.Itoa(tc.code))
			err := doFileBlockedTimeout(claim)
			if tc.wantError {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != tc.code || !strings.Contains(err.Error(), tc.message) {
					t.Errorf("expected deskfile exit %d and diagnostic %q, got %v", tc.code, tc.message, err)
				}
			} else if err != nil {
				t.Errorf("filing should be settled: %v", err)
			}
			body, readErr := os.ReadFile(bodyPath)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if tc.name == "filed" {
				want := "### Evidence\n\n```\ndesksupervise tick --repo " + deskkit.ShellSingleQuote(claim.Repo) + " --dry-run\n" + claim.Key + "  OVER-WALL-CAP\n```"
				if !strings.Contains(string(body), want) || !strings.Contains(string(body), claim.Item) || !strings.Contains(string(body), claim.DispatchedAt) {
					t.Errorf("missing fenced timeout evidence or claim context: %s", body)
				}
			}
		})
	}
	t.Run("dry-run", func(t *testing.T) {
		file := func(claimRecord) error { t.Fatal("dry-run attempted a filing"); return nil }
		if _, err := runAction(claim, loopengine.BlockedStartToClose, true, nil, file, noopArm, "test"); err != nil {
			t.Fatal(err)
		}
	})
}
