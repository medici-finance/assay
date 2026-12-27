package gate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

type corpusEdit struct {
	Op, Old, Prefix, Text string
	New                   *string
	All                   bool
}

func (e corpusEdit) apply(text string) string {
	lines := strings.Split(text, "\n")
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
		return strings.ReplaceAll(text, e.Old, *e.New)
	default:
		i := strings.LastIndex(text, e.Old)
		return text[:i] + *e.New + text[i+len(e.Old):]
	}
	return strings.Join(lines, "\n")
}

var stampMask = regexp.MustCompile(`\{human-stamp:(\w+)\}`)

// TestFlipCorpus puts real Evidence sections through the reader and the whole gate, on a
// history where the work landed first and the named commit after it.
func TestFlipCorpus(t *testing.T) {
	flips := 0
	dirs, _ := filepath.Glob("../testdata/flipcorpus/*")
	for _, dir := range dirs {
		read := func(name string) string {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			return stampMask.ReplaceAllString(string(b), "human:$1")
		}
		var c struct {
			Brief, SHA, Runner string
			Cases              []struct {
				Name, Want string
				Full       string `json:"full_refusal"`
				Edits      []corpusEdit
			}
		}
		if err := json.Unmarshal([]byte(read("case.json")), &c); err != nil {
			t.Fatal(err)
		}
		verify, evidence := read("verify.md"), read("evidence.md")
		for _, k := range c.Cases {
			ev := evidence
			for _, e := range k.Edits {
				ev = e.apply(ev)
			}
			checks, events, prob := legacy.Facts(legacy.Input{ID: "x/1", Body: "## Verify\n" + verify + "\n## Evidence\n" + ev, Status: "implemented"})
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.Checks = checks })
			w.deliver(b, builder)
			full := c.SHA
			for _, e := range events {
				if strings.HasPrefix(e.Commit, c.SHA) {
					full = e.Commit
				}
			}
			w.put(&tree.Commit{Hash: full, At: w.at(w.n), Author: ada, Parents: []string{w.Git.Head}})
			b.Events = append(b.Events, events...)
			for _, p := range prob {
				w.Gaps = append(w.Gaps, tree.Gap{Path: b.Path, Why: p})
			}
			for _, e := range events {
				if e.At.After(w.Now) {
					w.Now = e.At
				}
			}
			w.fold()
			v := Decide(w.Tree, b.ID, fact.Verified)
			want := k.Want == "flip" && k.Full == "" // the full answer counts, not only what the section shows
			if v.Result == fact.Pass {
				flips++
			}
			if (v.Result == fact.Pass) != want {
				t.Errorf("%s/%s: want %s (%s), got %s: %v %v", filepath.Base(dir), k.Name, k.Want, k.Full, v.Result, v.Reasons, prob)
			}
		}
	}
	if flips == 0 {
		t.Error("nothing flipped, so the refusals prove nothing")
	}
}
