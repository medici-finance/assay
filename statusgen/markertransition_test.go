package main

import (
	"os"
	"strings"
	"testing"
)

// regression: #9396
func TestMarkerTransition(t *testing.T) {
	const previous = "`sh check.sh --offline` with `kind` and `RustFS`"
	const marked = "`cmd: sh check.sh --offline` with `kind` and `RustFS`"
	for _, tc := range []struct{ name, cell, token string }{
		{"approved", marked, "CommandMarker"},
		{"cell padding", " " + marked, "CommandMarker"},
		{"prose edit", marked + " changed", "CommandMarker"},
		{"hidden marker", "<!-- " + marked + " -->", "CommandMarker"},
		{"two markers", strings.Replace(marked, "`kind`", "`cmd: kind`", 1), "CommandMarker"},
		{"span edit", strings.Replace(marked, "--offline", "--other", 1), "CommandMarker"},
		{"different span", strings.Replace(previous, "`kind`", "`cmd: kind`", 1), "CommandMarker"},
		{"ordinary approval", marked, "Command"},
		{"old approval", marked, "v1"},
		{"wrong approval", marked, "Expect"},
		{"unapproved", marked, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, plan, why := markerLink(t, previous, tc.cell, tc.token)
			if tc.name != "approved" {
				if why == "" {
					t.Fatal("unexpected approval")
				}
				return
			}
			if why != "" {
				t.Fatal(why)
			}
			row := briefVerifyRows(plan.Verify)[1]
			if row.Command != "sh check.sh --offline" || row.CommandCell != marked || row.Expect != "exit 1" || plan.Changes != "2=Command" || plan.Revisions["2"] != f.amendment {
				t.Fatalf("incorrect plan: %+v", plan)
			}
		})
	}
}

// markerLink plans one v2 link that turns row 2's prior cell into cell,
// approved as rows=2:<column> ("v1" sends the v1 payload instead, and
// "legacy" keeps the unchained descriptor and its v1 payload).
func markerLink(t *testing.T, prior, cell, column string) (transitionFixture, protectedPlan, string) {
	t.Helper()
	isolateGit(t)
	f := contextFixture(t, nil, func(stage, body string) string {
		switch stage {
		case "original":
			return strings.Replace(body, "`sh check.sh`", prior, 1)
		case "amendment":
			return strings.Replace(body, prior, cell, 1)
		}
		return body
	})
	descriptor := strings.Replace(f.descriptor, "Acceptance-Transition:", "Acceptance-Transition: link=1", 1)
	payload := strings.Replace(f.payload, "transition v1", "transition v2", 1)
	payload = strings.Replace(payload, "amendment=", "link=1\npredecessor="+f.delivery+"\namendment=", 1)
	payload = strings.Replace(payload, "rows=2", "rows=2:"+column, 1)
	switch column {
	case "v1":
		payload = f.payload
	case "legacy":
		descriptor, payload = f.descriptor, f.payload
	}
	login, _ := HumanLogin("alex")
	f.forge.commentBody = rlCommentJSONWith(login, "User", rlRepo, rlIssue, payload, rlPosted, rlPosted)
	verify, evidence, err := briefSections(f.path)
	if err != nil {
		t.Fatal(err)
	}
	plan, why := protectedAcceptanceFor(verify, evidence, descriptor, f.path)
	return f, plan, why
}

// Each case passes briefdoc's marker-only edit check, so only the named
// guard keeps it on the ordinary Command rules, which refuse.
//
// regression: #9396
func TestMarkerGuards(t *testing.T) {
	for _, tc := range []struct{ name, prior, cell, column string }{
		// Pins old.Command == "" || old.ProseLed != "" in markerInsertion:
		// the old cell already names one command, so the marker selects nothing.
		{"unambiguous before", "`sh check.sh --offline` with `x_test.go`", "`cmd: sh check.sh --offline` with `x_test.go`", markerApproval},
		// Pins !isVacuousCommand in markerInsertion: the marked span checks nothing.
		{"vacuous marker", "`kind` then `true`", "`kind` then `cmd: true`", markerApproval},
		// Pins chain != nil in acceptanceStep: an unchained record and its v1
		// approval naming rows=2 never grant a marker.
		{"unchained v1", "`sh check.sh --offline` with `kind` and `RustFS`", "`cmd: sh check.sh --offline` with `kind` and `RustFS`", "legacy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, why := markerLink(t, tc.prior, tc.cell, tc.column)
			if !strings.Contains(why, "one unambiguous code span") {
				t.Fatalf("wanted the ordinary Command refusal, got %q", why)
			}
		})
	}
}

// Like the real row 9 cell, the first span is a bare script path and a later
// span names another script, so briefdoc alone would admit a marker on either.
const (
	drillOriginal  = "`drill.sh` with `kind`, `seed.sh` and `MinIO`"
	drillDelivered = "`drill.sh` with `kind`, `seed.sh` and `RustFS`"
)

