// Package briefstore answers one question for every desk tool: does a stream keep its briefs
// as records, or in the older markdown tables? Nothing else in this module decides that, so
// the markdown side of each tool can be deleted in one cut.
package briefstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/tools/desk/internal/verifycmd"
)

const (
	streams = "docs/streams"
	records = "records"
)

// Converted reports whether a stream of the checkout at root keeps records.
func Converted(root, stream string) bool {
	if stream == "" || stream != path.Base(stream) || stream == ".." {
		return false
	}
	st, err := os.Stat(filepath.Join(root, filepath.FromSlash(streams), stream, records))
	return err == nil && st.IsDir()
}

// AnyConverted reports whether any stream of the checkout keeps records.
func AnyConverted(root string) bool {
	dirs, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(streams)))
	if err != nil {
		return false
	}
	for _, d := range dirs {
		if Converted(root, d.Name()) {
			return true
		}
	}
	return false
}

// AnyConvertedAt is AnyConverted for a commit instead of the working tree.
func AnyConvertedAt(root, rev string) (bool, error) {
	cmd := exec.Command("git", "-C", root, "ls-tree", "-d", "--name-only", rev+":"+streams, "--")
	out, err := cmd.Output()
	if err != nil {
		return false, fmt.Errorf("list %s at %s: %w", streams, rev, err)
	}
	var ask []string
	for _, s := range strings.Fields(string(out)) {
		ask = append(ask, streams+"/"+s+"/"+records)
	}
	if len(ask) == 0 {
		return false, nil
	}
	out, err = exec.Command("git", append([]string{"-C", root, "ls-tree", "-d", "--name-only", rev, "--"}, ask...)...).Output()
	if err != nil {
		return false, fmt.Errorf("list records at %s: %w", rev, err)
	}
	return len(strings.TrimSpace(string(out))) > 0, nil
}

// Stream names the stream a repository path lies in, or "".
func Stream(rel string) string {
	rest, ok := strings.CutPrefix(path.Clean(filepath.ToSlash(rel)), streams+"/")
	if !ok {
		return ""
	}
	s, _, more := strings.Cut(rest, "/")
	if !more {
		return ""
	}
	return s
}

// RecordOf names the brief whose record directory a repository path lies directly in.
func RecordOf(rel string) (id fact.ID, ok bool) {
	p := strings.Split(rel, "/")
	if rel != path.Clean(rel) || len(p) != 6 || p[0]+"/"+p[1] != streams || p[3] != records || p[2] == "" || p[4] == "" {
		return "", false
	}
	return fact.ID(p[2] + "/" + p[4]), strings.HasSuffix(p[5], ".json")
}

// Checks reads the typed checks of a brief. native is false for a brief that has none, which
// is every brief whose checks still are a Verify table.
func Checks(content string) (checks []fact.Check, native bool, err error) {
	front, _, err := briefdoc.Split(content)
	if err != nil || !strings.Contains("\n"+front, "\nchecks:") {
		return nil, false, nil
	}
	var m map[string]any
	if err := yaml.Unmarshal([]byte(front), &m); err != nil {
		return nil, true, fmt.Errorf("frontmatter: %w", err)
	}
	checks, err = fact.DecodeChecks(m["checks"])
	return checks, true, err
}

// Row is a check in the words the desk tools use for a row of a Verify table.
type Row struct {
	ID, Class string
	Command   string // what to run; "" when a person or a model answers
	Cell      string // Command, or the question when there is nothing to run
	Expect    string
	Refused   string // why Command must not run, or ""
	Check     fact.Check
}

// A row class says which lane runs the check. Host and service checks both ran as `check`.
var classWord = map[string]string{
	"ci": "check:ci", "host": "check", "service": "check", "cluster": "check:cluster",
	"model": "gate:model", "human": "gate:human",
}

// Rows is Checks as table rows. A list that does not read is an error, never no rows.
func Rows(content string) (rows []Row, native bool, err error) {
	checks, native, err := Checks(content)
	if err != nil {
		return nil, native, err
	}
	for _, c := range checks {
		class, known := classWord[c.Class]
		if !known {
			return nil, true, fmt.Errorf("check %s has the unknown class %q", c.ID, c.Class)
		}
		r := Row{ID: c.ID, Class: class, Command: c.Run, Cell: c.Run, Expect: ExpectText(c), Check: c}
		if c.Run == "" {
			r.Cell = c.Target
		}
		r.Refused = verifycmd.CommandRefused(c.Run)
		rows = append(rows, r)
	}
	return rows, native, nil
}

// ExpectText says in words what a check expects.
func ExpectText(c fact.Check) string {
	var parts []string
	for _, e := range c.Expect {
		p := []string{e.Kind, e.Path, e.Op, e.Value}
		if e.Kind == "exit" && (e.Op == "==" || e.Op == "") {
			p = []string{"exit", e.Value}
		}
		parts = append(parts, strings.Join(strings.Fields(strings.Join(p, " ")), " "))
	}
	if c.Text != "" {
		parts = append(parts, c.Text)
	}
	return strings.Join(parts, "; ")
}

// Load reads the records of a checkout, or of one of its commits when rev is set.
func Load(ctx context.Context, root, rev string) (*tree.Tree, error) {
	return tree.Load(ctx, tree.Options{Root: root, Rev: rev})
}

// Brief finds a brief of a converted stream. A record that could not be read is an error: a
// board with a hole in it must not look like a shorter history.
func Brief(t *tree.Tree, id fact.ID) (*tree.Brief, error) {
	b := t.ByID[id]
	if b == nil {
		return nil, fmt.Errorf("no brief %s in %s", id, t.Root)
	}
	own := path.Join(streams, id.Stream(), records)
	for _, g := range t.Gaps {
		if g.Blocks && (g.Path == b.Path || g.Path == own || strings.HasPrefix(g.Path, path.Join(own, id.Num())+"/") ||
			g.Path == path.Join(own, id.Num())) {
			return nil, fmt.Errorf("%s: %s", g.Path, g.Why)
		}
	}
	if b.Stream == nil || !b.Stream.Native {
		return nil, errors.New(string(id) + " keeps no records")
	}
	return b, nil
}

// Verdict is the word the desk tools use for the outcome of a run. An old run that was
// converted without a verdict has none, which is not the same as a run that was blocked.
func Verdict(r *fact.Run) briefdoc.Verdict {
	switch r.Verdict {
	case fact.Pass:
		return briefdoc.VerdictPass
	case fact.Fail:
		return briefdoc.VerdictFail
	case fact.Unknown:
		if r.Blocker == nil {
			return briefdoc.VerdictNone
		}
	}
	return briefdoc.VerdictBlocked
}
