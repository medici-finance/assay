package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// instead is the host with another program where bash should be.
type instead struct {
	None
	program string
}

func (i instead) Exec(ctx context.Context, s Spec) Outcome {
	s.Argv = append([]string{i.program}, s.Argv[1:]...)
	return i.None.Exec(ctx, s)
}

// What ends before the check begins is no answer, neither for the work nor against it, whatever
// exit the check expects.
func TestEndedBeforeTheCheckBegan(t *testing.T) {
	rp := newRepo(t)
	rp.commit(map[string]string{"f": "x"})
	delivery := rp.commit(map[string]string{"g": "x"})
	for _, code := range []string{"0", "1", "127"} {
		launcher := filepath.Join(t.TempDir(), "launcher")
		// -p, or this bash would read what only the one of the check should.
		if err := os.WriteFile(launcher, []byte("#!/bin/bash -p\necho no bash behind this >&2; exit "+code+"\n"), 0o755); err != nil { //nolint:gosec // it is a program
			t.Fatal(err)
		}
		tool, _ := fakeTool(t, "echo no bash behind this >&2; exit "+code)
		for what, box := range map[string]Sandbox{"launcher": instead{program: launcher}, "container": Container{Tool: tool, Image: someImage}} {
			r := testRunner(t, rp)
			r.Lanes["host"] = Lane{Sandbox: box}
			r.Watch = func(o Observation) {
				if !strings.Contains(o.Why, "no bash behind this") {
					t.Errorf("%s does not say why: %s", what, o.Why)
				}
			}
			checks := []fact.Check{one("wants it", "host", "exit "+code, fact.Expect{Kind: "exit", Value: code}),
				one("wants another", "host", "exit 77", fact.Expect{Kind: "exit", Value: "77"})}
			e, err := r.Run(t.Context(), Request{Brief: "s/01", Checks: checks, Commit: delivery, Delivery: delivery, Base: []string{checks[0].ID, checks[1].ID}, By: verifier})
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range e.Run.Checks {
				if got.Result != fact.Unknown || got.Base != fact.Unknown || got.Exit != nil || got.Blocker == nil || got.Blocker.Kind != BlockEnvironment {
					t.Errorf("%s, exit %s, %s: %+v", what, code, got.ID, got)
				}
			}
		}
	}
	// The same exit is an answer once bash has begun.
	for run, want := range map[string]fact.Result{"exit 1": fact.Pass, "exit 2": fact.Fail} {
		if got, seen, _ := ask(t, testRunner(t, rp), delivery, one("1", "host", run, fact.Expect{Kind: "exit", Value: "1"})); got.Result != want {
			t.Errorf("%s: got %v (%s), want %v", run, got.Result, seen.Why, want)
		}
	}
}

// A way of starting that says itself that it could not blocks the check.
func TestCannotStart(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	run := func(argv0, dir string) Spec {
		return Spec{Argv: []string{argv0, "-c", "exit 0"}, Dir: dir, Env: []string{"PATH=/usr/bin:/bin"}}
	}
	refuse := func(t *testing.T, box Sandbox) {
		for what, s := range map[string]Spec{"no shell": run(gone, "/"), "no folder": run(shell, gone)} {
			if o := box.Exec(t.Context(), s); o.Blocked == nil || o.Exit != -1 {
				t.Errorf("%s: %+v", what, o)
			}
		}
	}
	t.Run("none", func(t *testing.T) {
		refuse(t, None{})
		if o := (None{}).Exec(t.Context(), run(shell, "/")); o.Blocked != nil || o.Exit != 0 {
			t.Errorf("%+v", o)
		}
	})
	t.Run("container", func(t *testing.T) {
		if o := (Container{Tool: gone, Image: someImage}).Exec(t.Context(), run(shell, "/")); o.Blocked == nil {
			t.Errorf("%+v", o)
		}
	})
	t.Run("netns", func(t *testing.T) {
		needNetns(t)
		refuse(t, Netns{})
	})
}
