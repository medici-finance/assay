package intake

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskcore/issueflow"
	"github.com/medici-finance/assay/statusgen/tree"
)

func handoff(old string, new ...string) string {
	s := `{"schema":"intake-handoff-v1","item":"o/n#7","opened":"2026-11-01T00:00:00Z","revision":1,"deciding_role":"intake-desk","disposition":"needs-scoping","delivered":false,` +
		`"route":"authoring","successor":"a/01","author_tier":"strong","external_role":"","required_action":"","wake_condition":"","evidence":"o/n#7","verification":null}`
	if new != nil {
		s = strings.Replace(s, old, new[0], 1)
	}
	return s
}

func publishOf(t *testing.T, fs files, pub Publish, is ...*tree.Issue) tree.Plan {
	t.Helper()
	fs[readme] = readmeText
	if is == nil {
		is = []*tree.Issue{issue(7, writer)}
	}
	p, _ := Scan(board(t, fs), Ask{Repos: map[string]*tree.Forge{"o/n": forge(is...), "o/other": forge()}, Publish: &pub})
	return p
}

const comp7 = "docs/streams/issue-loop/issue-7.handoff.json"

func TestPublish(t *testing.T) {
	newer := handoff(`"revision":1`, `"revision":2`)
	log := []byte(handoff("") + "\n\n" + newer + "\nnonsense\n")
	for name, fs := range map[string]files{"a placeholder on file": {file7: ph("todo", "model", "")}, "one this run creates": {}} {
		p := publishOf(t, fs, Publish{Log: log})
		if p.Exit != OK || string(p.Files[comp7]) != newer+"\n" || !strings.Contains(string(p.Files[file7]), "handoff: issue-7.handoff.json\nhandoff-opened: \"2026-11-01T00:00:00Z\"\n") {
			t.Fatalf("%s: exit %d %q\n%s", name, p.Exit, p.Errs, p.Files[file7])
		}
		if last := p.Lines[len(p.Lines)-1]; last != "scan-issues: handoffs: 1 published, 0 unchanged, 1 unpublished" {
			t.Errorf("%s: %s", name, last)
		}
		again := publishOf(t, files{file7: string(p.Files[file7]), comp7: string(p.Files[comp7])}, Publish{Log: log})
		if len(again.Files) != 0 || !strings.Contains(again.Lines[len(again.Lines)-1], "1 unchanged") {
			t.Errorf("%s, once more: %q", name, again.Lines)
		}
	}
	if p := publishOf(t, files{}, Publish{Missing: "denied"}); p.Exit != Refused {
		t.Errorf("a log that cannot be read: exit %d", p.Exit)
	}
	if p := publishOf(t, files{}, Publish{Absent: true}); p.Exit != OK {
		t.Errorf("no log yet: exit %d", p.Exit)
	}
}

// A judgment is about one event. It must not come back for another.
func TestReplay(t *testing.T) {
	mark := "handoff: issue-7.handoff.json\nhandoff-opened: \"2026-11-01T00:00:00Z\"\n"
	later := handoff("2026-11-01T", "2026-11-02T")
	for name, fs := range map[string]files{
		"a later judgment is there":      {file7: ph("todo", "model", mark), comp7: later + "\n"},
		"a later revision is there":      {file7: ph("todo", "model", mark), comp7: handoff(`"revision":1`, `"revision":2`)},
		"used before the issue reopened": {file7: ph("todo", "model", ""), comp7: handoff("")},
		"used, then archived":            {file7: ph("todo", "model", ""), "docs/streams/issue-loop/done/issue-7.handoff.json": handoff("")},
		"another companion":              {file7: ph("todo", "model", "handoff: mine.json\n")},
	} {
		if p := publishOf(t, fs, Publish{Log: []byte(handoff(""))}); len(p.Files) != 0 || !strings.Contains(p.Lines[len(p.Lines)-1], "1 unpublished") {
			t.Errorf("%s: %d files %q", name, len(p.Files), p.Lines)
		}
	}
	if p := publishOf(t, files{file7: ph("todo", "model", ""), comp7: handoff("")}, Publish{Log: []byte(later)}); p.Files[comp7] == nil {
		t.Errorf("a judgment of the new event must pass: %q", p.Errs)
	}
}

