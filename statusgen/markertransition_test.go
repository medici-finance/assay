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
			isolateGit(t)
			f := contextFixture(t, nil, func(stage, body string) string {
				switch stage {
				case "original":
					return strings.Replace(body, "`sh check.sh`", previous, 1)
				case "amendment":
					return strings.Replace(body, previous, tc.cell, 1)
				}
				return body
			})
			descriptor := strings.Replace(f.descriptor, "Acceptance-Transition:", "Acceptance-Transition: link=1", 1)
			payload := strings.Replace(f.payload, "transition v1", "transition v2", 1)
			payload = strings.Replace(payload, "amendment=", "link=1\npredecessor="+f.delivery+"\namendment=", 1)
			payload = strings.Replace(payload, "rows=2", "rows=2:"+tc.token, 1)
			if tc.token == "v1" {
				payload = f.payload
			}
			login, _ := HumanLogin("alex")
			f.forge.commentBody = rlCommentJSONWith(login, "User", rlRepo, rlIssue, payload, rlPosted, rlPosted)
			verify, evidence, err := briefSections(f.path)
			if err != nil {
				t.Fatal(err)
			}
			plan, why := protectedAcceptanceFor(verify, evidence, descriptor, f.path)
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
		{"exact", original, delivered, approved, drillDelivery},
		{"other delivery", original, delivered, approved, vfSHA},
		{"other original", original + " edit", delivered, approved, drillDelivery},
		{"other delivered prose", original, delivered + " edit", approved + " edit", drillDelivery},
		{"new target", original, delivered, strings.Replace(approved, "kind-drill", "other", 1), drillDelivery},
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
