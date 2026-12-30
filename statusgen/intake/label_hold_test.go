package intake

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const away7 = "docs/streams/issue-loop/done/issue-7.md"

// ways lead from an open issue to a placeholder that somebody may work on.
var ways = map[string]struct {
	fs   files
	what string // what the scan says it did not do
}{
	"it has no file yet":    {files{}, "created"},
	"its file is done":      {files{file7: ph("done", "model", "resolved: issue-close\n")}, "reactivated"},
	"its file is archived":  {files{away7: ph("done", "model", "resolved: issue-close\n")}, "reactivated"},
	"a label kept it aside": {files{file7: ph("done", "model", "resolved: label-excluded\n")}, "reactivated"},
}

// both scans the issue with somebody watching and with nobody, and gives the plan of each.
func both(t *testing.T, fs files, i *tree.Issue) map[string]tree.Plan {
	t.Helper()
	fs = maps.Clone(fs)
	fs["docs/streams/issue-loop/README.md"] = readmeText
	fs[rulings] = "## R-7 — scan\n**Sign-off:** https://github.com/o/n/issues/1#issuecomment-5\n"
	repos := map[string]*tree.Forge{"o/n": forge(i), "o/other": forge()}
	out := map[string]tree.Plan{}
	out["watched"], _ = Scan(board(t, fs), Ask{Repos: repos})
	out["unattended"], _ = Scan(board(t, fs), Ask{Unattended: true, SignOff: &SignOff{By: boss, Body: "R-7 accepted"}, Repos: repos})
	return out
}

// told are the lines about the issue.
func told(p tree.Plan) (out []string) {
	for _, l := range slices.Concat(p.Errs, p.Lines) {
		if strings.Contains(l, "o/n#7") {
			out = append(out, l)
		}
	}
	return out
}

// An answer counts from after the last time the label was put on. What happened in the same moment is
// not after it, and an issue that is kept back is so on every way, in one line that says why.
func TestAHoldOnEveryWay(t *testing.T) {
	const hold, gate = "needs-decision", "verify-gate"
	at := func(label string, by fact.Actor, h int, off bool) tree.LabelEvent {
		return tree.LabelEvent{Label: label, By: by, At: ago(h), Removed: off}
	}
	on, off := at(hold, worker, 9, false), at(hold, worker, 5, true)
	for name, c := range map[string]struct {
		log  []tree.LabelEvent
		say  []tree.Comment
		held string // the label it is held for, "" if it is not
	}{
		"nobody answered":                     {[]tree.LabelEvent{on, off}, nil, hold},
		"an answer":                           {[]tree.LabelEvent{on, off}, []tree.Comment{say(boss, 8)}, ""},
		"an answer in the moment it went on":  {[]tree.LabelEvent{on, off}, []tree.Comment{say(boss, 9)}, hold},
		"an answer without a time":            {[]tree.LabelEvent{on, off}, []tree.Comment{{Author: boss, Body: "ok"}}, hold},
		"an answer of a copy of boss":         {[]tree.LabelEvent{on, off}, []tree.Comment{say(fact.Actor{Login: "boss", UID: 99, Kind: "human"}, 4)}, hold},
		"only its removal, answered before":   {[]tree.LabelEvent{off}, []tree.Comment{say(boss, 6)}, hold},
		"only its removal, in the moment":     {[]tree.LabelEvent{off}, []tree.Comment{say(boss, 5)}, hold},
		"only its removal, answered after":    {[]tree.LabelEvent{off}, []tree.Comment{say(boss, 4)}, ""},
		"no name, answered before":            {[]tree.LabelEvent{at("", worker, 5, true)}, []tree.Comment{say(boss, 6)}, "no longer names"},
		"no name, in the moment":              {[]tree.LabelEvent{at("", worker, 5, true)}, []tree.Comment{say(boss, 5)}, "no longer names"},
		"no name, answered after":             {[]tree.LabelEvent{at("", worker, 5, true)}, []tree.Comment{say(boss, 4)}, ""},
		"no name twice, answered between":     {[]tree.LabelEvent{at("", worker, 5, true), at("", worker, 3, false)}, []tree.Comment{say(boss, 4)}, "no longer names"},
		"on, off, on and off, answered first": {[]tree.LabelEvent{on, off, at(hold, worker, 3, false), at(hold, worker, 2, true)}, []tree.Comment{say(boss, 8)}, hold},
		"on, and gone without a trace":        {[]tree.LabelEvent{on}, []tree.Comment{say(boss, 1)}, hold},
		"a person took it off":                {[]tree.LabelEvent{on, at(hold, writer, 5, true)}, nil, ""},
		"two labels, a person took one off":   {[]tree.LabelEvent{on, at(hold, writer, 8, true), at(gate, worker, 9, false), at(gate, worker, 8, true)}, nil, gate},
		"another label":                       {[]tree.LabelEvent{at("bug", worker, 9, false), at("bug", worker, 8, true)}, nil, ""},
		"no label ever":                       {nil, nil, ""},
	} {
		for way, w := range ways {
			i := issue(7, writer, "bug")
			i.LabelLog, i.Comments = tree.Read(c.log...), tree.Read(c.say...)
			for how, p := range both(t, w.fs, i) {
				is := name + ", " + way + ", " + how
				if c.held == "" {
					if !strings.Contains(string(p.Files[file7]), "\nstatus: todo\n") || strings.Contains(strings.Join(told(p), "\n"), "label-removal-hold") {
						t.Errorf("%s: it is kept back: %q", is, told(p))
					}
					continue
				}
				if len(p.Files) != 0 {
					t.Errorf("%s: it was let through: %q", is, told(p))
				}
				if l := told(p); len(l) != 1 || !strings.Contains(l[0], " — label-removal-hold: NOT "+w.what+": ") || !strings.Contains(l[0], c.held) {
					t.Errorf("%s: it says %q", is, l)
				}
			}
		}
	}
}

