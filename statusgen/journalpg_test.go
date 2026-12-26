package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func journalFixture(t *testing.T) (string, protectedPlan, []byte) {
	t.Helper()
	table := getFile(t, "testdata/journalpg.md")
	amendment := strings.Repeat("a", 40)
	p := protectedPlan{
		Delivery: journalDelivery, DeliveryParent: journalParent, Original: journalParent,
		Verify: strings.Split(table, "\n| 8 |")[0], Changes: journalChanges,
		Revisions: map[string]string{"1": amendment, "2": amendment, "4": amendment, "5": amendment, "6": journalFirst, "7": amendment},
		Added:     []checkFinding{{ID: "8", State: stateAuthorAdded}},
	}
	check := strings.Replace(checkJSON(1, fixtureRun, fixtureSource, journalBrief, "m"), "example-org/one", "medici-finance/assay", 1)
	return table, p, []byte(check)
}

// regression: #9588
func TestJournalPGPlan(t *testing.T) {
	table, p, check := journalFixture(t)
	link := &transitionLink{number: 2, predecessor: journalFirst}
	if !journalLink(journalDelivery, journalParent, journalParent, link, table) {
		t.Fatal("pinned table refused")
	}
	for _, bad := range []string{strings.Replace(table, "tree", "", 1), strings.ReplaceAll(table, laneDSNCell, "tree"), table + " extra"} {
		if journalLink(journalDelivery, journalParent, journalParent, link, bad) {
			t.Fatal("table drift admitted")
		}
	}
	link.number++
	if journalLink(journalDelivery, journalParent, journalParent, link, table) {
		t.Fatal("wrong link admitted")
	}
	rows, nums := protectedRows(p, table)
	if err := journalPlan(check, p, table, rows); err != nil {
		t.Fatal(err)
	}
	if err := comparisonPlan(p, p.Delivery, p.DeliveryParent, rows, nums, table, check); err != nil {
		t.Fatal(err)
	}
	if hostBaselinePlan(p, p.Delivery, p.DeliveryParent, rows, nums) == nil {
		t.Fatal("host admitted journal")
	}
	if journalPlan([]byte(validCheck), p, table, rows) == nil || journalPlan(check, p, table, rows[:7]) == nil {
		t.Fatal("lost identity or grants execution")
	}
	if len(journalComparisons()) != 7 || journalComparisons()["8"] {
		t.Fatal("supplemental row promoted")
	}
	for _, mutation := range []func(*protectedPlan){
		func(p *protectedPlan) { p.Delivery = fixtureSource },
		func(p *protectedPlan) { p.Original = fixtureSource },
		func(p *protectedPlan) { p.Revisions["7"] = journalFirst },
		func(p *protectedPlan) { p.Revisions["8"] = p.Revisions["1"] },
		func(p *protectedPlan) { p.Added = nil },
		func(p *protectedPlan) { p.Changes = strings.TrimSuffix(p.Changes, ",8=Env") },
		func(p *protectedPlan) { p.Verify = strings.Replace(p.Verify, laneDSNCell, "tree", 1) },
	} {
		_, bad, _ := journalFixture(t)
		mutation(&bad)
		projected, _ := protectedRows(bad, table)
		if journalPlan(check, bad, table, projected) == nil {
			t.Fatal("accepted altered journal receipt")
		}
	}
}

// regression: #9588
func TestJournalPGSupplement(t *testing.T) {
	w := witness{ID: "8", State: stateAuthorAdded, Sandbox: sandboxContainerNetns, ServiceLane: serviceLaneWitnessJob}
	if !strings.Contains(w.row(), journalGrantResult) || !journalWitness("8", journalGrantResult) {
		t.Fatal(w.row())
	}
	for _, bad := range []string{"pass exit=0 sandbox=container-netns service-lane=witness-job", strings.Replace(journalGrantResult, "exit=0", "exit=1", 1), strings.Replace(journalGrantResult, " service-lane=witness-job", "", 1)} {
		if journalWitness("8", bad) {
			t.Fatal("accepted", bad)
		}
	}
	if journalWitness("7", "pass exit=0 sandbox=container-netns service-lane=witness-job") || journalWitness("1", "pass exit=0 sandbox=container-netns") {
		t.Fatal("wrong lane")
	}
}

// regression: #9588
func TestJournalPGIsolatedComparisons(t *testing.T) {
	isolateGit(t)
	root, _ := vfFixture(t, vfDefaults())
	base := vfRev(t, root, "HEAD")
	bin := laneFakes(t)
	plan := lanePlan(t)
	table := declaredTable([4]string{"1", laneDSNCell, "test -n \"$" + dsnName + "\"", "exit 0"},
		[4]string{"7", "tree", "printenv " + dsnName + "; test $? -eq 1", "exit 0"},
		[4]string{"8", laneDSNCell, "test -n \"$" + dsnName + "\"", "exit 0"})
	rows := withRowDeclared(briefVerifyRows(table), table)
	logs, err := newBaseOutputLog(root, filepath.Join(t.TempDir(), "retained"))
	if err != nil {
		t.Fatal(err)
	}
	defer logs.close()
	risky := map[string]bool{"1": true, "7": true}
	ff, err := runFailFirstBase(plan, sandboxContainerNetns, root, base, rows, risky, time.Minute, false, logs)
	if err != nil {
		t.Fatal(err)
	}
	if ff["1"].State != baseGreen || ff["7"].State != baseGreen || ff["8"].State != baseNotSelected {
		t.Fatalf("base %+v", ff)
	}
	if err := baselineLogsIntact(logs, ff, risky); err != nil {
		t.Fatal(err)
	}
	laneLeftovers(t, plan, bin, "base")
	ws := runWitnessesSandboxed(plan, sandboxContainerNetns, root, rows, "verifier", "", "", "", time.Minute, false)
	for _, w := range ws {
		if w.State != statePass || (w.ServiceLane == serviceLaneWitnessJob) != journalService(w.ID) {
			t.Fatalf("head %+v", w)
		}
	}
	if n := laneCount(laneEvents(t, bin), "initdb "); n != 3 {
		t.Fatalf("got %d PostgreSQL starts, want one base and two head", n)
	}
	laneLeftovers(t, plan, bin, "head")
	lanePlant(t, bin, "fail-initdb")
	ff, err = runFailFirstBase(plan, sandboxContainerNetns, root, base, rows[:1], risky, time.Minute, false)
	if err != nil || ff["1"].State == baseRed || ff["1"].State == baseGreen {
		t.Fatalf("unavailable infrastructure: %+v %v", ff, err)
	}
}
