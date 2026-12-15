package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/briefdoc"
)

// Env-only acceptance transitions (verifyrun-services/04, decision #8271 D7).

const (
	envTable = "| # | Class | Shell | Env | Command | Expect |\n|---|---|---|---|---|---|\n" +
		"| 1 | check | sh | host | `true` | exit 0 |\n" +
		"| 2 | check | sh | host | `true` | exit 0 |\n" +
		"| 3 | check | sh | host:runner | `true` | exit 0 |\n"
	envBareTable = "| # | Class | Command | Expect |\n|---|---|---|---|\n" +
		"| 1 | check | `true` | exit 0 |\n" +
		"| 2 | check | `true` | exit 0 |\n" +
		"| 3 | check:ci | `true` | exit 0 |\n"
	envAddedTable = "| # | Class | Env | Command | Expect |\n|---|---|---|---|---|\n" +
		"| 1 | check | %s | `true` | exit 0 |\n" +
		"| 2 | check | %s | `true` | exit 0 |\n" +
		"| 3 | check:ci | %s | `true` | exit 0 |\n"
	envService = "service:disposable-postgres"
)

// envChainFixture delivers table in a brief-v2 brief, then records one
// approved link whose amendment is edit applied to the delivered body.
func envChainFixture(t *testing.T, table string, edit func(string) string, rows string) *chainFixture {
	t.Helper()
	return envDriftFixture(t, table, nil, edit, rows)
}

// envDriftFixture is envChainFixture whose delivery commit also applies drift
// to the body, so the delivered table can differ from the original one.
func envDriftFixture(t *testing.T, table string, drift, edit func(string) string, rows string) *chainFixture {
	t.Helper()
	o := vfDefaults()
	o.evidence = ""
	o.status = "verified"
	o.verified = "2026-08-13 human:alex"
	o.verify = table
	root, _ := vfFixture(t, o)
	path := vfBrief(root)
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	body := strings.Replace(string(raw), "schema: brief-v1", "schema: brief-v2\nversion: 1", 1)
	f := &chainFixture{root: root, path: path, body: body, replies: map[int]string{}, issue: rlIssueJSON("<!-- acceptance-transition: " + vfBriefRel + " -->")}
	f.write(t, body)
	vfGit(t, root, vfMailHuman, "remote", "add", "origin", "https://github.com/"+rlRepo+".git")
	vfCommit(t, root, vfMailHuman)
	f.base = vfRev(t, root, "HEAD")
	f.write(t, strings.Replace(body, "## Evidence\n", "## Evidence\nHistorical result retained.\n", 1))
	if drift != nil {
		f.write(t, drift(f.body))
	}
	vfCommit(t, root, vfMailWorker)
	f.delivery = vfRev(t, root, "HEAD")
	f.amend(t, edit(f.body), rows, true)
	f.bind(t)
	return f
}

// envRowsOf maps each compiled row ID to its Env cell.
func envRowsOf(table string) map[string]string {
	out := map[string]string{}
	for _, r := range briefdoc.CompileVerification(table) {
		out[r.ID] = r.EnvCell
	}
	return out
}

// regression: #8271
func TestEnvOnlyTransition(t *testing.T) {
	f := envChainFixture(t, envTable, func(body string) string {
		return strings.Replace(body, "| 1 | check | sh | host |", "| 1 | check | sh | "+envService+" |", 1)
	}, "1:Env")
	p, why := f.plan(t)
	if why != "" {
		t.Fatal(why)
	}
	if got := envRowsOf(p.Verify); !reflect.DeepEqual(got, map[string]string{"1": envService, "2": "host", "3": "host:runner"}) {
		t.Fatalf("effective Env cells %v", got)
	}
	if !reflect.DeepEqual(briefVerifyRows(p.Verify), briefVerifyRows(envTable)) {
		t.Fatalf("effective table changed a non-Env cell:\n%s", p.Verify)
	}
	want := strings.Replace(envTable, "| 1 | check | sh | host |", "| 1 | check | sh | "+envService+" |", 1)
	if strings.TrimSpace(p.Verify) != strings.TrimSpace(want) {
		t.Fatalf("effective table is not the original with row 1's Env alone rewritten:\n%s", p.Verify)
	}
	if !reflect.DeepEqual(p.Revisions, map[string]string{"1": f.amendments[0]}) {
		t.Fatalf("revisions %v", p.Revisions)
	}
	// The run executes every original row against the effective table.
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
	if !strings.Contains("\n"+ev+"\n", "\nAcceptance-Changes: 1=Env\n") {
		t.Fatal("missing Env-only receipt for row 1")
	}
	rows := parseEvidenceRows(ev)
	for _, id := range []string{"1", "2", "3"} {
		if len(rows[id]) != 1 || witnessCommandOf(rows[id][0].Text) != "true" {
			t.Fatalf("row %s not executed once: %s", id, ev)
		}
	}
}