// The forge gives the name of one app in three ways. None of them makes a person of it, nor does the
// number of a person under such a name, and the line shows the name only where the forge says that it is an app.
func TestAHoldKnowsAnAppByAnyName(t *testing.T) {
	for _, login := range []string{"worker", "worker[bot]", "app/worker"} {
		for _, by := range []fact.Actor{{Login: login, UID: worker.UID, Kind: "app"}, {Login: login, UID: worker.UID, Kind: "human"}, {Login: login, UID: writer.UID, Kind: "human"}} {
			i := issue(7, writer)
			i.LabelLog = tree.Read(tree.LabelEvent{Label: "needs-decision", By: by, At: ago(9)}, tree.LabelEvent{Label: "needs-decision", By: by, At: ago(5), Removed: true})
			for way, w := range ways {
				for how, p := range both(t, w.fs, i) {
					if l := told(p); len(p.Files) != 0 || len(l) != 1 || !strings.Contains(l[0], ": "+by.Called()+", who is not a declared person,") {
						t.Errorf("%+v, %s, %s: %d files, %q", by, way, how, len(p.Files), l)
					}
				}
			}
		}
	}
}

// What was not read lets nothing through, on any way, whoever wrote the issue.
func TestAHoldOnWhatWasNotRead(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(*tree.Issue)
		says string
	}{
		"nothing of it":  {func(i *tree.Issue) { i.History = false }, "label-removal-hold (could-not-check): NOT "},
		"not the labels": {func(i *tree.Issue) { i.LabelLog = tree.List[tree.LabelEvent]{} }, "were not read"},
		"not the words":  {func(i *tree.Issue) { i.Comments = tree.List[tree.Comment]{} }, "were not read"},
	} {
		for way, w := range ways {
			i := issue(7, writer)
			c.do(i)
			for how, p := range both(t, w.fs, i) {
				if l := told(p); len(p.Files) != 0 || len(l) != 1 || !strings.Contains(l[0], c.says) {
					t.Errorf("%s, %s, %s: %d files, %q", name, way, how, len(p.Files), l)
				}
			}
		}
	}
}

// What the scan writes is read back: held it is still done, and once a person has answered, the same
// scan makes it open work again.
func TestAHoldKeepsItDone(t *testing.T) {
	i := issue(7, writer)
	i.LabelLog = tree.Read(tree.LabelEvent{Label: "needs-decision", By: worker, At: ago(9)}, tree.LabelEvent{Label: "needs-decision", By: worker, At: ago(5), Removed: true})
	for _, how := range []string{"watched", "unattended"} {
		fs := files{"docs/streams/issue-loop/README.md": readmeText, file7: ph("done", "model", "resolved: label-excluded\n")}
		for _, want := range []fact.Status{fact.Done, fact.Todo} {
			i.Comments = tree.Read[tree.Comment]()
			if want == fact.Todo {
				i.Comments = tree.Read(say(boss, 1))
			}
			for name, raw := range both(t, fs, i)[how].Files {
				if raw == nil {
					delete(fs, name)
				} else {
					fs[name] = string(raw)
				}
			}
			if b := board(t, fs).ByID["issue-loop/issue-7"]; b == nil || b.State.Status != want {
				t.Errorf("%s: it reads back as %+v, want %s", how, b, want)
			}
		}
	}
}
