package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/workref"
)

// milestone-support/12 fixtures. Three bound briefs in stream delivery of the
// root assay:assay; brief 13 was first filed as old/05 and renamed on 07-04.
const (
	mhU11 = "00000000-0000-4000-8000-000000000011"
	mhU12 = "00000000-0000-4000-8000-000000000012"
	mhU13 = "00000000-0000-4000-8000-000000000013"
	mhU14 = "00000000-0000-4000-8000-000000000014"
	mhRef = "assay:assay:delivery:m-03@1"
)

func mhTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func mhOwner() workref.Context { return workref.Context{Cell: "assay", Repo: "assay"} }

func mhBind(stream, num, key string) workref.Binding {
	return workref.Binding{Identity: workref.Identity{Kind: workref.Brief, Cell: "assay", Repo: "assay", Stream: stream, Number: num}, Key: key}
}

func mhBindings() []workref.Binding {
	return []workref.Binding{mhBind("delivery", "11", mhU11), mhBind("delivery", "12", mhU12), mhBind("delivery", "13", mhU13)}
}

func mhRoots() []workref.Root { return []workref.Root{{Cell: "assay", Repo: "assay"}} }

// mhIdentities is the adapter with the reviewed bindings and the rename span.
func mhIdentities(t *testing.T, bindings []workref.Binding) *briefIdentities {
	t.Helper()
	owner := mhOwner()
	spans := &AliasRegistry{spans: []aliasSpan{
		{alias: "old/05", uuid: mhU13, reason: "renamed", from: mhTime("2026-06-01T00:00:00Z"), until: mhTime("2026-07-04T00:00:00Z")},
		{alias: "delivery/13", uuid: mhU13, reason: "renamed", from: mhTime("2026-07-04T00:00:00Z")},
	}}
	ids, err := newBriefIdentities(&owner, mhRoots(), bindings, spans)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func mhSource(t *testing.T) membershipSource {
	t.Helper()
	reg, err := workref.NewRegistry(mhRoots(), mhBindings())
	if err != nil {
		t.Fatal(err)
	}
	return membershipSource{Stream: "delivery", Owner: mhOwner(), Registry: reg, Repo: "example-org/example"}
}

// mhRecords returns the milestone record before and after brief 13 joins.
func mhRecords(t *testing.T) (string, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "milestone-support", "03", "canonical.md"))
	if err != nil {
		t.Fatal(err)
	}
	v1 := string(raw)
	old := `"assay:assay:delivery:b-12@2"]`
	if strings.Count(v1, old) != 1 {
		t.Fatal("ASSERT-FAIL[fixture] contributes anchor")
	}
	return v1, strings.Replace(v1, old, `"assay:assay:delivery:b-12@2", "assay:assay:delivery:b-13"]`, 1)
}

// mhHistory is the board-historian fixture: brief 13 was filed as old/05 and
// renamed on 07-04, so its rows carry two spellings.
func mhHistory() []HistoryEntry {
	entries, err := LoadHistory(filepath.Join("testdata", "milestone-support", "12", "history.jsonl"))
	if err != nil || len(entries) != 7 {
		panic(fmt.Sprintf("milestone-support/12 history fixture: %d rows, %v", len(entries), err))
	}
	return entries
}

func mhCommit(t *testing.T, dir, rel, content, msg, date string) string {
	t.Helper()
	abs := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", rel)
	runGitEnv(t, dir, []string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}, "commit", "-q", "-m", msg)
	return mhHead(t, dir)
}

func mhHead(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", dir, "rev-parse", "HEAD")
	cmd.Env = fixtureGitEnv(os.Environ())
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// mhRepo commits the milestone record on main, adds brief 13 on a side branch
// dated 07-02 and merges it on 07-08, corrupts the record on 07-10 and
// restores it on 07-11. It returns the merge commit.
func mhRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "test")
	runGit(t, dir, "config", "commit.gpgsign", "false")
	v1, v2 := mhRecords(t)
	rel := filepath.Join("docs", "streams", "delivery", "milestones", "m-03-build.md")
	mhCommit(t, dir, rel, v1, "record", "2026-07-01T10:00:00Z")
	runGit(t, dir, "checkout", "-q", "-b", "side")
	mhCommit(t, dir, rel, v2, "add brief 13", "2026-07-02T09:00:00Z")
	runGit(t, dir, "checkout", "-q", "main")
	mhCommit(t, dir, filepath.Join("docs", "other.md"), "x\n", "unrelated", "2026-07-03T09:00:00Z")
	date := "2026-07-08T12:00:00Z"
	runGitEnv(t, dir, []string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	merge := mhHead(t, dir)
	mhCommit(t, dir, rel, "not a milestone record\n", "break", "2026-07-10T08:00:00Z")
	mhCommit(t, dir, rel, v2, "restore", "2026-07-11T08:00:00Z")
	return dir, merge
}