// regression: #8271
func TestEnvTransitionRefusals(t *testing.T) {
	row1 := "| 1 | check | sh | host | `true` | exit 0 |"
	for _, tc := range []struct {
		name, want, rows string
		structural       bool
		edit             func(string) string
		after            func(*chainFixture)
	}{
		{name: "unnamed", want: "human approval omits a changed Env: row 2", rows: "1:Env", edit: func(b string) string {
			b = strings.Replace(b, row1, "| 1 | check | sh | "+envService+" | `true` | exit 0 |", 1)
			return strings.Replace(b, "| 2 | check | sh | host |", "| 2 | check | sh | "+envService+" |", 1)
		}},
		{name: "wrong-column", want: "human approval does not name the exact transition payload", rows: "1:Command", edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check | sh | "+envService+" | `true` | exit 0 |", 1)
		}},
		{name: "v1-typed", want: "v1 approval cannot authorize Env", rows: "1:Env", edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check | sh | "+envService+" | `true` | exit 0 |", 1)
		}, after: func(f *chainFixture) { f.payloads[0] = envV1Payload(f, "1:Env") }},
		{name: "v1", want: "v1 approval cannot authorize Env", rows: "1:Env", edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check | sh | "+envService+" | `true` | exit 0 |", 1)
		}, after: func(f *chainFixture) { f.payloads[0] = envV1Payload(f, "1") }},
		{name: "legacy", want: "Env changes require a v2 approval chain", rows: "1:Env", structural: true, edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check | sh | "+envService+" | `true` | exit 0 |", 1)
		}, after: func(f *chainFixture) {
			f.descriptor = strings.Replace(f.descriptor, "Acceptance-Transition: link=1 ", "Acceptance-Transition: ", 1)
		}},
		{name: "command", want: "an Env change cannot combine with another cell change in one link: row 1", rows: "1:Env", structural: true, edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check | sh | "+envService+" | `true && true` | exit 0 |", 1)
		}},
		{name: "expect", want: "an Env change cannot combine with another cell change in one link: row 1", rows: "1:Env", structural: true, edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check | sh | "+envService+" | `true` | exit 0 and checked |", 1)
		}},
		{name: "class", want: "only command-only or Expect-only original-row changes are supported", rows: "1:Env", structural: true, edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check:ci | sh | "+envService+" | `true` | exit 0 |", 1)
		}},
		{name: "obligations", want: "only command-only or Expect-only original-row changes are supported", rows: "1:Env", structural: true, edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check +flow | sh | "+envService+" | `true` | exit 0 |", 1)
		}},
		{name: "shell", want: "only command-only or Expect-only original-row changes are supported", rows: "1:Env", structural: true, edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | check | pwsh | "+envService+" | `true` | exit 0 |", 1)
		}},
		{name: "raw-class-cell", want: "an Env change cannot combine with another cell change in one link: row 1", rows: "1:Env", structural: true, edit: func(b string) string {
			return strings.Replace(b, row1, "| 1 | `check` | sh | "+envService+" | `true` | exit 0 |", 1)
		}},
		{name: "header", want: "table-layout changes are unsupported", rows: "1:Env", structural: true, edit: func(b string) string {
			b = strings.Replace(b, "| # | Class | Shell | Env | Command | Expect |\n|---|---|---|---|---|---|", "| # | Class | Shell | Env | Command | Expect | Note |\n|---|---|---|---|---|---|---|", 1)
			b = strings.Replace(b, row1, "| 1 | check | sh | "+envService+" | `true` | exit 0 | x |", 1)
			b = strings.Replace(b, "| 2 | check | sh | host | `true` | exit 0 |", "| 2 | check | sh | host | `true` | exit 0 | |", 1)
			return strings.Replace(b, "| 3 | check | sh | host:runner | `true` | exit 0 |", "| 3 | check | sh | host:runner | `true` | exit 0 | |", 1)
		}},
		{name: "reorder", want: "table-layout changes are unsupported", rows: "1:Env", structural: true, edit: func(b string) string {
			b = strings.Replace(b, "| # | Class | Shell | Env |", "| # | Class | Env | Shell |", 1)
			b = strings.Replace(b, row1, "| 1 | check | "+envService+" | sh | `true` | exit 0 |", 1)
			b = strings.Replace(b, "| 2 | check | sh | host |", "| 2 | check | host | sh |", 1)
			return strings.Replace(b, "| 3 | check | sh | host:runner |", "| 3 | check | host:runner | sh |", 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := envChainFixture(t, envTable, tc.edit, tc.rows)
			if tc.after != nil {
				tc.after(f)
			}
			f.refuse(t, tc.want, tc.structural)
		})
	}
}

