package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/verifycmd"
)

// native.go: the same lane for a brief whose checks are typed. The classification and its proofs
// are those of a table row; what differs is who judges a run (statusgen's own matchers), where the
// last pass stands (a record) and what is edited (the brief's frontmatter).

// nativeRows is the brief's typed checks as rows. A check whose id is no number has no row.
func nativeRows(checks []fact.Check) []verifyRow {
	var rows []verifyRow
	for _, c := range checks {
		n, err := strconv.Atoi(c.ID)
		if err != nil || strconv.Itoa(n) != c.ID {
			continue
		}
		refused := verifycmd.CommandRefused(c.Run)
		if refused == "" && (c.In != "" || len(c.Repos)+len(c.Needs) > 0 || c.Env != "") {
			refused = "it needs more than this checkout"
		}
		if err := runner.Validate(c); refused == "" && err != nil {
			refused = err.Error()
		}
		rows = append(rows, verifyRow{Num: n, Class: c.Class, Command: c.Run, Expect: briefstore.ExpectText(c), Refused: refused, Check: &c})
	}
	return rows
}

// runTyped runs a typed check in dir the way runCommand runs a row: no cluster within reach, and a
// command the shell could not start is no answer.
var runTyped = func(dir, command string) (ran bool, o runner.Outcome) {
	cmd := exec.Command("bash", "-c", command)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "KUBECONFIG="+os.DevNull)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return false, o
	}
	o = runner.Outcome{Exit: cmd.ProcessState.ExitCode(), Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	return o.Exit != 126 && o.Exit != 127 && o.Exit >= 0, o
}

func judgeTyped(c fact.Check, dir string, ran bool, o runner.Outcome) judgement {
	if !ran {
		return judgeCouldNotRun
	}
	switch runner.Judge(c, o, dir) {
	case fact.Pass:
		return judgePass
	case fact.Fail:
		return judgeFail
	}
	return judgeUndecided
}

// typedCountDrift is countDrift for a typed check: one matcher pins one count, the output is a
// larger one, and with that count in its place the same run passes.
func typedCountDrift(c fact.Check, dir string, o runner.Outcome) (now int, ok bool) {
	at := pinnedCount(c)
	if at < 0 {
		return 0, false
	}
	pinned, _ := strconv.Atoi(c.Expect[at].Value)
	out := string(o.Stdout)
	if c.Expect[at].Kind == "output" {
		out += string(o.Stderr)
	}
	switch {
	case c.Expect[at].Kind == "lines":
		for l := range strings.Lines(out) {
			if strings.TrimSpace(l) != "" {
				now++
			}
		}
	case bareCount.MatchString(strings.TrimSpace(out)):
		now, _ = strconv.Atoi(strings.TrimSpace(out))
	}
	if now <= pinned || runner.Judge(recounted(c, now), o, dir) != fact.Pass {
		return 0, false
	}
	return now, true
}

// pinnedCount is the one matcher of c that pins a count, or -1. A text that repeats the number
// would be left wrong, so such a check has none.
func pinnedCount(c fact.Check) int {
	at := -1
	for i, x := range c.Expect {
		n, err := strconv.Atoi(x.Value)
		if x.Kind == "exit" || err != nil {
			continue
		}
		text := (x.Kind == "stdout" || x.Kind == "output") && x.Path == "" || x.Kind == "lines" && (x.Path == "" || x.Path == "stdout")
		if at >= 0 || !text || x.Op != "" && x.Op != "==" || strconv.Itoa(n) != x.Value {
			return -1
		}
		at = i
	}
	if at >= 0 && slices.Contains(digitRun.FindAllString(c.Text, -1), c.Expect[at].Value) {
		return -1
	}
	return at
}

func recounted(c fact.Check, n int) fact.Check {
	c.Expect = slices.Clone(c.Expect)
	c.Expect[pinnedCount(c)].Value = strconv.Itoa(n)
	return c
}

func renamedCheck(c fact.Check, f RowFacts) fact.Check {
	c.Run, c.Text = renamed(c.Run, f), renamed(c.Text, f)
	c.Expect = slices.Clone(c.Expect)
	for i := range c.Expect {
		c.Expect[i].Value = renamed(c.Expect[i].Value, f)
	}
	return c
}

// probe runs the row with another command, and for a moved path with the check moved along.
func (row verifyRow) probe(dir, command, expectCell string, moved *RowFacts) judgement {
	if row.Check == nil {
		_, j := probeRow(dir, command, expectCell)
		return j
	}
	c := *row.Check
	if moved != nil {
		c = renamedCheck(c, *moved)
	}
	c.Run = command
	ran, o := runTyped(dir, command)
	return judgeTyped(c, dir, ran, o)
}

// behave runs the row as it stands. drift says whether a failure is only its one count, grown.
func (row verifyRow) behave(dir string) (ran bool, j judgement, drift func() (int, bool)) {
	if row.Check == nil {
		ran, rc, out := runCommand(dir, row.Command)
		return ran, parseExpect(row.ExpectCell).judge(ran, rc, out), func() (int, bool) { return countDrift(rc, out, row) }
	}
	ran, o := runTyped(dir, row.Command)
	return ran, judgeTyped(*row.Check, dir, ran, o), func() (int, bool) { return typedCountDrift(*row.Check, dir, o) }
}

