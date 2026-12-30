package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestExitCodeSaysWhetherEverythingWasCaught runs real sweeps: a healthy run ends with 0 only
// when every mutation of the run was caught. Otherwise the whole report is on stderr as well.
func TestExitCodeSaysWhetherEverythingWasCaught(t *testing.T) {
	caught := Mutation{Name: "is-caught", File: "p.txt", Old: "answer=42", New: "answer=43"}
	survives := Mutation{Name: "survives", File: "p.txt", Old: "note", New: "other"}
	stale := Mutation{Name: "stale", File: "p.txt", Old: "gone", New: "x"}
	for name, c := range map[string]struct {
		test  string
		ms    []Mutation
		extra []string
		code  int
		open  []string
	}{
		"all caught":              {ms: []Mutation{caught}},
		"no mutations":            {},
		"not caught":              {ms: []Mutation{caught, survives}, code: 3, open: []string{"NOT_CAUGHT survives"}},
		"not planted":             {ms: []Mutation{stale, caught}, code: 3, open: []string{"COULD_NOT_MUTATE stale"}},
		"both, two at a time":     {ms: []Mutation{survives, caught, stale}, extra: []string{"-j", "2"}, code: 3, open: []string{"NOT_CAUGHT survives", "COULD_NOT_MUTATE stale"}},
		"a shard that has it":     {ms: []Mutation{caught, survives}, extra: []string{"-shard", "1/2"}, code: 3, open: []string{"NOT_CAUGHT survives"}},
		"a shard that has not":    {ms: []Mutation{caught, survives}, extra: []string{"-shard", "0/2"}},
		"a broken harness is not": {test: "false", ms: []Mutation{survives}, code: 2},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "p.txt"), []byte("answer=42\nnote\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if c.test == "" {
				c.test = "grep -q answer=42 p.txt"
			}
			raw, err := json.Marshal(spec{Root: root, Test: c.test, Control: caught, Mutations: c.ms})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "spec.json")
			if err := os.WriteFile(path, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			if code := run(append([]string{"-spec", path}, c.extra...), &out, &errOut); code != c.code {
				t.Errorf("exit %d, want %d\n%s%s", code, c.code, out.String(), errOut.String())
			}
			if c.code != 2 && strings.Count(out.String(), "Totals: ") != 1 {
				t.Errorf("no full report:\n%s", out.String())
			}
			_, again, _ := strings.Cut(errOut.String(), "The report again:\n")
			if c.code == 3 && again != out.String() || c.code != 3 && again != "" {
				t.Errorf("stdout:\n%s\nthe report on stderr:\n%s", out.String(), again)
			}
			for _, line := range c.open {
				verdict, name, _ := strings.Cut(line, " ")
				if !regexp.MustCompile(`(?m)^  ` + verdict + ` +` + name + `\b`).MatchString(again) {
					t.Errorf("no %q in\n%s", line, again)
				}
			}
		})
	}
}

// healthyRun returns nil when a muhar process ended as its report says: 0 when every mutation was
// caught, 3 when one was not. Anything else is returned as an error.
func healthyRun(err error, report string) error {
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return err
		}
		code = exit.ExitCode()
	}
	if want := codeFor(report); code != want {
		return fmt.Errorf("exit %d, want %d", code, want)
	}
	return nil
}

// codeFor is the exit code that belongs to the report of a healthy run.
func codeFor(report string) int {
	if strings.Contains(report, " caught, 0 NOT CAUGHT, 0 could-not-mutate.") {
		return 0
	}
	return exitOpen
}
