package legacy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

type flipCase struct {
	Brief, SHA, Runner string
	Cases              []struct {
		Name, Want string
		Full       string `json:"full_refusal"`
		Edits      []struct {
			Op, Old, Prefix, Text string
			New                   *string
			All                   bool
		}
	}
}

var maskedStamp = regexp.MustCompile(`\{human-stamp:(\w+)\}`)

// TestFlipCorpus holds the reader against real Evidence sections whose right answer is
// known: a flip is one latest run, by the named runner at the named commit, that passed
// every current check.
func TestFlipCorpus(t *testing.T) {
	dirs, _ := filepath.Glob("../testdata/flipcorpus/*")
	if len(dirs) != 32 {
		t.Fatalf("%d corpus directories, want 32", len(dirs))
	}
	for _, dir := range dirs {
		var c flipCase
		read := func(name string) string {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			return maskedStamp.ReplaceAllString(string(b), "human:$1")
		}
		if err := json.Unmarshal([]byte(read("case.json")), &c); err != nil {
			t.Fatal(err)
		}
		verify, evidence := read("verify.md"), read("evidence.md")
		for _, k := range c.Cases {
			t.Run(filepath.Base(dir)+"/"+k.Name, func(t *testing.T) {
				lines := strings.Split(evidence, "\n")
				for _, e := range k.Edits {
					text := strings.Join(lines, "\n")
					at := len(lines) - 1
					for ; e.Prefix != "" && at >= 0 && !strings.HasPrefix(lines[at], e.Prefix); at-- {
					}
					switch {
					case e.Op == "insert_before":
						lines[at] = strings.TrimSuffix(e.Text, "\n") + "\n" + lines[at]
					case e.Op == "replace_line" && e.New == nil:
						lines = append(lines[:at:at], lines[at+1:]...)
					case e.Op == "replace_line":
						lines[at] = *e.New
					case e.All:
						lines = strings.Split(strings.ReplaceAll(text, e.Old, *e.New), "\n")
					default:
						i := strings.LastIndex(text, e.Old)
						lines = strings.Split(text[:i]+*e.New+text[i+len(e.Old):], "\n")
					}
				}
				body := "## Verify\n" + verify + "\n## Evidence\n" + strings.Join(lines, "\n")
				checks, events, prob := Facts(Input{ID: fact.ID(c.Brief), Body: body, Status: "implemented"})
				why := flipRefusal(checks, events, c.Runner, c.SHA)
				// A full refusal for want of a witness is a check without a pass. The other kind
				// needs repository history, which the corpus does not hold and a fact does not claim.
				want := k.Want == "flip" && !strings.Contains(k.Full, "witness")
				if (why == "") != want {
					t.Errorf("want %s (full refusal %q), got %q; unread: %d", k.Want, k.Full, why, len(prob))
				}
			})
		}
	}
}

func flipRefusal(checks []fact.Check, events []fact.Event, runner, sha string) string {
	var last *fact.Event
	for i, e := range events {
		if e.Kind == fact.KRun {
			last = &events[i]
		}
	}
	switch {
	case last == nil:
		return "no run"
	case last.Run.Verdict != fact.Pass:
		return "verdict " + last.Run.Verdict.String()
	case last.By.Login != runner || !agree(last.Commit, sha) || sha == "":
		return "ran by " + last.By.Login + " at " + last.Commit
	}
	res, held := fact.Reduce(checks, []fact.Event{*last}).Covered(checks)
	if res != fact.Pass {
		return "checks " + strings.Join(held, ",") + " " + res.String()
	}
	for _, r := range last.Run.Checks {
		if r.Hash != "" && r.Output == "" {
			return "check " + r.ID + " passed by hand"
		}
	}
	return ""
}