// envV1Payload is a v1 approval of the fixture's single link.
func envV1Payload(f *chainFixture, rows string) string {
	return fmt.Sprintf("Approve acceptance-transition v1\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\namendment=%s\nrows=%s", rlRepo, vfBriefRel, f.delivery, f.base, f.base, f.amendments[0], rows)
}

// regression: #8271
func TestEnvColumnAdded(t *testing.T) {
	added := func(one, two, three string) func(string) string {
		return func(b string) string {
			return strings.Replace(b, envBareTable, fmt.Sprintf(envAddedTable, one, two, three), 1)
		}
	}
	t.Run("named", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, added(envService, "", ""), "1:Env")
		p, why := f.plan(t)
		if why != "" {
			t.Fatal(why)
		}
		if strings.TrimSpace(p.Verify) != strings.TrimSpace(fmt.Sprintf(envAddedTable, envService, "", "")) {
			t.Fatalf("effective table:\n%s", p.Verify)
		}
		if got := envRowsOf(p.Verify); !reflect.DeepEqual(got, map[string]string{"1": envService, "2": "", "3": ""}) {
			t.Fatalf("effective Env cells %v", got)
		}
		if !reflect.DeepEqual(briefVerifyRows(p.Verify), briefVerifyRows(envBareTable)) {
			t.Fatalf("effective table changed a non-Env cell:\n%s", p.Verify)
		}
	})
	t.Run("both-named", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, added(envService, "host", ""), "1:Env,2:Env")
		p, why := f.plan(t)
		if why != "" {
			t.Fatal(why)
		}
		if p.Changes != "1=Env,2=Env" {
			t.Fatalf("changes %q, want 1=Env,2=Env", p.Changes)
		}
		if got := envRowsOf(p.Verify); !reflect.DeepEqual(got, map[string]string{"1": envService, "2": "host", "3": ""}) {
			t.Fatalf("effective Env cells %v", got)
		}
	})
	t.Run("unnamed-non-empty", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, added(envService, "host", ""), "1:Env")
		f.refuse(t, "human approval omits a changed Env: row 2", false)
	})
	t.Run("layout-only", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, func(b string) string {
			b = added("", "", "")(b)
			return strings.Replace(b, "| 1 | check |  | `true` | exit 0 |", "| 1 | check |  | `true && true` | exit 0 |", 1)
		}, "1:Command")
		f.refuse(t, "table-layout changes are unsupported", true)
	})
	t.Run("second-column", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, func(b string) string {
			b = strings.Replace(b, "| # | Class | Command | Expect |\n|---|---|---|---|", "| # | Class | Env | Shell | Command | Expect |\n|---|---|---|---|---|---|", 1)
			b = strings.Replace(b, "| 1 | check |", "| 1 | check | "+envService+" | sh |", 1)
			b = strings.Replace(b, "| 2 | check |", "| 2 | check | | sh |", 1)
			return strings.Replace(b, "| 3 | check:ci |", "| 3 | check:ci | | sh |", 1)
		}, "1:Env")
		f.refuse(t, "table-layout changes are unsupported", true)
	})
}

