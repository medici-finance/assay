package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Class-column acceptance transitions: a v2 link may change a row's execution
// class, alone (`Class`) or with its Expect (`Class+Expect`), keeping the
// command, shell, Env and every obligation word.

const (
	classTable = "| # | Class | Shell | Command | Expect |\n|---|---|---|---|---|\n" +
		"| 1 | check | sh | `true` | exit 0 |\n" +
		"| 2 | check +dereference | sh | `true` | exit 0 |\n"
	classRow2  = "| 2 | check +dereference | sh | `true` | exit 0 |"
	classModel = "| 2 | gate:model +dereference | sh | `true` | exit 0 |"
)

// classTo replaces row 2 of the delivered body with row.
func classTo(row string) func(string) string {
	return func(b string) string { return strings.Replace(b, classRow2, row, 1) }
}

// regression: class-transition
func TestClassOnlyTransition(t *testing.T) {
	f := envChainFixture(t, classTable, classTo(classModel), "2:Class")
	p, why := f.plan(t)
	if why != "" {
		t.Fatal(why)
	}
	want := strings.Replace(classTable, classRow2, classModel, 1)
	if strings.TrimSpace(p.Verify) != strings.TrimSpace(want) {
		t.Fatalf("effective table is not the original with row 2's Class alone rewritten:\n%s", p.Verify)
	}
	rows := briefVerifyRows(p.Verify)
	if rows[1].Class != classGateModel || !reflect.DeepEqual(rows[1].Obligations, briefVerifyRows(classTable)[1].Obligations) {
		t.Fatalf("effective row 2 %+v", rows[1])
	}
	if p.Changes != "2=Class" || !reflect.DeepEqual(p.Revisions, map[string]string{"2": f.amendments[0]}) {
		t.Fatalf("changes %q revisions %v", p.Changes, p.Revisions)
	}
	// The run executes every original row against the effective table and
	// names the Class change in its receipt; the change earns no credit.
	vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
	vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)
	descriptor := filepath.Join(t.TempDir(), "record.txt")
	if err := os.WriteFile(descriptor, []byte(f.descriptor), 0600); err != nil {
		t.Fatal(err)
	}
	result, diag := captureVerifyrun(t, []string{"--root", f.root, "--brief", f.path, "--acceptance-record", descriptor, "--acceptance-forge"})
	if result.code != 0 {
		t.Fatalf("execution %d %s", result.code, diag)
	}
	_, ev, err := briefSections(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains("\n"+ev+"\n", "\nAcceptance-Changes: 2=Class\n") {
		t.Fatalf("missing Class receipt for row 2:\n%s", ev)
	}
	witnessed := parseEvidenceRows(ev)
	for _, id := range []string{"1", "2"} {
		if len(witnessed[id]) != 1 || witnessCommandOf(witnessed[id][0].Text) != "true" {
			t.Fatalf("row %s not executed once: %s", id, ev)
		}
	}
}

// regression: class-transition
func TestClassExpectTransition(t *testing.T) {
	next := "| 2 | gate:model +dereference | sh | `true` | exit 0; the model lane attests |"
	f := envChainFixture(t, classTable, classTo(next), "2:Class+Expect")
	p, why := f.plan(t)
	if why != "" {
		t.Fatal(why)
	}
	if strings.TrimSpace(p.Verify) != strings.TrimSpace(strings.Replace(classTable, classRow2, next, 1)) {
		t.Fatalf("effective table:\n%s", p.Verify)
	}
	if p.Changes != "2=Class+Expect" {
		t.Fatalf("changes %q", p.Changes)
	}
}

// regression: class-transition
func TestClassTransitionGuards(t *testing.T) {
	retain := "a Class change must retain the row's command, shell and obligations"
	exact := "human approval does not name the exact transition payload"
	legacyRule := "only command-only or Expect-only original-row changes are supported"
	human := classTable + "| 3 | gate:human | sh | `true` | exit 0 |\n"
	for _, tc := range []struct {
		name, want, rows, table string
		structural              bool
		edit, drift             func(string) string
		after                   func(*chainFixture)
	}{
		{name: "unnamed", want: "human approval omits a changed Class: row 1", rows: "2:Class", edit: func(b string) string {
			b = classTo(classModel)(b)
			return strings.Replace(b, "| 1 | check |", "| 1 | check:ci |", 1)
		}},
		{name: "wrong-column", want: exact, rows: "2:Command", edit: classTo(classModel)},
		{name: "expect-unnamed", want: exact, rows: "2:Class", edit: classTo("| 2 | gate:model +dereference | sh | `true` | exit 0 and more |")},
		{name: "class-as-pair", want: exact, rows: "2:Class+Expect", edit: classTo(classModel)},
		{name: "v1", want: "v1 approval cannot authorize Class", rows: "2:Class", edit: classTo(classModel),
			after: func(f *chainFixture) { f.payloads[0] = envV1Payload(f, "2") }},
		{name: "legacy", want: legacyRule, rows: "2:Class", structural: true, edit: classTo(classModel), after: func(f *chainFixture) {
			f.descriptor = strings.Replace(f.descriptor, "Acceptance-Transition: link=1 ", "Acceptance-Transition: ", 1)
		}},
		{name: "command", want: legacyRule, rows: "2:Class", structural: true, edit: classTo("| 2 | gate:model +dereference | sh | `true && true` | exit 0 |")},
		{name: "shell", want: retain, rows: "2:Class", structural: true, edit: classTo("| 2 | gate:model +dereference | pwsh | `true` | exit 0 |")},
		{name: "obligation", want: retain, rows: "2:Class", structural: true, edit: classTo("| 2 | gate:model | sh | `true` | exit 0 |")},
		{name: "unknown-word", want: retain, rows: "2:Class", structural: true, edit: classTo("| 2 | gate:model +dereference +bogus | sh | `true` | exit 0 |")},
		{name: "unknown-class", want: "a Class change must name a known row class", rows: "2:Class", structural: true, edit: classTo("| 2 | gate:robot +dereference | sh | `true` | exit 0 |")},
		{name: "from-human", want: "a gate:human row cannot change class", rows: "3:Class", table: human, structural: true, edit: func(b string) string {
			return strings.Replace(b, "| 3 | gate:human |", "| 3 | check |", 1)
		}},
		{name: "drifted", want: "a changed class must still carry its complete prior definition", rows: "2:Class+Expect", structural: true,
			drift: classTo("| 2 | check +dereference | sh | `true` | exit 0 and more |"),
			edit: func(b string) string {
				return strings.Replace(b, "| 2 | check +dereference | sh | `true` | exit 0 and more |", "| 2 | gate:model +dereference | sh | `true` | exit 0 and more |", 1)
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := classTable
			if tc.table != "" {
				table = tc.table
			}
			f := envDriftFixture(t, table, tc.drift, tc.edit, tc.rows)
			if tc.after != nil {
				tc.after(f)
			}
			f.refuse(t, tc.want, tc.structural)
		})
	}
}
