package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// sgCLIRoot copies the gate's good fixture into a temporary root as
// spec/workflow-patterns/<name>-v1.yaml and returns the root and the file's digest.
func sgCLIRoot(t *testing.T, name string) (string, string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "deskkit", "testdata", "signalgate", "good-signal.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "spec", "workflow-patterns")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+"-v1.yaml"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	s := sha256.Sum256(b)
	return root, hex.EncodeToString(s[:])
}

// sgCLI runs deskdispatch through the real parser and executeMode, and reports the exit code,
// stdout and whether a verdict was decided.
func sgCLI(args ...string) (int, string, bool) {
	decided := false
	env := dispatchCLI{handle: func(mode string, o dispatchOpts, override string) error {
		decided = true
		return executeMode(mode, o, override)
	}}
	var out, errs bytes.Buffer
	code := parseDispatchCLI(args, env, cli.IO{Out: &out, Err: &errs})
	return code, out.String(), decided
}

// regression: #5147 — only an admit exits 0.
func TestSignalGateCLI(t *testing.T) {
	root, digest := sgCLIRoot(t, "signal-example")
	base := func(extra ...string) []string {
		a := []string{"--signal-gate", "--root", root, "--pattern", "signal-example", "--class", "example-gate-red",
			"--trigger", "push", "--ref", "refs/heads/main", "--node", "judge", "--pattern-sha256", digest,
			"--liveness", "live", "--liveness-source", "example-org/example-app#ci-main"}
		return append(a, extra...)
	}
	set := func(args []string, flag, value string) []string {
		out := append([]string(nil), args...)
		for i := range out {
			if out[i] == flag {
				out[i+1] = value
				return out
			}
		}
		t.Fatalf("no flag %s", flag)
		return nil
	}
	drop := func(args []string, flag string, withValue bool) []string {
		var out []string
		for i := 0; i < len(args); i++ {
			if args[i] == flag {
				if withValue {
					i++
				}
				continue
			}
			out = append(out, args[i])
		}
		return out
	}

	// Admit, with the record on stdout.
	code, out, decided := sgCLI(base("--json")...)
	if code != deskkit.ExitOK || !decided {
		t.Fatalf("admit: exit %d decided=%v: %s", code, decided, out)
	}
	var rec deskkit.SignalVerdict
	if err := json.Unmarshal([]byte(out), &rec); err != nil {
		t.Fatalf("admit record: %v: %s", err, out)
	}
	if rec.Verdict != deskkit.SignalAdmit || rec.Pattern != "signal-example" || rec.Version != 1 || rec.Digest != digest ||
		rec.Class != "example-gate-red" || rec.Node != "judge" || rec.Exit != "judge" || rec.Origin.Trigger != "push" || rec.Origin.Ref != "refs/heads/main" {
		t.Errorf("admit record = %+v", rec)
	}

	missingRoot := t.TempDir()
	mismatchRoot, mismatchDigest := sgCLIRoot(t, "other-name")
	cases := []struct {
		label  string
		args   []string
		code   int
		reason string
	}{
		{"mechanical culprit at its exit", base("--culprit-class", "mechanical", "--node", "propose"), deskkit.ExitOK, ""},
		{"refused trigger", set(base(), "--trigger", "pull_request"), deskkit.ExitRefused, deskkit.SignalReasonAdmissionTrigger},
		{"refused ref", set(base(), "--ref", "refs/tags/main"), deskkit.ExitRefused, deskkit.SignalReasonAdmissionRef},
		{"off route", set(base(), "--node", "propose"), deskkit.ExitRefused, deskkit.SignalReasonRouteOff},
		{"dead source", set(base(), "--liveness", "dead"), deskkit.ExitUnverifiable, deskkit.SignalReasonLivenessDead},
		{"no liveness", drop(drop(base(), "--liveness", true), "--liveness-source", true), deskkit.ExitUnverifiable, deskkit.SignalReasonLivenessUnchecked},
		{"missing pattern", set(base(), "--root", missingRoot), deskkit.ExitUnverifiable, deskkit.SignalReasonPatternUnreadable},
		{"path-separator name", set(base(), "--pattern", "../signal-example"), deskkit.ExitRefused, deskkit.SignalReasonPatternInvalid},
		{"nested name", set(base(), "--pattern", "sub/signal-example"), deskkit.ExitRefused, deskkit.SignalReasonPatternInvalid},
		{"pattern: mismatch", set(set(set(base(), "--root", mismatchRoot), "--pattern", "other-name"), "--pattern-sha256", mismatchDigest), deskkit.ExitRefused, deskkit.SignalReasonPatternInvalid},
		{"absent digest", drop(base(), "--pattern-sha256", true), deskkit.ExitRefused, deskkit.SignalReasonPatternRevision},
		{"absent digest, missing pattern", drop(set(base(), "--root", missingRoot), "--pattern-sha256", true), deskkit.ExitRefused, deskkit.SignalReasonPatternRevision},
		{"absent digest, path-separator name", drop(set(base(), "--pattern", "../signal-example"), "--pattern-sha256", true), deskkit.ExitRefused, deskkit.SignalReasonPatternRevision},
		{"differing digest", set(base(), "--pattern-sha256", strings.Repeat("0", 64)), deskkit.ExitRefused, deskkit.SignalReasonPatternRevision},
	}
	for _, c := range cases {
		code, out, decided := sgCLI(append(c.args, "--json")...)
		if code != c.code || !decided {
			t.Errorf("%s: exit %d decided=%v, want %d: %s", c.label, code, decided, c.code, out)
			continue
		}
		var rec deskkit.SignalVerdict
		if err := json.Unmarshal([]byte(out), &rec); err != nil || rec.Reason != c.reason {
			t.Errorf("%s: reason %q (%v), want %q: %s", c.label, rec.Reason, err, c.reason, out)
		}
	}

	// A missing required flag or an unknown flag is a usage error: nonzero, no verdict.
	for _, flag := range signalGateRequired {
		code, out, decided := sgCLI(drop(base(), "--"+flag, true)...)
		if code == deskkit.ExitOK || decided || strings.Contains(out, "signal-gate:") {
			t.Errorf("without --%s: exit %d decided=%v: %s", flag, code, decided, out)
		}
	}
	for _, extra := range [][]string{{"--unknown-flag"}, {"--dry-run"}, {"positional"}} {
		code, out, decided := sgCLI(base(extra...)...)
		if code == deskkit.ExitOK || decided || strings.Contains(out, "signal-gate:") {
			t.Errorf("with %v: exit %d decided=%v: %s", extra, code, decided, out)
		}
	}
	// The plain record names the verdict and reason.
	if code, out, _ := sgCLI(set(base(), "--node", "propose")...); code != deskkit.ExitRefused || !strings.Contains(out, "signal-gate: refuse reason=route-off") {
		t.Errorf("plain refuse: exit %d: %s", code, out)
	}
	// An admit whose record cannot be written holds: the caller never saw it.
	for _, extra := range [][]string{nil, {"--json"}} {
		env := dispatchCLI{handle: func(mode string, o dispatchOpts, override string) error {
			return executeMode(mode, o, override)
		}}
		var errs bytes.Buffer
		if code := parseDispatchCLI(base(extra...), env, cli.IO{Out: sgFailWriter{}, Err: &errs}); code != deskkit.ExitUnverifiable {
			t.Errorf("unwritable record %v: exit %d, want %d: %s", extra, code, deskkit.ExitUnverifiable, errs.String())
		}
	}
}

type sgFailWriter struct{}

func (sgFailWriter) Write([]byte) (int, error) { return 0, errors.New("write refused") }
