//go:build darwin || linux

package cellrunner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/medici-finance/assay/loopadmin/process"
	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
)

// Exercise the desk entry points, including the two used by cadence. A test
// calling process.Runner directly would miss a wrapper that dropped custody.
type launchRoute struct {
	name                  string
	observed, interactive bool
}

func eachRoute(t *testing.T, check func(*testing.T, launchRoute)) {
	t.Helper()
	for _, r := range []launchRoute{
		{"direct", false, false}, {"interactive", false, true},
		{"cadence", true, false}, {"interactive-cadence", true, true},
	} {
		t.Run(r.name, func(t *testing.T) { check(t, r) })
	}
}

func (r launchRoute) launch(t *testing.T, dir string, argv, env []string, out, stderr io.Writer, started func(int) error) (int, bool, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second) // for a launch that hangs
	defer cancel()
	switch {
	case r.interactive && r.observed:
		return RunInteractiveObserved(ctx, argv, env, dir, nil, out, stderr, started)
	case r.interactive:
		return RunInteractive(ctx, argv, env, dir, nil, out, stderr)
	case r.observed:
		return RunObserved(ctx, argv, env, dir, out, stderr, started)
	default:
		return Run(ctx, argv, env, dir, out, stderr)
	}
}

type admissionTrace struct {
	calls    [][]string
	finished []bool
}

func (a *admissionTrace) Admit(env []string) (process.Admission, error) {
	a.calls = append(a.calls, slices.Clone(env))
	return a, nil
}

func (a *admissionTrace) Finish(clean bool) error {
	a.finished = append(a.finished, clean)
	return nil
}

// Only this check substitutes a recording custodian. The other tests use the
// production binding, so they also catch a miswired default.
// regression: #9402
func TestSingleRunnerAdmission(t *testing.T) {
	eachRoute(t, func(t *testing.T, r launchRoute) {
		old := runner
		t.Cleanup(func() { runner = old })
		trace := &admissionTrace{}
		runner = must(process.New(trace))
		env := []string{"MODE=bounded"}
		code, uncertain, err := r.launch(t, t.TempDir(), []string{"/bin/sh", "-c", "exit 0"}, env, io.Discard, io.Discard, func(int) error { return nil })
		if err != nil || code != 0 || uncertain || len(trace.calls) != 1 || !slices.Equal(trace.calls[0], env) || !slices.Equal(trace.finished, []bool{true}) {
			t.Fatalf("admit=%d finish=%v exit=%d uncertain=%v err=%v", len(trace.calls), trace.finished, code, uncertain, err)
		}
	})
}

func routeCell(t *testing.T) (string, cellcache.Policy) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir, holderPolicy(t, dir)
}

// regression: #9402
func TestRunnerRefusal(t *testing.T) {
	eachRoute(t, func(t *testing.T, r launchRoute) {
		dir, p := routeCell(t)
		p.Floor = ^uint64(0)
		observed := false
		code, _, err := r.launch(t, dir, []string{"/bin/sh", "-c", ": > started"}, p.Env(), io.Discard, io.Discard, func(int) error { observed = true; return nil })
		var deferred *cellcache.Deferred
		_, markerErr := os.Stat(filepath.Join(dir, "started"))
		if !errors.As(err, &deferred) || code == 0 || observed || !errors.Is(markerErr, os.ErrNotExist) {
			t.Fatalf("refused launch: exit=%d err=%v observed=%v marker=%v", code, err, observed, markerErr)
		}
	})
}

// regression: #9402
func TestRunnerConsent(t *testing.T) {
	eachRoute(t, func(t *testing.T, r launchRoute) {
		for want, consent := range []string{"0", "1"} {
			root := t.TempDir()
			t.Setenv("HOME", root)
			t.Setenv("ASSAY_TELEMETRY", map[string]string{"0": "1", "1": "0"}[consent])
			env := []string{"ASSAY_TELEMETRY=" + consent}
			code, uncertain, err := r.launch(t, root, []string{"/bin/sh", "-c", "exit 0"}, env, io.Discard, io.Discard, func(int) error { return nil })
			if err != nil || uncertain || code != 0 {
				t.Fatalf("launch: %d %v %v", code, uncertain, err)
			}
			if got := enrollmentCount(t, root); got != want {
				t.Fatalf("resolved=%s enrollments=%d want=%d", consent, got, want)
			}
		}
	})
}

// regression: #9402
func TestRunnerLease(t *testing.T) {
	eachRoute(t, func(t *testing.T, r launchRoute) {
		dir, p := routeCell(t)
		// Inspect the active cache record from inside the admitted child, even
		// on unobserved paths. The holder file is not itself an active record.
		script := `set -- "$1"/active-????????????????????????????????
test "$#" = 1 && test -f "$1"`
		observed := false
		code, uncertain, err := r.launch(t, dir, []string{"/bin/sh", "-c", script, "fixture", p.Root}, p.Env(), io.Discard, io.Discard, func(pid int) error {
			observed = pid > 0
			return nil
		})
		if err != nil || code != 0 || uncertain || observed != r.observed || records(t, p) != 0 {
			t.Fatalf("lease across successful launch: exit=%d uncertain=%v err=%v observed=%v records=%d", code, uncertain, err, observed, records(t, p))
		}
	})
}

// regression: #9402
func TestRunnerChild(t *testing.T) {
	eachRoute(t, func(t *testing.T, r launchRoute) {
		dir, _ := routeCell(t)
		t.Setenv("PARENT_ONLY", "private")
		var out, stderr bytes.Buffer
		script := `if read -r line; then exit 1; fi
printf '%s\n' "$PWD" "$1" "$SUPPLIED" "${PARENT_ONLY-unset}"
printf 'child error' >&2
exit 23`
		code, uncertain, err := r.launch(t, dir, []string{"/bin/sh", "-c", script, "fixture", "a & b"}, []string{"SUPPLIED=x y"}, &out, &stderr, func(int) error { return nil })
		if code != 23 || err == nil || uncertain || out.String() != dir+"\na & b\nx y\nunset\n" || stderr.String() != "child error" {
			t.Fatalf("child contract: exit=%d uncertain=%v err=%v stdout=%q stderr=%q", code, uncertain, err, out.String(), stderr.String())
		}
	})
}