// drillChain is the desk-containers/27 shape in a local Git fixture: the
// delivery already changed row 9's prose, the first consumers links amend
// row 10a, and the last link marks span mark of row 9. markerDrill is pinned
// to the fixture and restored afterwards; delivered edits the delivery body.
func drillChain(t *testing.T, consumers int, mark string, delivered func(string) string) *chainFixture {
	t.Helper()
	isolateGit(t)
	opt := vfDefaults()
	opt.evidence = ""
	opt.verify = "| # | Class | Command | Expect | Notes |\n|---|---|---|---|---|\n" +
		"| 9 | gate:model +flow +mutation | " + drillOriginal + " | exit 0 | kept |\n" +
		"| 10a | check | `sh route.sh` | exit 0 | kept |\n"
	root, _ := vfFixture(t, opt)
	path := vfBrief(root)
	body := strings.Replace(getFile(t, path), "schema: brief-v1", "schema: brief-v2\nversion: 1", 1)
	f := &chainFixture{root: root, path: path, issue: rlIssueJSON("<!-- acceptance-transition: " + vfBriefRel + " -->")}
	f.write(t, body)
	vfGit(t, root, vfMailHuman, "remote", "add", "origin", "https://github.com/"+rlRepo+".git")
	vfCommit(t, root, vfMailHuman)
	f.base = vfRev(t, root, "HEAD")
	body = strings.Replace(body, drillOriginal, drillDelivered, 1)
	if delivered != nil {
		body = delivered(body)
	}
	f.write(t, strings.Replace(body, "## Evidence\n", "## Evidence\nExisting evidence.\n", 1))
	vfCommit(t, root, vfMailWorker)
	f.delivery = vfRev(t, root, "HEAD")
	for i := 0; i < consumers; i++ {
		f.amend(t, strings.Replace(f.body, "sh route.sh", "sh route.sh --pinned", 1), "10a:Command", true)
	}
	f.amend(t, strings.Replace(f.body, "`"+mark+"`", "`cmd: "+mark+"`", 1), "9:CommandMarker", true)
	f.bind(t)
	pin := markerDrill
	t.Cleanup(func() { markerDrill = pin })
	markerDrill = markerPin{repo: rlRepo, brief: vfBriefRel, delivery: f.delivery, link: 2, row: "9",
		executable: "drill.sh", sourceCell: acceptanceSHA([]byte(drillOriginal)), deliveredCell: acceptanceSHA([]byte(drillDelivered))}
	return f
}

// The pinned exception through the planner: admitted only at its link, for
// its repository, brief, row and executable, with every other cell of the
// row unchanged. Each refusal case pins exactly one guard; the others hold.
//
// regression: #9396
func TestMarkerDrillChain(t *testing.T) {
	t.Run("admitted", func(t *testing.T) {
		f := drillChain(t, 1, "drill.sh", nil)
		plan, why := f.plan(t)
		if why != "" {
			t.Fatal(why)
		}
		rows := briefVerifyRows(plan.Verify)
		marked := strings.Replace(drillDelivered, "`drill.sh", "`cmd: drill.sh", 1)
		if len(rows) != 2 || rows[0].CommandCell != marked || rows[0].Command != "drill.sh" || plan.Changes != "9=Command,10a=Command" || plan.Revisions["9"] != f.amendments[1] {
			t.Fatalf("bad chain: %+v", plan)
		}
	})
	// Pins chain.number != markerDrill.link from below.
	t.Run("link 1", func(t *testing.T) {
		drillChain(t, 0, "drill.sh", nil).refuse(t, "bound to another link", true)
	})
	// Pins the same comparison from above: link 3 is not link 2.
	t.Run("link 3", func(t *testing.T) {
		drillChain(t, 2, "drill.sh", nil).refuse(t, "bound to another link", true)
	})
	// Pins next.Command == executable: a marker on another script span.
	t.Run("other executable", func(t *testing.T) {
		drillChain(t, 1, "seed.sh", nil).refuse(t, "command marker must retain", true)
	})
	// Pins old.ID == row: the same cells, but the pin names another row.
	t.Run("other row", func(t *testing.T) {
		f := drillChain(t, 1, "drill.sh", nil)
		markerDrill.row = "10a"
		f.refuse(t, "command marker must retain", true)
	})
	t.Run("other repository", func(t *testing.T) {
		f := drillChain(t, 1, "drill.sh", nil)
		markerDrill.repo = "example-org/other-repo"
		f.refuse(t, "another repository or brief", false)
	})
	t.Run("other brief", func(t *testing.T) {
		f := drillChain(t, 1, "drill.sh", nil)
		markerDrill.brief = "docs/streams/vf/brief-02-other.md"
		f.refuse(t, "another repository or brief", false)
	})
	t.Run("row context", func(t *testing.T) {
		f := drillChain(t, 1, "drill.sh", func(body string) string {
			return strings.Replace(body, "exit 0 | kept |", "exit 0 | changed |", 1)
		})
		f.refuse(t, "command marker must retain", true)
	})
}