// regression: #8271
func TestEnvDriftRefusals(t *testing.T) {
	row1 := "| 1 | check | sh | host | `true` | exit 0 |"
	link := func(b string) string {
		return strings.Replace(b, "| 1 | check | sh | tree |", "| 1 | check | sh | "+envService+" |", 1)
	}
	for _, tc := range []struct {
		name, want string
		structural bool
		table      string
		drift      func(string) string
		edit       func(string) string
	}{
		{name: "supplemental-row", want: "supplemental rows cannot be amended or promoted", structural: true,
			table: strings.Replace(envTable, "| 3 | check | sh | host:runner | `true` | exit 0 |\n", "", 1),
			drift: func(b string) string {
				return strings.Replace(b, "| 2 | check | sh | host | `true` | exit 0 |\n", "| 2 | check | sh | host | `true` | exit 0 |\n| 3 | check | sh | host | `true` | exit 0 |\n", 1)
			},
			edit: func(b string) string {
				return strings.Replace(b, "| 3 | check | sh | host |", "| 3 | check | sh | "+envService+" |", 1)
			}},
		{name: "env-drifted-at-delivery", want: "a changed Env must still carry its complete prior definition", structural: true,
			table: envTable,
			drift: func(b string) string {
				return strings.Replace(b, row1, "| 1 | check | sh | tree | `true` | exit 0 |", 1)
			},
			edit: link},
		{name: "expect-drifted-at-delivery", want: "a changed Env must still carry its complete prior definition", structural: true,
			table: envTable,
			drift: func(b string) string {
				return strings.Replace(b, row1, "| 1 | check | sh | host | `true` | exit 0 or 1 |", 1)
			},
			edit: func(b string) string {
				return strings.Replace(b, "| 1 | check | sh | host | `true` | exit 0 or 1 |", "| 1 | check | sh | "+envService+" | `true` | exit 0 or 1 |", 1)
			}},
		{name: "layout-drifted-at-delivery", want: "table-layout changes are unsupported", structural: true,
			table: envBareTable,
			drift: func(b string) string {
				return strings.Replace(b, "| # | Class | Command | Expect |\n|---|---|---|---|", "| # | Class | Expect | Command |\n|---|---|---|---|", 1)
			},
			edit: func(b string) string {
				b = strings.Replace(b, "| # | Class | Expect | Command |\n|---|---|---|---|", "| # | Class | Env | Expect | Command |\n|---|---|---|---|---|", 1)
				b = strings.Replace(b, "| 1 | check | `true` | exit 0 |", "| 1 | check | "+envService+" | `true` | exit 0 |", 1)
				b = strings.Replace(b, "| 2 | check | `true` | exit 0 |", "| 2 | check | | `true` | exit 0 |", 1)
				return strings.Replace(b, "| 3 | check:ci | `true` | exit 0 |", "| 3 | check:ci | | `true` | exit 0 |", 1)
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := "1:Env"
			if tc.name == "supplemental-row" {
				rows = "3:Env"
			}
			f := envDriftFixture(t, tc.table, tc.drift, tc.edit, rows)
			f.refuse(t, tc.want, tc.structural)
		})
	}
}