func mhPoint(t *testing.T, pts []HistoryPoint, label string) HistoryPoint {
	t.Helper()
	for _, p := range pts {
		if p.Label == label {
			return p
		}
	}
	t.Fatalf("no point %s", label)
	return HistoryPoint{}
}

// regression: milestone-support/12
func TestMilestoneHistory(t *testing.T) {
	dir, merge := mhRepo(t)
	commits, err := readMilestoneCommits(dir, "delivery")
	if err != nil {
		t.Fatal(err)
	}
	src := mhSource(t)
	recs, refused, err := membershipObservations(commits, src, mhTime("2026-07-12T15:00:00Z"))
	if err != nil || refused != 0 {
		t.Fatalf("membership replay: refused=%d err=%v", refused, err)
	}
	if len(recs) != 4 {
		t.Fatalf("want 4 observations (record, merge, unknown, restore), got %d", len(recs))
	}
	// First-parent commit time on the default branch: the side commit's own
	// date (07-02) is never the time brief 13 joined.
	joined := recs[1]
	if joined.Revision != merge || !joined.OccurredAt.Equal(mhTime("2026-07-08T12:00:00Z")) || joined.Precision != "commit" {
		t.Fatalf("brief 13 joined at %s %s, want the merge commit at 07-08", joined.Revision, joined.OccurredAt)
	}
	if want := []string{mhU11, mhU12 + "@2", mhU13}; !reflect.DeepEqual(joined.Members, want) || joined.DeliveryRef != mhRef {
		t.Fatalf("members %v ref %s", joined.Members, joined.DeliveryRef)
	}
	if recs[2].Coverage != "unknown" || recs[2].Members != nil {
		t.Fatalf("an unreadable record must be unknown membership: %+v", recs[2])
	}

	// One trajectory per permanent identity across the rename.
	ids := mhIdentities(t, mhBindings())
	traj, bad := historyTrajectories(mhHistory(), ids)
	if len(bad) != 0 || len(traj) != 3 || len(traj[mhU13]) != 2 {
		t.Fatalf("trajectories: %d refused, %d briefs, brief 13 rows %d", len(bad), len(traj), len(traj[mhU13]))
	}
	joinedRows := joinHistoryIdentity(mhHistory(), ids)
	if joinedRows[2].Brief != "delivery/13" || joinedRows[0].Brief != "delivery/11" {
		t.Fatalf("alias join: %+v", joinedRows)
	}
	if !reflect.DeepEqual(joinHistoryIdentity(mhHistory(), nil), mhHistory()) {
		t.Fatal("with no identity adapter the rows must be unchanged")
	}
	// The alias-keyed flow readers see the renamed brief as one trajectory.
	if got := briefHistory(joinedRows, "delivery/13"); len(got) != 2 {
		t.Fatalf("flow reader sees %d rows for the renamed brief, want 2", len(got))
	}

	// Counts at each point use the membership in force at that point.
	pts, err := MilestoneHistoryCounts(HistoryCountInput{TZ: "Europe/Amsterdam", AsOf: mhTime("2026-07-12T15:00:00Z"), Milestones: []string{mhRef}, Membership: recs, History: mhHistory(), Identities: ids})
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 10 {
		t.Fatalf("want 3 period ends and 7 days, got %d", len(pts))
	}
	for _, label := range []string{"2026-06-21 Europe/Amsterdam", "2026-06-28 Europe/Amsterdam", "2026-07-10 Europe/Amsterdam"} {
		if p := mhPoint(t, pts, label); p.Counts != nil || len(p.Unknown) == 0 {
			t.Fatalf("%s must be unknown, never zero or today's membership: %+v", label, p)
		}
	}
	want := map[string]CountLines{
		"2026-07-05 Europe/Amsterdam": {TotalWork: 2, Remaining: 2, BeingImplemented: 1, AwaitingVerification: 1},
		"2026-07-06 Europe/Amsterdam": {TotalWork: 2, Remaining: 2, BeingImplemented: 1, Blocked: 1},
		"2026-07-08 Europe/Amsterdam": {TotalWork: 3, Remaining: 2, AwaitingVerification: 1, Blocked: 1},
		"2026-07-12 Europe/Amsterdam": {TotalWork: 3, Remaining: 2, AwaitingVerification: 1, Blocked: 1},
	}
	for label, w := range want {
		p := mhPoint(t, pts, label)
		if p.Counts == nil || *p.Counts != w || p.Incomplete {
			t.Fatalf("%s: got %+v (incomplete=%v unknown=%v), want %+v", label, p.Counts, p.Incomplete, p.Unknown, w)
		}
	}
	if p := mhPoint(t, pts, "2026-07-05 Europe/Amsterdam"); p.Kind != "period" || len(p.Sources) != 1 {
		t.Fatalf("period end must name its source revision: %+v", p)
	}
	if _, err := MilestoneHistoryCounts(HistoryCountInput{AsOf: mhTime("2026-07-12T15:00:00Z")}); err == nil {
		t.Fatal("a missing timezone must be refused")
	}

	// Accepted scope stays bound to the receipt; work added later is separate.
	f := msSetup(t)
	assessment := f.run(t)
	msSupported(t, assessment)
	contract, err := os.ReadFile("testdata/milestone-support/06/contract.md")
	if err != nil {
		t.Fatal(err)
	}
	grown := strings.Replace(string(contract), `"example:widgets:build:b-08@1"]`, `"example:widgets:build:b-08@1", "example:widgets:build:b-09"]`, 1)
	if grown == string(contract) {
		t.Fatal("ASSERT-FAIL[fixture] 06 contributes anchor")
	}
	wreg, err := workref.NewRegistry([]workref.Root{{Cell: "example", Repo: "widgets"}}, []workref.Binding{
		{Identity: workref.Identity{Kind: workref.Brief, Cell: "example", Repo: "widgets", Stream: "build", Number: "07"}, Key: "00000000-0000-4000-8000-000000000001"},
		{Identity: workref.Identity{Kind: workref.Brief, Cell: "example", Repo: "widgets", Stream: "build", Number: "08"}, Key: "00000000-0000-4000-8000-000000000002"},
		{Identity: workref.Identity{Kind: workref.Brief, Cell: "example", Repo: "widgets", Stream: "build", Number: "09"}, Key: "00000000-0000-4000-8000-000000000003"},
	})
	if err != nil {
		t.Fatal(err)
	}
	wsrc := membershipSource{Stream: "build", Owner: workref.Context{Cell: "example", Repo: "widgets"}, Registry: wreg, Repo: "example-org/widgets"}
	wcommits := []milestoneCommit{
		{SHA: strings.Repeat("1", 40), When: mhTime("2026-11-01T00:00:00Z"), Files: map[string][]byte{"milestones/m-01-build.md": contract}},
		{SHA: strings.Repeat("2", 40), When: mhTime("2026-11-10T00:00:00Z"), Files: map[string][]byte{"milestones/m-01-build.md": []byte(grown)}},
	}
	wrecs, _, err := membershipObservations(wcommits, wsrc, mhTime("2026-11-12T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	acc, err := acceptanceRecords("example-org/widgets", f.m, assessment, mhTime(msAt), mhTime("2026-11-12T00:00:00Z"))
	if err != nil || len(acc) != 1 || acc[0].State != "accepted" || acc[0].DeliveryRef != wrecs[0].DeliveryRef {
		t.Fatalf("acceptance pointer: %v %+v", err, acc)
	}
	all := append(append([]*MembershipRecord(nil), wrecs...), acc...)
	receipt := []string{"00000000-0000-4000-8000-000000000001@1", "00000000-0000-4000-8000-000000000002@1"}
	before := acceptedScope(all, wrecs[0].DeliveryRef, mhTime("2026-11-09T13:00:00Z"))
	after := acceptedScope(all, wrecs[0].DeliveryRef, mhTime("2026-11-11T00:00:00Z"))
	if len(before) != 1 || !reflect.DeepEqual(before[0].Accepted, receipt) || len(before[0].AddedAfter) != 0 {
		t.Fatalf("scope at acceptance: %+v", before)
	}
	if len(after) != 1 || !reflect.DeepEqual(after[0].Accepted, receipt) || !reflect.DeepEqual(after[0].AddedAfter, []string{"00000000-0000-4000-8000-000000000003"}) {
		t.Fatalf("work added after acceptance must be separate and the receipt unchanged: %+v", after)
	}

	// A record renamed inside one commit: the new path's observation and the old
	// path's absence share an instant; the known observation wins in any order.
	rv1, _ := mhRecords(t)
	rcommits := []milestoneCommit{
		{SHA: strings.Repeat("1", 40), When: mhTime("2026-07-01T10:00:00Z"), Files: map[string][]byte{"milestones/m-03-build.md": []byte(rv1)}},
		{SHA: strings.Repeat("2", 40), When: mhTime("2026-07-08T12:00:00Z"), Files: map[string][]byte{"milestones/m-03-moved.md": []byte(rv1)}},
	}
	rrecs, _, err := membershipObservations(rcommits, mhSource(t), mhTime("2026-07-12T15:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	rev := make([]*MembershipRecord, len(rrecs))
	for i, r := range rrecs {
		rev[len(rrecs)-1-i] = r
	}
	for _, order := range [][]*MembershipRecord{rrecs, rev} {
		if m := membershipAt(order, mhRef, mhTime("2026-07-08T12:00:00Z")); m == nil || m.Coverage == "unknown" || m.RecordPath != "milestones/m-03-moved.md" {
			t.Fatalf("rename in one commit must read the moved record in any order: %+v", m)
		}
	}
}

func mhReader(semantics []string, state readercaps.ObservationState) readercaps.Observation {
	return readercaps.Observation{State: state, Advertisement: readercaps.Advertisement{
		Schema: readercaps.AdvertisementSchema, Provider: "fixture-reader", Version: "1",
		Operations: []readercaps.Operation{{Operation: exportReadOperation, Schemas: []string{exportSchemaV2, eventSchemaMarker}, Semantics: semantics}},
	}}
}

// mhExportInputs returns history facts (including one for brief 14, bound only
// on the writer's side) and membership observations with an unknown commit.
func mhExportInputs(t *testing.T) ([]*BriefEvent, []*MembershipRecord) {
	t.Helper()
	writer := mhIdentities(t, append(mhBindings(), mhBind("delivery", "14", mhU14)))
	rows := append(mhHistory(), HistoryEntry{Ts: "2026-07-05T00:00:00Z", Brief: "delivery/14", From: "", To: "todo", SHA: strings.Repeat("9", 40)})
	evs, refused := eventsFromHistory(rows, writer, "example-org/example")
	if len(refused) != 0 {
		t.Fatalf("writer refused rows: %v", refused)
	}
	v1, v2 := mhRecords(t)
	commits := []milestoneCommit{
		{SHA: strings.Repeat("1", 40), When: mhTime("2026-07-01T10:00:00Z"), Files: map[string][]byte{"milestones/m-03-build.md": []byte(v1)}},
		{SHA: strings.Repeat("2", 40), When: mhTime("2026-07-08T12:00:00Z"), Files: map[string][]byte{"milestones/m-03-build.md": []byte(v2)}},
		{SHA: strings.Repeat("3", 40), When: mhTime("2026-07-10T08:00:00Z"), Files: map[string][]byte{}},
	}
	recs, _, err := membershipObservations(commits, mhSource(t), mhTime("2026-07-12T15:00:00Z"))
	if err != nil || len(recs) != 3 {
		t.Fatalf("membership: %v %d", err, len(recs))
	}
	return evs, recs
}

// regression: milestone-support/12
func TestMilestoneImportExport(t *testing.T) {
	evs, recs := mhExportInputs(t)
	ids := mhIdentities(t, mhBindings())

	// Two spellings of one brief and transition are one fact.
	pair := []HistoryEntry{
		{Ts: "2026-07-03T00:00:00Z", Brief: "delivery/11", To: "in-progress", SHA: strings.Repeat("c", 40)},
		{Ts: "2026-07-03T00:00:00Z", Brief: "assay:assay:delivery:11", To: "in-progress", SHA: strings.Repeat("c", 40)},
	}
	two, bad := eventsFromHistory(pair, ids, "example-org/example")
	if len(bad) != 0 || len(two) != 2 || two[0].FactID != two[1].FactID || two[1].BriefUUID != mhU11 {
		t.Fatalf("spellings must share one fact id: %v %+v", bad, two)
	}
	if got, _ := ids.compatAlias("delivery/011"); got != "delivery/011" {
		t.Fatalf("number spellings are binding-only, never normalized: %s", got)
	}
	if _, err := ids.compatAlias("assay:other:delivery:11"); err == nil {
		t.Fatal("another root's spelling must be refused")
	}
	// An unbound reference is refused, never minted.
	if u, err := ids.UUID("delivery/14", mhTime("2026-07-05T00:00:00Z")); !errors.Is(err, errIdentityUnbound) || u != "" {
		t.Fatalf("unbound brief: %q %v", u, err)
	}
	// No adapter is unbound too, never a panic.
	var none *briefIdentities
	if u, err := none.UUID("delivery/11", mhTime("2026-07-05T00:00:00Z")); !errors.Is(err, errIdentityUnbound) || u != "" {
		t.Fatalf("nil adapter: %q %v", u, err)
	}

	// With no milestone data the export bytes are exactly v1.
	v1dir, v2dir := t.TempDir(), t.TempDir()
	if _, err := WriteExport(filepath.Join(v1dir, "a"), evs, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteExportV2(filepath.Join(v1dir, "b"), evs, nil, 0, 0); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{exportEventsFile, exportManifest} {
		a, _ := os.ReadFile(filepath.Join(v1dir, "a", name))
		b, _ := os.ReadFile(filepath.Join(v1dir, "b", name))
		if !bytes.Equal(a, b) {
			t.Fatalf("v1 export changed: %s", name)
		}
	}
	out := filepath.Join(v2dir, "export")
	if _, err := WriteExportV2(out, evs, recs, 0, 0); err != nil {
		t.Fatal(err)
	}

	// A reader that does not support the required semantics refuses before any write.
	for name, reader := range map[string]readercaps.Observation{
		"unsupported": mhReader([]string{}, readercaps.Current),
		"stale":       mhReader([]string{membershipSemantics}, readercaps.Stale),
	} {
		facts, members := NewEventStore(), NewMembershipStore()
		if _, err := ImportExport(out, reader, ids, facts, members); err == nil || len(facts.All()) != 0 || len(members.All()) != 0 {
			t.Fatalf("%s reader must refuse the whole import before any write: %v", name, err)
		}
	}

	reader := mhReader([]string{membershipSemantics}, readercaps.Current)
	broken := filepath.Join(v2dir, "tampered")
	if _, err := WriteExportV2(broken, evs, recs, 0, 0); err != nil {
		t.Fatal(err)
	}
	// A failing last line refuses the import with nothing written, even though every earlier line is valid.
	body, err := os.ReadFile(filepath.Join(broken, exportEventsFile))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(body), []byte("\n"))
	var last map[string]any
	if err := json.Unmarshal(lines[len(lines)-1], &last); err != nil {
		t.Fatal(err)
	}
	last["received_at"] = "2000-01-01T00:00:00Z"
	lines[len(lines)-1], _ = canonicalJSON(last)
	tampered := append(bytes.Join(lines, []byte("\n")), '\n')
	var man map[string]any
	mb, _ := os.ReadFile(filepath.Join(broken, exportManifest))
	if err := json.Unmarshal(mb, &man); err != nil {
		t.Fatal(err)
	}
	man["digest"] = sha256Tag(tampered)
	mb, _ = json.Marshal(man)
	if err := os.WriteFile(filepath.Join(broken, exportEventsFile), tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, exportManifest), mb, 0o600); err != nil {
		t.Fatal(err)
	}
	facts, members := NewEventStore(), NewMembershipStore()
	if _, err := ImportExport(broken, reader, ids, facts, members); err == nil || len(facts.All()) != 0 || len(members.All()) != 0 {
		t.Fatalf("a failing line must refuse the import with nothing written: %v facts=%d members=%d", err, len(facts.All()), len(members.All()))
	}

	// A reader without brief 14's binding refuses the whole import: nothing is added.
	facts, members = NewEventStore(), NewMembershipStore()
	if _, err := ImportExport(out, reader, ids, facts, members); !errors.Is(err, errIdentityUnbound) || len(facts.All()) != 0 || len(members.All()) != 0 {
		t.Fatalf("an unbound subject must refuse the whole import as unbound: %v facts=%d members=%d", err, len(facts.All()), len(members.All()))
	}
	// Round trip with every subject bound on the reader's side.
	full := mhIdentities(t, append(mhBindings(), mhBind("delivery", "14", mhU14)))
	res, err := ImportExport(out, reader, full, facts, members)
	if err != nil {
		t.Fatal(err)
	}
	if res.Results["added"] != len(evs)+len(recs) || len(members.All()) != len(recs) {
		t.Fatalf("round trip: %+v", res.Results)
	}
	for _, r := range members.All() {
		found := false
		for _, w := range recs {
			found = found || bytes.Equal(w.Canonical, r.Canonical)
		}
		if !found {
			t.Fatalf("membership record changed in round trip: %s", r.Canonical)
		}
	}
	again, err := ImportExport(out, reader, full, facts, members)
	if err != nil || again.Results["duplicate"] != len(evs)+len(recs) || again.Results["added"] != 0 {
		t.Fatalf("re-import must be duplicates only: %v %+v", err, again)
	}

	// Counts from the imported data: a period before the first observation,
	// and a commit where the record was absent, are unknown, never zero.
	pts, err := MilestoneHistoryCounts(HistoryCountInput{TZ: "UTC", AsOf: mhTime("2026-07-10T12:00:00Z"), Milestones: []string{mhRef}, Membership: members.All(), History: mhHistory(), Identities: ids})
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"2026-06-19 UTC", "2026-06-26 UTC", "2026-07-10 UTC"} {
		if p := mhPoint(t, pts, label); p.Counts != nil {
			t.Fatalf("%s must be unknown: %+v", label, p)
		}
	}
	if p := mhPoint(t, pts, "2026-07-09 UTC"); p.Counts == nil || p.Counts.TotalWork != 3 {
		t.Fatalf("07-09: %+v", p)
	}
}

// mhForge copies the v2 export at src with its manifest bytes rewritten by edit.
func mhForge(t *testing.T, src string, edit func([]byte) []byte) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "forged")
	if err := os.MkdirAll(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{exportEventsFile, exportManifest} {
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		if name == exportManifest {
			b = edit(b)
		}
		if err := os.WriteFile(filepath.Join(dst, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// mhSetManifest returns an edit that sets one top-level manifest field.
func mhSetManifest(t *testing.T, key string, value any) func([]byte) []byte {
	return func(b []byte) []byte {
		var man map[string]any
		if err := json.Unmarshal(b, &man); err != nil {
			t.Fatal(err)
		}
		man[key] = value
		out, err := json.Marshal(man)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

// regression: milestone-support/12 — the import gate is owned by the importer:
// a forged manifest cannot lower what the reader must support, and any subject
// failure refuses the whole import with the stores untouched.
func TestMilestoneImportGate(t *testing.T) {
	evs, recs := mhExportInputs(t)
	full := mhIdentities(t, append(mhBindings(), mhBind("delivery", "14", mhU14)))
	out := filepath.Join(t.TempDir(), "export")
	if _, err := WriteExportV2(out, evs, recs, 0, 0); err != nil {
		t.Fatal(err)
	}
	supported := mhReader([]string{membershipSemantics}, readercaps.Current)
	unsupported := mhReader([]string{}, readercaps.Current)
	stale := mhReader([]string{membershipSemantics}, readercaps.Stale)
	emptyOp := map[string]any{"schema": readercaps.RequirementsSchema, "required": []any{
		map[string]any{"operation": exportReadOperation, "schemas": []string{exportSchemaV2, eventSchemaMarker}, "semantics": []string{}},
	}}
	dupKey := func(b []byte) []byte {
		b = bytes.TrimRight(b, "\n")
		return append(b[:len(b)-1], []byte(`,"required":{"schema":"`+readercaps.RequirementsSchema+`","required":[]}}`)...)
	}
	cases := []struct {
		name   string
		dir    string
		reader readercaps.Observation
		ids    *briefIdentities
		want   error
	}{
		{"empty-list-unsupported", mhForge(t, out, mhSetManifest(t, "required", map[string]any{"schema": readercaps.RequirementsSchema, "required": []any{}})), unsupported, full, nil},
		{"empty-list-supported", mhForge(t, out, mhSetManifest(t, "required", map[string]any{"schema": readercaps.RequirementsSchema, "required": []any{}})), supported, full, nil},
		{"empty-list-stale", mhForge(t, out, mhSetManifest(t, "required", map[string]any{"schema": readercaps.RequirementsSchema, "required": []any{}})), stale, full, nil},
		{"empty-semantics-unsupported", mhForge(t, out, mhSetManifest(t, "required", emptyOp)), unsupported, full, nil},
		{"duplicate-key-unsupported", mhForge(t, out, dupKey), unsupported, full, nil},
		{"unknown-field", mhForge(t, out, mhSetManifest(t, "extra", 1)), supported, full, nil},
		{"unsupported", out, unsupported, full, nil},
		{"nil-identities", out, supported, nil, nil},
		{"unbound-subject", out, supported, mhIdentities(t, mhBindings()), errIdentityUnbound},
		{"subject-mismatch", out, supported, mhIdentities(t, append(mhBindings(), mhBind("delivery", "14", "00000000-0000-4000-8000-000000000015"))), nil},
	}
	for _, c := range cases {
		facts, members := NewEventStore(), NewMembershipStore()
		_, err := ImportExport(c.dir, c.reader, c.ids, facts, members)
		if err == nil || len(facts.All()) != 0 || len(members.All()) != 0 {
			t.Errorf("%s: must refuse the whole import with nothing added: err=%v facts=%d members=%d", c.name, err, len(facts.All()), len(members.All()))
			continue
		}
		if c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: refusal must name its cause: %v", c.name, err)
		}
	}
	// The honest export with every subject bound imports whole.
	facts, members := NewEventStore(), NewMembershipStore()
	res, err := ImportExport(out, supported, full, facts, members)
	if err != nil || res.Results["added"] != len(evs)+len(recs) {
		t.Fatalf("honest export must import whole: %v %+v", err, res)
	}
}

// regression: milestone-support/12 — the board historian's own log is a fixed
// point: every row keeps its spelling, so existing fact ids and the flow
// readers' output do not change.
func TestMilestoneHistoryRealLog(t *testing.T) {
	entries, err := LoadHistory(historyAbsPath(".."))
	if err != nil || len(entries) == 0 {
		t.Fatalf("historian log not readable: %v", err)
	}
	ids := treeIdentities("..")
	if ids == nil {
		t.Fatal("the tree's identity adapter could not be built")
	}
	for _, e := range entries {
		if got, err := ids.compatAlias(e.Brief); err != nil || got != e.Brief {
			t.Fatalf("historian spelling %q projects to %q (%v)", e.Brief, got, err)
		}
	}
	joined, err := flowHistory("..")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(joined, entries) {
		t.Fatal("no rename source exists: the flow readers' history must equal the log")
	}
}

// regression: milestone-support/12 — the flow readers' history read joins each
// row to its brief identity, so two spellings of one brief are one trajectory.
func TestMilestoneFlowJoin(t *testing.T) {
	root := t.TempDir()
	streams := filepath.Join(root, "docs", "streams")
	brief := filepath.Join("milestone-support", "brief-12-preserve-milestone-scope-and-identity-in-history-and-exports.md")
	for _, rel := range []string{"graph-repos.yaml", brief} {
		raw, err := os.ReadFile(filepath.Join("..", "docs", "streams", rel))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(streams, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(streams, rel), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	log := `{"ts":"2026-07-01T00:00:00Z","brief":"milestone-support/12","from":"","to":"todo","sha":"` + strings.Repeat("a", 40) + `"}
{"ts":"2026-07-02T00:00:00Z","brief":"assay:assay:milestone-support:12","from":"todo","to":"in-progress","sha":"` + strings.Repeat("b", 40) + `"}
`
	if err := os.WriteFile(historyAbsPath(root), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	rows, err := flowHistory(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := briefHistory(rows, "milestone-support/12"); len(got) != 2 {
		t.Fatalf("flow reader sees %d rows for one brief under two spellings, want 2: %+v", len(got), rows)
	}
}
