package deskkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// unreadableRepairRows is every way one row of the repair log can be unreadable, with the words
// the refusal must carry.
var unreadableRepairRows = map[string]struct{ row, want string }{
	"broken JSON":    {`{"brief":"s/1","obligation_id":`, "not valid JSON"},
	"no brief":       {`{"obligation_id":"r1","repair_schema":"repair-obligation-v1","state":"needs-assignment","blocker_kind":"implementation"}`, "no brief"},
	"no id":          {`{"brief":"s/1","repair_schema":"repair-obligation-v1","state":"needs-assignment","blocker_kind":"implementation"}`, "no obligation_id"},
	"no schema":      {`{"brief":"s/1","obligation_id":"r1","state":"needs-assignment","blocker_kind":"implementation"}`, `schema ""`},
	"later schema":   {`{"brief":"s/1","obligation_id":"r1","repair_schema":"repair-obligation-v2","state":"needs-assignment","blocker_kind":"implementation"}`, `schema "repair-obligation-v2"`},
	"unknown state":  {`{"brief":"s/1","obligation_id":"r1","repair_schema":"repair-obligation-v1","state":"parked","blocker_kind":"implementation"}`, `unknown state "parked"`},
	"unknown kind":   {`{"brief":"s/1","obligation_id":"r1","repair_schema":"repair-obligation-v1","state":"needs-assignment","blocker_kind":"cosmic"}`, `unknown blocker_kind "cosmic"`},
	"bad lease time": {`{"brief":"s/1","obligation_id":"r1","repair_schema":"repair-obligation-v1","state":"repairing","blocker_kind":"implementation","lease_ts":"noon"}`, `lease_ts "noon"`},
}

func writeRepairLog(t *testing.T, root, text string) string {
	t.Helper()
	path := filepath.Join(root, RepairLogRel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRepairLogUnreadableRow: a row that cannot be read stops the read and is named by file and
// line, after a blank line and a good row have been counted.
//
// regression: #1923
func TestRepairLogUnreadableRow(t *testing.T) {
	good, err := NewRepairObligation("example-org/app", "s/2", "wr", []int{1}, BlockerImplementation,
		"r", "e", "", "2026-09-20T00:00:00Z").MarshalLine()
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range unreadableRepairRows {
		t.Run(name, func(t *testing.T) {
			path := writeRepairLog(t, t.TempDir(), string(good)+"\n\n"+c.row+"\n")
			rows, err := ReadRepairLog(path)
			if err == nil {
				t.Fatalf("the row was dropped: got %d row(s) and no error", len(rows))
			}
			if want := path + " line 3: " + c.want; !strings.Contains(err.Error(), want) {
				t.Fatalf("error %q does not carry %q", err, want)
			}
		})
	}
}

// TestRepairLogMissing: no log is the answer "no repair is owed"; a log that is there and cannot be
// read is not.
//
// regression: #1923
func TestRepairLogMissing(t *testing.T) {
	t.Setenv(RootsEnv, "")
	root := t.TempDir()
	if got, err := AdmissionObligations(root); err != nil || len(got) != 0 {
		t.Fatalf("a root with no log owes nothing, got %v, %v", got, err)
	}
	if err := os.MkdirAll(filepath.Join(root, RepairLogRel), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := AdmissionObligations(root); err == nil {
		t.Fatal("a log that cannot be opened as a file must be an error")
	}
}

// TestRepairRootsUnread: roots that were not read are never "no repairs".
//
// regression: #1923
func TestRepairRootsUnread(t *testing.T) {
	root := t.TempDir()
	for name, env := range map[string]string{
		"malformed": "not a roots map",
		"absent":    "medici-finance/assay=" + filepath.Join(root, "gone"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(RootsEnv, env)
			got, err := AdmissionObligations(root)
			if err == nil {
				t.Fatalf("DESK_ROOTS=%q read as %v", env, got)
			}
			if name == "absent" && !strings.Contains(err.Error(), "repair root could not be read") {
				t.Fatalf("the absent root was not what stopped the read: %v", err)
			}
		})
	}
}

// TestRunnableRepairs: only the repairs a worker may take now are demand, and the first is named.
//
// regression: #1923
func TestRunnableRepairs(t *testing.T) {
	now := time.Date(2026, 9, 20, 1, 0, 0, 0, time.UTC)
	ob := func(brief, kind string) RepairObligation {
		return NewRepairObligation("example-org/app", brief, "wr-"+brief, []int{1}, kind, "r", "e", "", "2026-09-20T00:00:00Z")
	}
	obligs := []RepairObligation{
		ob("s/1", BlockerEnvironment),
		ob("s/2", BlockerImplementation).Claim("live", now),
		ob("s/3", BlockerImplementation),
		ob("s/4", BlockerCheckDef),
	}
	if n, waiting := RunnableRepairs(obligs, now, 45*time.Minute); n != 2 || waiting != "repair s/3" {
		t.Fatalf("got %d waiting, first %q; want 2, first \"repair s/3\"", n, waiting)
	}
}