// regression: #8271
func TestEnvAddedColumnGuards(t *testing.T) {
	second := "\n| # | Class | Command | Expect |\n|---|---|---|---|\n| 9 | check | `true` | exit 0 |\n"
	short := strings.Replace(envBareTable, "| 3 | check:ci | `true` | exit 0 |", "| 3 | check:ci | `true` |", 1)
	shortAdded := strings.Replace(fmt.Sprintf(envAddedTable, envService, "", ""), "| 3 | check:ci |  | `true` | exit 0 |", "| 3 | check:ci |  | `true` |", 1)
	for _, tc := range []struct {
		name, want, table string
		edit              func(string) string
	}{
		{name: "second-table", want: "cannot add the Env column to the original table", table: envBareTable + second,
			edit: func(b string) string {
				return strings.Replace(b, envBareTable+second, fmt.Sprintf(envAddedTable, envService, "", "")+second, 1)
			}},
		{name: "short-row", want: "cannot add the Env column to the original table", table: short,
			edit: func(b string) string { return strings.Replace(b, short, shortAdded, 1) }},
		{name: "not-an-env-column", want: "table-layout changes are unsupported", table: envBareTable,
			edit: func(b string) string {
				b = strings.Replace(b, "| # | Class | Command | Expect |\n|---|---|---|---|", "| # | Class | Note | Command | Expect |\n|---|---|---|---|---|", 1)
				b = strings.Replace(b, "| 1 | check |", "| 1 | check | x |", 1)
				b = strings.Replace(b, "| 2 | check |", "| 2 | check | |", 1)
				return strings.Replace(b, "| 3 | check:ci |", "| 3 | check:ci | |", 1)
			}},
		{name: "reordered-and-added", want: "table-layout changes are unsupported", table: envBareTable,
			edit: func(b string) string {
				b = strings.Replace(b, "| # | Class | Command | Expect |\n|---|---|---|---|", "| # | Command | Class | Env | Expect |\n|---|---|---|---|---|", 1)
				b = strings.Replace(b, "| 1 | check | `true` | exit 0 |", "| 1 | `true` | check | "+envService+" | exit 0 |", 1)
				b = strings.Replace(b, "| 2 | check | `true` | exit 0 |", "| 2 | `true` | check | | exit 0 |", 1)
				return strings.Replace(b, "| 3 | check:ci | `true` | exit 0 |", "| 3 | `true` | check:ci | | exit 0 |", 1)
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := envChainFixture(t, tc.table, tc.edit, "1:Env")
			f.refuse(t, tc.want, strings.HasPrefix(tc.want, "table-layout"))
		})
	}
}

