package deskkit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// halfRow puts two rows and the front of a third in the ledger. finish appends the rest of it.
func halfRow(t *testing.T, dir string) (finish func()) {
	t.Helper()
	pr := 1
	var b strings.Builder
	for i := range 3 {
		line, err := json.Marshal(Entry{TS: time.Now().UTC().Format(time.RFC3339), Tool: "deskpost", Verb: fmt.Sprint("v", i),
			Repo: "example-org/repo", PR: &pr, Result: ResultOK})
		if err != nil {
			t.Fatal(err)
		}
		b.Write(append(line, '\n'))
	}
	rows := b.String()
	cut := len(rows) - 60
	path := filepath.Join(dir, "audit.jsonl")
	if err := os.WriteFile(path, []byte(rows[:cut]), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return func() {
		if _, err := f.WriteString(rows[cut:]); err != nil {
			t.Error(err)
		}
	}
}

func verbs(entries []Entry, err error) (string, error) {
	var vs []string
	for _, e := range entries {
		vs = append(vs, e.Verb)
	}
	return strings.Join(vs, " "), err
}

// ledgerReaders is every way the desk tools read the ledger, with what each answers for the three
// rows of halfRow. torn is whether it must refuse when the third row stays half.
var ledgerReaders = map[string]struct {
	read func() (string, error)
	want string
	torn bool
}{
	"LoadEntries":   {func() (string, error) { return verbs(LoadEntries()) }, "v0 v1 v2", true},
	"SelectEntries": {func() (string, error) { return verbs(SelectEntries(OnPR("example-org/repo", 1))) }, "v0 v1 v2", true},
	"FirstTS":       {func() (string, error) { ts, err := FirstTS(); return fmt.Sprint(ts != ""), err }, "true", true},
	"the meters": {func() (string, error) {
		points, _, err := readPoints("deskpost", time.Now())
		return fmt.Sprint(len(points)), err
	}, "3", true},
	"LastEntry": {func() (string, error) { e, ok := LastEntry(); return fmt.Sprint(e.Verb, ok), nil }, "v2true", false},
	"TailLines": {func() (string, error) {
		lines, _, err := TailLines(10)
		whole := 0
		for _, l := range lines {
			if json.Valid([]byte(l)) {
				whole++
			}
		}
		return fmt.Sprintf("%d of %d", whole, len(lines)), err
	}, "3 of 3", false},
	"deskaudit recover": {func() (string, error) {
		rec, err := RecoverCorruptAudit()
		return fmt.Sprintf("%d carried, %d quarantined", rec.Carried, rec.Quarantined), err
	}, "3 carried, 0 quarantined", false},
}

// A reader that comes while the last row is half written answers as if it had come a moment later,
// however long the writer takes.
func TestReadersWaitForARowBeingAppended(t *testing.T) {
	for name, r := range ledgerReaders {
		t.Run(name, func(t *testing.T) {
			dir := ledgerDir(t)
			finish := halfRow(t, dir)
			unlock, err := lockAuditAppend(dir)
			if err != nil {
				t.Fatal(err)
			}
			wrote := make(chan struct{})
			go func() {
				defer close(wrote)
				time.Sleep(3 * auditTornGrace)
				finish()
				unlock()
			}()
			got, err := r.read()
			<-wrote
			if err != nil || got != r.want {
				t.Fatalf("got %q, want %q: %v", got, r.want, err)
			}
			if after, err := verbs(LoadEntries()); err != nil || after != "v0 v1 v2" {
				t.Fatalf("the ledger holds %q afterwards: %v", after, err)
			}
		})
	}
}

// A build from before the append lock writes without it. A reader gives its row a moment too.
func TestReaderWaitsForAWriterWithoutTheLock(t *testing.T) {
	old := auditTornGrace
	auditTornGrace = 10 * time.Second // the row comes long before; a busy machine must not fail this
	defer func() { auditTornGrace = old }()
	dir := ledgerDir(t)
	finish := halfRow(t, dir)
	wrote := make(chan struct{})
	go func() { defer close(wrote); time.Sleep(20 * time.Millisecond); finish() }()
	got, err := verbs(LoadEntries())
	<-wrote
	if err != nil || got != "v0 v1 v2" {
		t.Fatalf("got %q: %v", got, err)
	}
}

// A row whose writer is gone is refused in the words it always was, and recovery sets it aside.
func TestTornLastRowIsRefused(t *testing.T) {
	for name, r := range ledgerReaders {
		t.Run(name, func(t *testing.T) {
			dir := ledgerDir(t)
			halfRow(t, dir)
			unlock, err := lockAuditAppend(dir)
			if err != nil {
				t.Fatal(err)
			}
			unlock() // as the kernel does when the writer dies
			got, err := r.read()
			if r.torn {
				if !IsUnverifiable(err) || !strings.Contains(err.Error(), "malformed audit line 3 ") {
					t.Fatalf("got %q, %v; want the refusal of line 3", got, err)
				}
			} else if err != nil || got == r.want {
				t.Fatalf("got %q, %v; a torn row was taken for a whole one", got, err)
			}
		})
	}
}

// Only the end of the ledger can be a row in the making. A bad line anywhere else, and a last one
// that is complete but malformed, is refused although somebody is writing.
func TestMalformedLineIsRefusedBesideAWriter(t *testing.T) {
	good := `{"ts":"2026-11-01T00:00:00Z","tool":"deskpost","result":"ok"}`
	for name, ledger := range map[string]string{
		"in the middle":         good + "\n" + good[:20] + "\n" + good + "\n",
		"at the end":            good + "\n" + good[:20] + "\n",
		"of the wrong type":     good + "\n" + `{"ts":5}`,
		"torn, and appended to": good + "\n" + good[:20] + good + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := ledgerDir(t)
			if err := os.WriteFile(filepath.Join(dir, "audit.jsonl"), []byte(ledger), 0o600); err != nil {
				t.Fatal(err)
			}
			unlock, err := lockAuditAppend(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer unlock()
			if _, err := LoadEntries(); !IsUnverifiable(err) || !strings.Contains(err.Error(), "malformed audit line 2 ") {
				t.Fatalf("got %v, want the refusal of line 2", err)
			}
		})
	}
}

