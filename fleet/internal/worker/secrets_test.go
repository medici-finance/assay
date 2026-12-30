package worker

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/redact"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// The token of the attempt reaches git's fetches through their environment, and nothing else: no file of the worker holds it, since
// the agent and the checks can read those, no command line, which every process can read, and no other git command.
func TestTokenIsOnlyLentToTheFetches(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin, seen := t.TempDir(), filepath.Join(t.TempDir(), "seen")
	script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = http-backend ] && exec '%[3]s' \"$@\" # the controller of the test\nlent=no; env | grep -q '%[1]s' && lent=yes\nprintf '%%s ' \"$lent\" \"$@\" >> '%[2]s'; echo >> '%[2]s'\nexec '%[3]s' \"$@\"\n", token, seen, real)
	if err := testprog.Write(filepath.Join(bin, "git"), []byte(script)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, kind := range []string{"build", "review", "check"} {
		c := newController(t, kind)
		c.spec.Origin = "https://forge.invalid/o/r.git"
		run(t, c.repo, "git", "update-ref", "refs/heads/main", c.spec.Base)
		w := inside(t, c)
		if err := w.checkout(t.Context()); err != nil {
			t.Fatal(kind, err)
		}
		if kind == "check" {
			if err := w.freshRow(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		files := 0
		if err := filepath.WalkDir(w.cfg.Dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			files++
			b, err := os.ReadFile(p)
			if strings.Contains(string(b), token) {
				t.Errorf("%s: the token is in %s", kind, p)
			}
			return err
		}); err != nil || files < 5 {
			t.Errorf("%s: %d files were looked at: %v", kind, files, err)
		}
	}
	b, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	fetches, others := 0, 0
	for l := range strings.Lines(string(b)) {
		lent, isFetch := strings.HasPrefix(l, "yes "), strings.Contains(l, " fetch ")
		if strings.Contains(l, token) || lent != isFetch {
			t.Errorf("fetch %v, given the token %v: %s", isFetch, lent, l)
		}
		if isFetch {
			fetches++
		} else {
			others++
		}
	}
	if fetches < 3 || others < 3 {
		t.Errorf("%d fetches and %d other commands: the test proves nothing", fetches, others)
	}
}

// A secret that a command prints or the model repeats reaches neither the model nor the controller.
func TestSecretsLeaveNoWorker(t *testing.T) {
	all := ""
	for _, s := range fakes.Secrets() {
		all += s.Text + "\n\n"
	}
	readable := func(what, text string) {
		t.Helper()
		for _, s := range fakes.Secrets() {
			if left := s.Left(text); left != "" {
				t.Errorf("%s: %s can be read", what, left)
			}
		}
	}
	raw := func(r api.Result) string { b, _ := json.Marshal(r); return string(b) }
	for _, kind := range []string{"review", "build"} {
		c := newController(t, kind)
		c.model = func(n int, _ map[string]any) (int, string) {
			if n == 1 {
				return 200, say("tool_use", bash("t1", "echo x > new.txt; echo it is; echo "+base64.StdEncoding.EncodeToString([]byte(all))+" | base64 -d"))
			}
			said, _ := json.Marshal(map[string]any{"approve": false, "security": "pass", "findings": "I saw " + all, "notes": "Also " + all})
			return 200, say("end_turn", text("I saw "+all+string(said)))
		}
		r := c.finish()
		readable(kind, raw(r))
		if kind == "review" && !strings.Contains(r.Detail, "I saw [redacted]") {
			t.Errorf("the findings are %s", r.Detail)
		}
		if kind == "review" && !strings.Contains(r.Notes, "Also [redacted]") || kind == "build" && !strings.Contains(r.Detail, "[redacted]") {
			t.Errorf("%s: %+v", kind, r)
		}
		told, _, _ := strings.Cut(c.requests[1][strings.Index(c.requests[1], `"tool_result"`):], "[exit 0]")
		readable("to the model", told)
		if !strings.Contains(told, "it is") || !strings.Contains(told, "[redacted]") {
			t.Errorf("the model was told %s", told)
		}
	}

	// A check that prints them and names them in its expectation, which its brief holds, and an answer that is none without the change.
	c := newController(t, "check")
	c.spec.Checks = []api.Check{ck("1", "echo "+base64.StdEncoding.EncodeToString([]byte(all))+" | base64 -d; exit 3", "stdout contains "+strings.ReplaceAll(all, "\n", " "))}
	r := c.finish()
	row := r.Rows[0]
	readable("evidence", row.Output)
	readable("details", r.Detail)
	if r.Outcome != "wrong" || !strings.Contains(row.Output, "[redacted]") || !strings.Contains(r.Detail, "[redacted]") {
		t.Errorf("%+v", r)
	}
}

// Whatever a worker writes into a result itself goes through sealed. A new field must be put on one of the two lists here.
func TestEveryTextOfAResultIsSealed(t *testing.T) {
	asGiven := []string{"Outcome", "Head", "Bundle", "Subject", "ID", "Command", "ExitCode", "Pass", "Unknown", "OutputSHA", "Idle"} // fixed words, hashes, or the controller's own text
	for _, s := range fakes.Secrets() {
		in := api.Result{Detail: s.Text, Look: s.Text, Notes: s.Text, Rows: []api.RowResult{{Command: "x", Output: "a"}, {Output: s.Text}}}
		out := sealed(in)
		for _, v := range []reflect.Value{reflect.ValueOf(out), reflect.ValueOf(out.Rows[1])} {
			for i := range v.NumField() {
				name := v.Type().Field(i).Name
				if name == "Rows" || slices.Contains(asGiven, name) {
					continue
				}
				if got := v.Field(i).String(); s.Left(got) != "" || !strings.Contains(got, "[redacted") {
					t.Errorf("%s of a result: %q", name, got)
				}
			}
		}
		if out.Rows[0].Command != "x" || out.Rows[0].Output != "a" || in.Rows[1].Output != s.Text {
			t.Errorf("more was changed than was asked: %+v", out.Rows[0])
		}
	}
}

// Wherever a text is cut, no part of a secret stays at the cut.
func TestNoSecretIsCutInHalf(t *testing.T) {
	const room = 300
	fill := func(n int) string { return strings.Repeat("- ", n) }
	for _, s := range fakes.Secrets() {
		for at := 0; at <= len(s.Text)+1; at += 3 { // the cut goes through each place of it
			end := fill(room) + s.Text + " " + fill(room)[:max(0, room-at)]
			start := fill(room)[:max(0, room/3-at)] + s.Text + " " + fill(room)
			for what, got := range map[string]string{"tail": tail(end, room), "tail of bytes": tail([]byte(end), room), "lastBytes": lastBytes([]byte(end), room),
				"middleOut, end": middleOut([]byte(fill(room)+end[:len(end)-room/3]), room), "middleOut, start": middleOut([]byte(start), room)} {
				if left := s.Left(got); left != "" || len(got) > room+40 {
					t.Fatalf("%s, cut at %d: %s is in %q", what, at, left, got)
				}
			}
		}
	}
	if got := middleOut([]byte(strings.Repeat("a", 100)+strings.Repeat("b", 100)+strings.Repeat("c", 100)), 150); got != strings.Repeat("a", 50)+"\n[… 150 bytes left out …]\n"+strings.Repeat("c", 100) {
		t.Errorf("a third from the start and two from the end: %q", got)
	}
	if got := middleOut([]byte("abc"), 3) + tail("abc", 3) + lastBytes([]byte("abc"), 3); got != "abcabcabc" {
		t.Errorf("what fits stays whole: %q", got)
	}
}

// Of an output that is too long only the end is kept. What is left of the word at that cut goes too: it may be the end of a secret.
func TestSecretAtTheStartOfWhatWasKept(t *testing.T) {
	for _, s := range fakes.Secrets() {
		for _, at := range []int{0, 1, len(s.Text) / 2, len(s.Text) - 9} {
			c := &capture{sum: sha256.New()}
			_, _ = c.Write([]byte(s.Text[:at]))
			_, _ = c.Write([]byte(s.Text[at:] + " " + strings.Repeat(". ", (captureLimit-len(s.Text)+at)/2)))
			c.trim()
			if left := s.Left(redact.String(string(c.buf[:2*longWord]))); left != "" && !strings.Contains(s.Text, " ") {
				t.Errorf("cut at %d: %s", at, left)
			}
		}
	}
	c := &capture{sum: sha256.New()}
	_, _ = c.Write([]byte(strings.Repeat("x", captureLimit+10)))
	if c.trim(); len(c.buf) != captureLimit-longWord || !c.lost {
		t.Errorf("one endless word: %d bytes kept", len(c.buf))
	}
	c = &capture{sum: sha256.New()}
	_, _ = c.Write([]byte("0123456789" + strings.Repeat("a b\n", captureLimit/4)))
	if c.trim(); !strings.HasPrefix(string(c.buf), "b\n") || len(c.buf) != captureLimit-2 {
		t.Errorf("%d bytes kept, from %q", len(c.buf), c.buf[:10])
	}
}

// What goes into an error, a reason or the memory of an outside agent.
func TestSecretsInReasons(t *testing.T) {
	w := inside(t, newController(t, "build"))
	w.spec.ModelToken = "model-only"
	redact.Hide(token)
	if _, err := w.git(t.Context(), nil, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	list := append(fakes.Secrets(), fakes.Secret{Name: "this worker's own token", Text: token, Core: token})
	for _, s := range list {
		echo := "echo " + base64.StdEncoding.EncodeToString([]byte(s.Text)) + " | base64 -d"
		w.cfg.AgentCmd = echo + "; exit 3"
		_, failed := (&cmdAgent{w: w}).ask(t.Context(), "x")
		w.cfg.AgentCmd = echo
		a := &cmdAgent{w: w}
		answer, err := a.ask(t.Context(), "x")
		if err != nil {
			t.Fatal(err)
		}
		_, git := w.git(t.Context(), nil, "checkout", "no such file "+s.Text) // git repeats the name
		number := noNumber(ck("1", "x", "stdout <= 3"), ran{stdout: []byte("9\n" + strings.ReplaceAll(s.Text, "\n", " ") + strings.Repeat(" ", 90) + "x")})
		for what, got := range map[string]string{"agent error": fmt.Sprint(failed), "agent answer": answer, "what the agent is told again": a.said, "git error": fmt.Sprint(git),
			"last line of a check": number, "answer of the controller": (&statusError{code: 400, body: s.Text}).Error()} {
			if left := s.Left(got); left != "" || !strings.Contains(got, "redacted") && what != "last line of a check" {
				t.Errorf("%s: %s: %q", what, left, got)
			}
		}
	}
}