// In a public repository no free text gets out, whichever field it hides in.
func TestPublicForms(t *testing.T) {
	base, err := judged([]byte(handoff("")))
	if err != nil {
		t.Fatal(err)
	}
	base.Verification = &issueflow.Handoff{Schema: issueflow.HandoffSchema, Disposition: issueflow.Repair, DecidingRole: "verify-desk", Successor: "o/n#3",
		Source: issueflow.HandoffSource{Repo: "o/n", Brief: "a/01", SourceVersion: "1", SourceRevision: "abc", ReceiptID: "r-1", CaseID: "c/1", Rows: []int{1}, BlockerRef: "#4"}, ObservedAt: now, FreshUntil: now}
	if why := closed(base.IntakeHandoff); why != "" {
		t.Fatalf("a clean judgment is refused: %s", why)
	}
	leaks := 0
	var walk func(v reflect.Value, name string)
	walk = func(v reflect.Value, name string) {
		switch v.Kind() {
		case reflect.Pointer:
			walk(v.Elem(), name)
		case reflect.Struct:
			for i := range v.NumField() {
				if v.Type() != reflect.TypeFor[time.Time]() {
					walk(v.Field(i), name+"."+v.Type().Field(i).Name)
				}
			}
		case reflect.String:
			was := v.String()
			for _, text := range []string{"the client is Acme", "x\ny", "../../secret", strings.Repeat("a", 300)} {
				v.SetString(text)
				leaks++
				if closed(base.IntakeHandoff) == "" {
					t.Errorf("%s lets %q out", name, text)
				}
			}
			v.SetString(was)
		}
	}
	walk(reflect.ValueOf(&base.IntakeHandoff), "")
	if leaks < 80 {
		t.Errorf("only %d fields and texts were tried", leaks)
	}
	free := handoff(`"required_action":""`, `"required_action":"call Acme"`)
	p := publishOf(t, files{file7: ph("todo", "model", "")}, Publish{Log: []byte(free), Public: true, Fix: "; do this"})
	if len(p.Files) != 0 || !strings.Contains(strings.Join(p.Errs, " "), "; do this") || strings.Contains(strings.Join(append(p.Errs, p.Lines...), " "), "Acme") {
		t.Errorf("%q %q", p.Errs, p.Lines)
	}
	if p := publishOf(t, files{file7: ph("todo", "model", "")}, Publish{Log: []byte(free)}); p.Files[comp7] == nil {
		t.Errorf("a private repository may keep the text: %q", p.Errs)
	}
}

// A public scan publishes a judgment made of closed forms only, its verification too. It keeps back one
// with text in any other field, and says which field that is without repeating the text.
//
// regression: F-judged-free-text-public
func TestPublicScanNamesField(t *testing.T) {
	const prose = "see the runbook on the staging host"
	const block = `"verification":{"schema":"verification-handoff-v1","source":{"repo":"o/n","brief":"a/01","source_version":"v1","source_revision":"0123abcd","receipt_id":"receipt-1","case_id":"repair/existing","rows":[1,2],"blocker_ref":"#12"},` +
		`"disposition":"repair","deciding_role":"verify-desk","successor":"o/n#3","external_role":"","required_action":"","observed_at":"2026-11-01T00:00:00Z","fresh_until":"2026-11-02T00:00:00Z"}`
	typed := handoff(`"verification":null`, block)
	scan := func(line string) tree.Plan {
		return publishOf(t, files{file7: ph("todo", "model", "")}, Publish{Log: []byte(line), Public: true})
	}
	for name, line := range map[string]string{"without a verification": handoff(""), "with one": typed} {
		if p := scan(line); p.Exit != OK || string(p.Files[comp7]) != line+"\n" || !strings.Contains(string(p.Files[file7]), "handoff: issue-7.handoff.json\n") {
			t.Errorf("a typed judgment %s is not published as it is: exit %d %q\n%s", name, p.Exit, p.Errs, p.Files[comp7])
		}
	}
	for _, c := range []struct{ field, old, text string }{
		{"deciding_role", `"deciding_role":"intake-desk"`, prose},
		{"author_tier", `"author_tier":"strong"`, prose},
		{"external_role", `"external_role":""`, prose},
		{"successor", `"successor":"a/01"`, prose},
		{"evidence", `"evidence":"o/n#7"`, prose},
		{"evidence", `"evidence":"o/n#7"`, "F-" + strings.Repeat("a", 200)},
		{"verification.source.repo", `"repo":"o/n"`, prose},
		{"verification.source.brief", `"brief":"a/01"`, prose},
		{"verification.source.source_version", `"source_version":"v1"`, prose},
		{"verification.source.source_revision", `"source_revision":"0123abcd"`, prose},
		{"verification.source.receipt_id", `"receipt_id":"receipt-1"`, prose},
		{"verification.source.case_id", `"case_id":"repair/existing"`, prose},
		{"verification.source.blocker_ref", `"blocker_ref":"#12"`, prose},
		{"verification.deciding_role", `"deciding_role":"verify-desk"`, prose},
		{"verification.successor", `"successor":"o/n#3"`, prose},
	} {
		key, _, _ := strings.Cut(c.old, ":")
		line := strings.Replace(typed, c.old, key+`:"`+c.text+`"`, 1)
		if line == typed {
			t.Fatalf("%s: the judgment was not changed", c.field)
		}
		p := scan(line)
		said := strings.Join(append(p.Errs, p.Lines...), "\n")
		if len(p.Files) != 0 || !strings.Contains(said, "o/n#7: "+c.field+" is not one of the closed forms") || !strings.Contains(said, "0 published, 0 unchanged, 1 unpublished") {
			t.Errorf("%s: %d files\n%s", c.field, len(p.Files), said)
		}
		if strings.Contains(said, c.text) {
			t.Errorf("%s: the text got out:\n%s", c.field, said)
		}
	}
}
