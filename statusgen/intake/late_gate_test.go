package intake

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const loop = "docs/streams/issue-loop/"

// stored is the placeholder of an issue as a scan left it. A gate that is "" has no line.
func stored(stem, repo string, n int, status, gate, labels, more string) string {
	if gate != "" {
		gate = "gate: " + gate + "\n"
	}
	return fmt.Sprintf("---\nschema: placeholder-v1\nbrief: issue-loop/%s\nissue: %d\nrepo: %s\nwave: 0\nstatus: %s\n%slabels: [%s]\n%s---\nSee the issue.\n", stem, n, repo, status, gate, labels, more)
}

func lateGates(p tree.Plan) (out []string) {
	for _, l := range p.Errs {
		if strings.Contains(l, "asks for a person") {
			out = append(out, l)
		}
	}
	return out
}

// An issue that asks for a person only after its placeholder was written is reported by its number,
// once in every scan, and its file stays as it is. The files beside it are not named.
func TestALateGateIsReported(t *testing.T) {
	fs := files{loop + "README.md": readmeText, loop + "other-issue-601.md": stored("other-issue-601", "o/other", 601, "todo", "human", "'risk:high'", "")}
	var open []*tree.Issue
	var want, late []string
	for _, c := range []struct {
		n                    int
		status, gate, labels string
		now                  string // its labels today, or that it is closed
		late                 bool
	}{
		{601, "todo", "model", "bug", "bug risk:high", true},
		{602, "todo", "model", "bug", "bug", true}, // for its title
		{603, "todo", "", "bug", "bug risk:high", true},
		{604, "todo", "human", "bug", "bug risk:high", false},
		{605, "todo", "human", "bug", "bug", false},
		{606, "todo", "", "'risk:high'", "risk:high", false},
		{607, "todo", "model", "bug", "bug", false},
		{608, "todo", "model", "'risk:high'", "closed", false},
		{609, "todo", "model", "'risk:high'", "risk:high", true},
		{610, "done", "model", "bug", "risk:high", false},
		{611, "done", "model", "bug", "risk:high", false}, // in the archive
	} {
		stem := fmt.Sprintf("issue-%d", c.n)
		file := loop + stem + ".md"
		if c.late {
			want = append(want, fmt.Sprintf("NOTICE: scan-issues: o/n#%d now asks for a person, but %s says gate: model: the scan does not change it, so set gate: human there by hand", c.n, file))
			late = append(late, file)
		}
		if c.n == 611 {
			file = loop + "done/" + stem + ".md"
		}
		fs[file] = stored(stem, "o/n", c.n, c.status, c.gate, c.labels, "")
		if c.now != "closed" {
			open = append(open, issue(c.n, writer, strings.Fields(c.now)...))
		}
		if c.n == 602 {
			open[len(open)-1].Title = "Rotate the auth token cache"
		}
	}
	tr := board(t, fs)
	for id, gate := range map[fact.ID]string{"issue-loop/issue-603": "model", "issue-loop/issue-606": "human", "issue-loop/issue-609": "model"} {
		if b := tr.ByID[id]; b == nil || b.Gate != gate {
			t.Errorf("%s reads as %+v, want gate: %s", id, b, gate)
		}
	}
	for range 2 {
		p, _ := Scan(tr, Ask{Repos: map[string]*tree.Forge{"o/n": forge(open...), "o/other": forge(issue(601, writer, "risk:high"))}})
		if got := lateGates(p); !slices.Equal(got, want) || p.Exit != OK {
			t.Errorf("exit %d, it says\n%s\nwant\n%s", p.Exit, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if strings.Contains(strings.Join(slices.Concat(p.Lines, p.Errs), "\n"), "auth token") {
			t.Error("the title of an issue got out")
		}
		for _, f := range late {
			if _, touched := p.Files[f]; touched {
				t.Errorf("%s is written", f)
			}
		}
		for _, l := range p.Lines {
			if strings.Contains(l, "created") {
				t.Errorf("an issue that has a file got another: %s", l)
			}
		}
	}
}

// The labels an issue has at the first scan set the gate that is written.
func TestTheFirstScanSetsTheGate(t *testing.T) {
	p, _ := scanOf(t, files{}, issue(401, writer, "bug", "risk:high"), issue(402, writer, "bug", "risk:med"), issue(403, writer, "security"))
	fs := files{loop + "README.md": readmeText}
	for f, text := range p.Files {
		fs[f] = string(text)
	}
	tr := board(t, fs)
	for id, gate := range map[fact.ID]string{"issue-loop/issue-401": "human", "issue-loop/issue-402": "model", "issue-loop/issue-403": "human"} {
		if b := tr.ByID[id]; b == nil || b.Gate != gate || !strings.Contains(fs[b.Path], "\ngate: "+gate+"\n") {
			t.Errorf("%s reads as %+v, want gate: %s", id, b, gate)
		}
	}
}