// regression: #8271
func TestEnvRowContextGuards(t *testing.T) {
	const mixed = "an Env change cannot combine with another cell change in one link: row 1"
	row1 := "| 1 | check | sh | host | `true` | exit 0 |"
	shortRow := "| 1 | check | sh | host | `true` |"
	shortChanged := "| 1 | check | sh | " + envService + " | `true` |"
	for _, tc := range []struct {
		name, table string
		edit        func(string) string
	}{
		{name: "short-row", table: strings.Replace(envTable, row1, shortRow, 1),
			edit: func(b string) string { return strings.Replace(b, shortRow, shortChanged, 1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := envChainFixture(t, tc.table, tc.edit, "1:Env")
			f.refuse(t, mixed, true)
		})
	}
}

// regression: #8271
func TestEnvChainOrdering(t *testing.T) {
	link := func(t *testing.T, f *chainFixture, edit func(string) string, rows string) {
		t.Helper()
		f.amend(t, edit(f.body), rows, true)
	}
	t.Run("add-column-then-command", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, func(b string) string {
			return strings.Replace(b, envBareTable, fmt.Sprintf(envAddedTable, envService, "", ""), 1)
		}, "1:Env")
		link(t, f, func(b string) string {
			return strings.Replace(b, "| 2 | check |  | `true` |", "| 2 | check |  | `true && true` |", 1)
		}, "2:Command")
		p, why := f.plan(t)
		if why != "" {
			t.Fatal(why)
		}
		if got := envRowsOf(p.Verify); !reflect.DeepEqual(got, map[string]string{"1": envService, "2": "", "3": ""}) {
			t.Fatalf("effective Env cells %v", got)
		}
		if rows := briefVerifyRows(p.Verify); rows[1].Command != "true && true" || p.Revisions["1"] != f.amendments[0] || p.Revisions["2"] != f.amendments[1] {
			t.Fatalf("plan %+v", p)
		}
	})
	t.Run("add-column-then-env-same-row", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, func(b string) string {
			return strings.Replace(b, envBareTable, fmt.Sprintf(envAddedTable, envService, "", ""), 1)
		}, "1:Env")
		link(t, f, func(b string) string {
			return strings.Replace(b, "| 1 | check | "+envService+" |", "| 1 | check | host |", 1)
		}, "1:Env")
		p, why := f.plan(t)
		if why != "" {
			t.Fatal(why)
		}
		if got := envRowsOf(p.Verify); !reflect.DeepEqual(got, map[string]string{"1": "host", "2": "", "3": ""}) || p.Revisions["1"] != f.amendments[1] {
			t.Fatalf("effective Env cells %v revisions %v", got, p.Revisions)
		}
	})
	t.Run("add-column-then-env-other-row", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, func(b string) string {
			return strings.Replace(b, envBareTable, fmt.Sprintf(envAddedTable, envService, "", ""), 1)
		}, "1:Env")
		link(t, f, func(b string) string {
			return strings.Replace(b, "| 2 | check |  |", "| 2 | check | host |", 1)
		}, "2:Env")
		p, why := f.plan(t)
		if why != "" {
			t.Fatal(why)
		}
		if got := envRowsOf(p.Verify); !reflect.DeepEqual(got, map[string]string{"1": envService, "2": "host", "3": ""}) || p.Revisions["1"] != f.amendments[0] || p.Revisions["2"] != f.amendments[1] {
			t.Fatalf("effective Env cells %v revisions %v", got, p.Revisions)
		}
	})
	t.Run("command-then-add-column", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, func(b string) string {
			return strings.Replace(b, "| 2 | check | `true` |", "| 2 | check | `true && true` |", 1)
		}, "2:Command")
		link(t, f, func(b string) string {
			return strings.Replace(b, strings.Replace(envBareTable, "| 2 | check | `true` |", "| 2 | check | `true && true` |", 1),
				fmt.Sprintf(strings.Replace(envAddedTable, "| 2 | check | %s | `true` |", "| 2 | check | %s | `true && true` |", 1), envService, "", ""), 1)
		}, "1:Env")
		p, why := f.plan(t)
		if why != "" {
			t.Fatal(why)
		}
		if got := envRowsOf(p.Verify); !reflect.DeepEqual(got, map[string]string{"1": envService, "2": "", "3": ""}) {
			t.Fatalf("effective Env cells %v", got)
		}
		if rows := briefVerifyRows(p.Verify); rows[1].Command != "true && true" {
			t.Fatalf("lost the first link's command: %+v", rows[1])
		}
	})
	t.Run("second-link-unnamed-env", func(t *testing.T) {
		f := envChainFixture(t, envBareTable, func(b string) string {
			return strings.Replace(b, envBareTable, fmt.Sprintf(envAddedTable, envService, "", ""), 1)
		}, "1:Env")
		link(t, f, func(b string) string {
			b = strings.Replace(b, "| 1 | check | "+envService+" |", "| 1 | check | host |", 1)
			return strings.Replace(b, "| 2 | check |  |", "| 2 | check | host |", 1)
		}, "1:Env")
		f.refuse(t, "human approval omits a changed Env: row 2", false)
	})
}

// regression: #8669
func TestAcceptanceChangesEnv(t *testing.T) {
	// Each column can change in a separate link. The receipt summarizes
	// net changes in table order, including only rows with revisions.
	revisions := map[string]string{"1": "rev1", "2": "rev2"}
	// Row 1 changed command and Env, row 2 only Env. Row 3 has no revision.
	effective := strings.ReplaceAll(envTable, " | host |", " | "+envService+" |")
	effective = strings.Replace(effective, "host:runner", "host", 1)
	effective = strings.Replace(effective, "`true`", "`true && true`", 1)
	if got := acceptanceChanges(envTable, effective, revisions); got != "1=Command+Env,2=Env" {
		t.Fatalf("changes %q, want 1=Command+Env,2=Env", got)
	}
	effective = strings.Replace(effective, "exit 0", "exit 0 and checked", 1)
	if got := acceptanceChanges(envTable, effective, revisions); got != "1=Command+Expect+Env,2=Env" {
		t.Fatalf("changes %q, want 1=Command+Expect+Env,2=Env", got)
	}
	if got := acceptanceChanges(envTable, envTable, revisions); got != "" {
		t.Fatalf("reverted changes still in receipt: %q", got)
	}
}