// newCheck is the edit the proof covered, or ok=false.
func newCheck(root string, c fact.Check, f RowFacts, cls Classification) (fact.Check, bool) {
	now := c
	switch cls.Verdict {
	case SafeRename:
		if f.PathRef == "" || !validRename(f.RenameHop) {
			return c, false
		}
		now = renamedCheck(c, f)
	case SafeIdiom:
		e, ok := retiredIdiomFor(f.RetiredIdiom)
		if !ok {
			return c, false
		}
		if now.Run, ok = rewriteIdiom(c.Run, e); !ok {
			return c, false
		}
	case SafeCount:
		ran, o := runTyped(root, c.Run)
		n, ok := typedCountDrift(c, root, o)
		if !ran || !ok || n != f.CountNow {
			return c, false
		}
		now = recounted(c, n)
	}
	return now, now.Hash() != c.Hash()
}

// recordedPass is the commit of the last pass on record, when HEAD has it behind it.
func recordedPass(root string, row verifyRow) (string, bool) {
	t, err := briefstore.Load(context.Background(), root, "")
	if err != nil {
		return "", false
	}
	stream, nn := streamNNFromPath(row.BriefPath)
	b, err := briefstore.Brief(t, fact.ID(stream+"/"+nn))
	if err != nil {
		return "", false
	}
	commit, ok := lastPass(b.Events, *row.Check)
	if !ok {
		return "", false
	}
	_, ok = gitOutput(root, "-C", root, "merge-base", "--is-ancestor", commit, "HEAD")
	return commit, ok
}

// lastPass is the commit at which the check, as it stands, last passed. A later run without a pass,
// or a check that was edited since, leaves none.
func lastPass(events []fact.Event, c fact.Check) (commit string, ok bool) {
	for _, e := range slices.Backward(events) {
		if e.Kind != fact.KRun {
			continue
		}
		for _, r := range e.Run.Checks {
			if r.ID == c.ID {
				return e.Commit, r.Result == fact.Pass && r.Hash == c.Hash() && e.Commit != ""
			}
		}
	}
	return "", false
}

// editCheck writes one changed check back into the brief. Only the lines of that check change, and
// the brief must read back as the checks it had, with this one in the place of the old.
func editCheck(content string, now fact.Check) (string, error) {
	front, _, found := strings.Cut(strings.TrimPrefix(content, "---\n"), "\n---")
	if !found || !strings.HasPrefix(content, "---\n") {
		return "", errors.New("the brief has no frontmatter")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(front), &doc); err != nil {
		return "", err
	}
	was, _, err := briefstore.Checks(content)
	if err != nil || len(doc.Content) != 1 {
		return "", errors.Join(errors.New("the frontmatter does not read"), err)
	}
	list := member(doc.Content[0], "checks")
	at := slices.IndexFunc(was, func(c fact.Check) bool { return c.ID == now.ID })
	if list == nil || list.Kind != yaml.SequenceNode || list.Style&yaml.FlowStyle != 0 || len(list.Content) != len(was) || at < 0 {
		return "", errors.New("its checks are not written one below the other")
	}
	item := list.Content[at]
	lines := strings.Split(front, "\n")
	first, end := item.Line-1, len(lines)
	if at+1 < len(list.Content) {
		end = list.Content[at+1].Line - 1
	} else {
		for i := first + 1; i < len(lines); i++ {
			if l := lines[i]; strings.TrimSpace(l) != "" && len(l)-len(strings.TrimLeft(l, " ")) < item.Column-1 {
				end = i
				break
			}
		}
	}
	if err := setCheck(item, now); err != nil {
		return "", err
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.SequenceNode, Content: []*yaml.Node{item}}); err != nil {
		return "", err
	}
	pad := strings.Repeat(" ", max(0, item.Column-3))
	var edited []string
	for l := range strings.Lines(out.String()) {
		if l = strings.TrimSuffix(l, "\n"); l != "" {
			l = pad + l
		}
		edited = append(edited, l)
	}
	fresh := strings.Join(slices.Concat(lines[:first], edited, lines[end:]), "\n")
	content = "---\n" + fresh + strings.TrimPrefix(content, "---\n"+front)
	want := slices.Clone(was)
	want[at] = now
	if got, _, err := briefstore.Checks(content); err != nil || fact.Digest(got) != fact.Digest(want) {
		return "", errors.New("the brief would not read back as it was, with this one check changed")
	}
	return content, nil
}

func member(m *yaml.Node, name string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == name {
			return m.Content[i+1]
		}
	}
	return nil
}