// The production pin, not the fixture pin, must match the brief's real cells.
func TestMarkerDrillPin(t *testing.T) {
	if markerDrill.repo != "medici-finance/assay" || markerDrill.link != 2 || markerDrill.row != "9" ||
		markerDrill.brief != "docs/streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md" {
		t.Fatalf("unexpected pin: %+v", markerDrill)
	}
}

// Use the actual pre-delivery and delivered Command cells. The fixture
// contains no executable test or live cluster interaction.
func TestMarkerRustFS(t *testing.T) {
	b, err := os.ReadFile("testdata/dc27-marker.txt")
	if err != nil {
		t.Fatal(err)
	}
	original, delivered, ok := strings.Cut(strings.TrimSuffix(string(b), "\n"), "\n")
	if !ok {
		t.Fatal("expected two cells")
	}
	table := func(cell string) string {
		return "| # | Class | Command | Expect |\n|---|---|---|---|\n| 9 | gate:model +flow +mutation | " + cell + " | exit 0 |\n"
	}
	approved := strings.Replace(delivered, "`containers/", "`cmd: containers/", 1)
	for _, tc := range []struct{ name, prior, previous, cell, rev string }{
		{"exact", original, delivered, approved, markerDrill.delivery},
		{"other delivery", original, delivered, approved, vfSHA},
		{"other original", original + " edit", delivered, approved, markerDrill.delivery},
		{"other delivered prose", original, delivered + " edit", approved + " edit", markerDrill.delivery},
		{"new target", original, delivered, strings.Replace(approved, "kind-drill", "other", 1), markerDrill.delivery},
	} {
		t.Run(tc.name, func(t *testing.T) {
			baseline, prior, next := table(tc.prior), table(tc.previous), table(tc.cell)
			src, old, r := briefVerifyRows(baseline)[0], briefVerifyRows(prior)[0], briefVerifyRows(next)[0]
			admitted := markerInsertion(old, r) && markerContext(baseline, prior, next, tc.rev, src, old, r)
			if admitted != (tc.name == "exact") {
				t.Fatalf("admitted=%v", admitted)
			}
		})
	}
}

// Exercise the split shape end-to-end with local Git history and a mock
// forge. Link 2 must preserve link 1 and bind its predecessor.
func TestMarkerAfterConsumer(t *testing.T) {
	isolateGit(t)
	opt := vfDefaults()
	opt.evidence = ""
	opt.verify = "| # | Class | Command | Expect |\n|---|---|---|---|\n" +
		"| 9 | gate:model +flow +mutation | `sh exercise.sh` with `kind` | exit 0 |\n" +
		"| 10a | check | `sh route.sh` | exit 0 |\n"
	root, _ := vfFixture(t, opt)
	path := vfBrief(root)
	body := strings.Replace(getFile(t, path), "schema: brief-v1", "schema: brief-v2\nversion: 1", 1)
	f := &chainFixture{root: root, path: path, issue: rlIssueJSON("<!-- acceptance-transition: " + vfBriefRel + " -->")}
	f.write(t, body)
	vfGit(t, root, vfMailHuman, "remote", "add", "origin", "https://github.com/"+rlRepo+".git")
	vfCommit(t, root, vfMailHuman)
	f.base = vfRev(t, root, "HEAD")
	f.write(t, strings.Replace(body, "## Evidence\n", "## Evidence\nExisting evidence.\n", 1))
	vfCommit(t, root, vfMailWorker)
	f.delivery = vfRev(t, root, "HEAD")
	f.amend(t, strings.Replace(f.body, "sh route.sh", "sh route.sh --pinned", 1), "10a:Command", true)
	f.amend(t, strings.Replace(f.body, "`sh exercise.sh`", "`cmd: sh exercise.sh`", 1), "9:CommandMarker", true)
	f.bind(t)
	plan, why := f.plan(t)
	if why != "" {
		t.Fatal(why)
	}
	rows := briefVerifyRows(plan.Verify)
	if len(rows) != 2 || rows[0].Command != "sh exercise.sh" || rows[1].Command != "sh route.sh --pinned" || plan.Revisions["9"] != f.amendments[1] || plan.Revisions["10a"] != f.amendments[0] || plan.Changes != "9=Command,10a=Command" {
		t.Fatalf("bad chain: %+v", plan)
	}
	f.payloads[1] = strings.Replace(f.payloads[1], f.amendments[0], f.delivery, 1)
	f.refuse(t, "exact transition payload", false)
}