// Log appends under the lock. If a stopped process keeps it, the row is written all the same, and a
// reader that finds a half row does not wait for ever.
func TestAuditAppendLockIsBounded(t *testing.T) {
	old := auditAppendWait
	defer func() { auditAppendWait = old }()
	dir := ledgerDir(t)
	unlock, err := lockAuditAppend(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	auditAppendWait = 50 * time.Millisecond
	start := time.Now()
	if err := Log(Entry{Tool: "deskpost", Result: ResultOK, Verb: "v"}); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < auditAppendWait {
		t.Errorf("Log wrote after %v, without waiting for the lock", took)
	}
	if got, err := verbs(LoadEntries()); err != nil || got != "v" {
		t.Fatalf("got %q: %v", got, err)
	}
	halfRow(t, dir)
	if _, err := LoadEntries(); !IsUnverifiable(err) {
		t.Fatalf("got %v, want a refusal", err)
	}
	if rec, err := RecoverCorruptAudit(); !IsUnverifiable(err) || !reflect.DeepEqual(rec, AuditRecovery{}) {
		t.Fatalf("recovery went ahead beside a writer: %+v, %v", rec, err)
	}
}

// What auditEnd calls whole decides whether a reader waits at all.
func TestAuditEnd(t *testing.T) {
	long := strings.Repeat("x", 3*tailBlockSize)
	for name, c := range map[string]struct {
		ledger string
		whole  bool
	}{
		"empty":                             {"", true},
		"a row":                             {"{}\n", true},
		"a row but for its newline":         {"{}\n{}", true},
		"half a row":                        {"{}\n{", false},
		"only half a row":                   {`{"a`, false},
		"half a row of several blocks":      {"{}\n{\"a\":\"" + long, false},
		"a row of several blocks":           {"{}\n{\"a\":\"" + long + "\"}", true},
		"a line longer than any row may be": {"{}\n" + strings.Repeat("x", tailMaxLine+1), true},
	} {
		path := filepath.Join(t.TempDir(), "audit.jsonl")
		if err := os.WriteFile(path, []byte(c.ledger), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		size, whole, err := auditEnd(f)
		_ = f.Close()
		if err != nil || size != int64(len(c.ledger)) || whole != c.whole {
			t.Errorf("%s: size %d, whole %v, %v", name, size, whole, err)
		}
	}
}