func setCheck(item *yaml.Node, now fact.Check) error {
	set := func(m *yaml.Node, name, v string) {
		if n := member(m, name); n != nil && n.Value != v {
			n.Value = v
		}
	}
	set(item, "run", now.Run)
	set(item, "text", now.Text)
	if len(now.Expect) == 0 {
		return nil
	}
	xs := member(item, "expect")
	if xs == nil || xs.Kind != yaml.SequenceNode || len(xs.Content) != len(now.Expect) {
		return errors.New("its matchers are not written as a list")
	}
	for i, x := range now.Expect {
		set(xs.Content[i], "value", x.Value)
	}
	return nil
}

// checkChange is what statusgen answers about the edited checks of a brief. Both are empty while the
// checks may still change freely.
type checkChange struct {
	Files   []string `json:"files"`
	Approve string   `json:"approve"`
}

// recordCheckChange has statusgen, the only writer of records, put the change on record.
var recordCheckChange = func(root, brief string, row int, why string) (checkChange, error) {
	var got checkChange
	bin, err := deskkit.InstalledTool("statusgen")
	if err != nil {
		return got, err
	}
	cmd := exec.Command(bin, "check-change", brief, "--reason", strconv.Itoa(row)+"="+why, "--base", baseRef, "--json", "--root", root)
	cmd.Dir, cmd.Stderr = root, stderr
	out, err := cmd.Output()
	if err != nil {
		return got, fmt.Errorf("statusgen check-change: %w", err)
	}
	return got, json.Unmarshal(out, &got)
}

// openTyped makes the edit and its record together: either both are committed on the new branch, or
// the checkout is left as it was.
func openTyped(root, rel string, lb loadedBrief, row verifyRow, f RowFacts, cls Classification) int {
	fail := func(code int, format string, args ...any) int {
		_, _ = fmt.Fprintf(stderr, "deskrebaseline: "+format+"\n", args...)
		return code
	}
	now, ok := newCheck(root, *row.Check, f, cls)
	if !ok {
		return fail(deskkit.ExitRefused, "%s classified safe, but there is no concrete edit to make", cls.Verdict)
	}
	content, err := editCheck(lb.Content, now)
	if err != nil {
		return fail(deskkit.ExitRefused, "check %d of %s cannot be edited: %v", row.Num, rel, err)
	}
	stream, nn := streamNNFromPath(lb.Path)
	branch := rebaselineBranch(lb.Path, row.Num)
	if _, taken := gitOutput(root, "-C", root, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); taken {
		return fail(deskkit.ExitRefused, "branch %s exists already", branch)
	}
	var made []string
	undo := func() {
		for _, p := range made {
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(p)))
		}
		if err := os.WriteFile(lb.Path, []byte(lb.Content), 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "deskrebaseline: %s could not be put back: %v\n", rel, err)
		}
	}
	if err := os.WriteFile(lb.Path, []byte(content), 0o644); err != nil {
		undo()
		return fail(deskkit.ExitUnverifiable, "cannot write %s: %v", rel, err)
	}
	change, err := recordCheckChange(root, stream+"/"+nn, row.Num, fmt.Sprintf("%s: %s", cls.Verdict, cls.Reason))
	if err != nil {
		undo()
		return fail(deskkit.ExitUnverifiable, "the change is not on record, so nothing was changed: %v", err)
	}
	own := path.Join("docs/streams", stream, "records", nn)
	for _, p := range change.Files {
		if _, ok := briefstore.RecordOf(p); !ok || path.Dir(p) != own {
			undo()
			return fail(deskkit.ExitRefused, "statusgen wrote %s, which is no record of %s/%s", p, stream, nn)
		}
		made = append(made, p)
	}
	if _, ok := gitOutput(root, "-C", root, "checkout", "-b", branch); !ok {
		undo()
		return fail(deskkit.ExitRefused, "could not create branch %s", branch)
	}
	paths := append([]string{"--", rel}, made...)
	if _, ok := gitOutput(root, append([]string{"-C", root, "add"}, paths...)...); !ok {
		return fail(deskkit.ExitUnverifiable, "could not stage %s", strings.Join(paths[1:], ", "))
	}
	msg := fmt.Sprintf("chore(verify): re-baseline %s/%s check %d (%s)", stream, nn, row.Num, cls.Verdict)
	if _, ok := gitOutput(root, append([]string{"-C", root, "commit", "-m", msg}, paths...)...); !ok {
		return fail(deskkit.ExitUnverifiable, "commit failed")
	}
	before, after := row.Command+"  =>  "+row.Expect, now.Run+"  =>  "+briefstore.ExpectText(now)
	body, err := writePRBody(stream, nn, row.Num, cls, f, before, after, evidenceDate(lb.Content), change.Approve)
	if err != nil {
		return fail(deskkit.ExitUnverifiable, "%v", err)
	}
	defer func() { _ = os.Remove(body) }()
	if change.Approve != "" {
		_, _ = fmt.Fprintf(stdout, "The gate holds this change until the right account has commented:\n%s\n", change.Approve)
	}
	return deskprCreate(root, fmt.Sprintf("re-baseline %s/%s Verify check %d (%s)", stream, nn, row.Num, cls.Verdict), body)
}
