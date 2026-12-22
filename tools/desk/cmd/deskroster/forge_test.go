package main

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// fakeRosterForge serves the two reads deskroster makes through the Forge seam —
// GetPullRequest and ListOpenChanges — from the FAKEGH_* env fixtures the existing suites set.
// It embeds deskkit.Forge, so any OTHER op deskroster never calls would panic if reached.
//
// The env formats are preserved verbatim from the former fake-gh binary so no existing test
// body changed: FAKEGH_PR_<num>=state|isDraft|title (state is gh-style OPEN/MERGED/CLOSED),
// the FAKEGH_PR_MERGED_<num>=1 / FAKEGH_PR_CLOSED_<num>=1 shortcuts, and
// FAKEGH_LIST_PRS="num:draft:title;num:draft:title;...". The gh-style state is mapped back onto
// the interface's semantics (State "open"/"closed" plus a separate Merged flag) here, which is
// exactly the shape the real GitHub backend returns and ghViewPR derives its display state from.
type fakeRosterForge struct {
	deskkit.Forge
}

var fakeRosterForgeFor = func(repo string) (deskkit.Forge, deskkit.ForgeRepo, error) {
	owner, name, _ := strings.Cut(repo, "/")
	return &fakeRosterForge{}, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
}

func (fakeRosterForge) GetPullRequest(_ deskkit.ForgeRepo, number int) (*deskkit.PullRequest, error) {
	prNum := strconv.Itoa(number)
	if v := os.Getenv("FAKEGH_PR_" + prNum); v != "" {
		parts := strings.SplitN(v, "|", 3)
		state, draft, title := parts[0], "false", ""
		if len(parts) > 1 {
			draft = parts[1]
		}
		if len(parts) > 2 {
			title = parts[2]
		}
		return ghStateToPR(number, state, draft == "true", title), nil
	}
	if os.Getenv("FAKEGH_PR_MERGED_"+prNum) == "1" {
		return &deskkit.PullRequest{Number: number, State: "closed", Merged: true, Title: "merged pr " + prNum}, nil
	}
	if os.Getenv("FAKEGH_PR_CLOSED_"+prNum) == "1" {
		return &deskkit.PullRequest{Number: number, State: "closed", Title: "closed pr " + prNum}, nil
	}
	return &deskkit.PullRequest{Number: number, State: "open", Draft: true, Title: "draft pr " + prNum}, nil
}

func (fakeRosterForge) ListOpenChanges(deskkit.ForgeRepo) (*deskkit.OpenChanges, error) {
	oc := &deskkit.OpenChanges{Cap: 50}
	prs := os.Getenv("FAKEGH_LIST_PRS")
	if prs == "" {
		return oc, nil
	}
	for _, e := range strings.Split(prs, ";") {
		if e == "" {
			continue
		}
		f := strings.SplitN(e, ":", 3)
		num, _ := strconv.Atoi(f[0])
		draft, title := false, ""
		if len(f) > 1 {
			draft = f[1] == "true"
		}
		if len(f) > 2 {
			title = f[2]
		}
		oc.Changes = append(oc.Changes, deskkit.OpenChange{Number: num, Title: title, Draft: draft, State: "OPEN"})
	}
	return oc, nil
}

// ghStateToPR maps a gh-style state word onto the interface's PullRequest semantics.
func ghStateToPR(number int, ghState string, draft bool, title string) *deskkit.PullRequest {
	p := &deskkit.PullRequest{Number: number, Draft: draft, Title: title}
	switch strings.ToUpper(ghState) {
	case "MERGED":
		p.State, p.Merged = "closed", true
	case "CLOSED":
		p.State = "closed"
	default:
		p.State = "open"
	}
	return p
}

// stubForgeReturning installs a forgeFor that returns pr / oc for the duration of the test,
// so the mapping assertions below feed crafted interface values directly rather than via env.
func stubForgeReturning(t *testing.T, pr *deskkit.PullRequest, prErr error, oc *deskkit.OpenChanges, ocErr error) {
	t.Helper()
	prev := forgeFor
	forgeFor = func(repo string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		owner, name, _ := strings.Cut(repo, "/")
		return &mappingForge{pr: pr, prErr: prErr, oc: oc, ocErr: ocErr}, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	t.Cleanup(func() { forgeFor = prev })
}

type mappingForge struct {
	deskkit.Forge
	pr    *deskkit.PullRequest
	prErr error
	oc    *deskkit.OpenChanges
	ocErr error
}

func (m *mappingForge) GetPullRequest(_ deskkit.ForgeRepo, _ int) (*deskkit.PullRequest, error) {
	return m.pr, m.prErr
}
func (m *mappingForge) ListOpenChanges(deskkit.ForgeRepo) (*deskkit.OpenChanges, error) {
	return m.oc, m.ocErr
}

// TestGhViewPR_DerivesDisplayState pins the state-derivation ghViewPR does over the interface's
// (State + Merged) shape: the display expects the uppercase OPEN/MERGED/CLOSED the old
// `gh pr view --json state` returned, and a merged change (State "closed", Merged true, OR a
// non-empty MergedAt) must read as MERGED so the roster's auto-prune fires. A mapping that
// dropped the merged derivation would leave merged PRs displayed as CLOSED and never pruned.
func TestGhViewPR_DerivesDisplayState(t *testing.T) {
	cases := []struct {
		name      string
		pr        *deskkit.PullRequest
		wantState string
		wantDraft bool
		wantTitle string
	}{
		{"open draft", &deskkit.PullRequest{State: "open", Draft: true, Title: "wip"}, "OPEN", true, "wip"},
		{"open ready", &deskkit.PullRequest{State: "open", Draft: false, Title: "ready"}, "OPEN", false, "ready"},
		{"merged flag", &deskkit.PullRequest{State: "closed", Merged: true, Title: "m"}, "MERGED", false, "m"},
		{"merged via MergedAt", &deskkit.PullRequest{State: "closed", MergedAt: "2026-09-01T00:00:00Z", Title: "m2"}, "MERGED", false, "m2"},
		{"closed unmerged", &deskkit.PullRequest{State: "closed", Title: "c"}, "CLOSED", false, "c"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.pr.Number = 7
			stubForgeReturning(t, tc.pr, nil, nil, nil)
			got := ghViewPR("example-org/tracker", 7)
			if got == nil {
				t.Fatalf("ghViewPR returned nil, want a PRInfo")
			}
			if got.State != tc.wantState {
				t.Errorf("State = %q, want %q", got.State, tc.wantState)
			}
			if got.IsDraft != tc.wantDraft {
				t.Errorf("IsDraft = %v, want %v", got.IsDraft, tc.wantDraft)
			}
			if got.Title != tc.wantTitle {
				t.Errorf("Title = %q, want %q", got.Title, tc.wantTitle)
			}
			if got.Number != 7 {
				t.Errorf("Number = %d, want 7", got.Number)
			}
		})
	}
}

// TestGhViewPR_SoftFailsOnForgeError pins that a forge-resolution or read failure returns nil —
// the graceful degradation the caller renders as "?" — never a panic or a spurious verdict.
func TestGhViewPR_SoftFailsOnForgeError(t *testing.T) {
	stubForgeReturning(t, nil, deskkit.Unverifiable("no readable identity", nil), nil, nil)
	if got := ghViewPR("example-org/tracker", 3); got != nil {
		t.Fatalf("ghViewPR on a read error = %+v, want nil", got)
	}
}

// TestGhListOpenPRs_MapsChanges pins that ListOpenChanges' rows map onto PRInfo by
// number/title/draft, and that a failed read reports an error.
func TestGhListOpenPRs_MapsChanges(t *testing.T) {
	oc := &deskkit.OpenChanges{Cap: 50, Changes: []deskkit.OpenChange{
		{Number: 11, Title: "first", Draft: true, State: "OPEN"},
		{Number: 12, Title: "second", Draft: false, State: "OPEN"},
	}}
	stubForgeReturning(t, nil, nil, oc, nil)
	got, err := ghListOpenPRs("example-org/tracker")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d PRInfo, want 2 (%+v)", len(got), got)
	}
	if got[0].Number != 11 || got[0].Title != "first" || !got[0].IsDraft {
		t.Errorf("row 0 = %+v, want {11 first draft}", got[0])
	}
	if got[1].Number != 12 || got[1].Title != "second" || got[1].IsDraft {
		t.Errorf("row 1 = %+v, want {12 second ready}", got[1])
	}

	stubForgeReturning(t, nil, nil, nil, deskkit.Unverifiable("read failed", nil))
	if got, err := ghListOpenPRs("example-org/tracker"); got != nil || err == nil {
		t.Fatalf("ghListOpenPRs on a read error = (%+v, %v), want nil rows and an error", got, err)
	}
}

type rosterCostForge struct {
	fakeRosterForge
	lists   map[string]int
	details []int
}

func (f *rosterCostForge) ListOpenChanges(repo deskkit.ForgeRepo) (*deskkit.OpenChanges, error) {
	f.lists[repo.Slug()]++
	if repo.Name != "tracker" {
		return &deskkit.OpenChanges{}, nil
	}
	return &deskkit.OpenChanges{Changes: []deskkit.OpenChange{
		{Number: 11, State: "OPEN", Draft: true, Title: repo.Slug() + "#11"},
		{Number: 12, State: "OPEN", Title: repo.Slug() + "#12"},
	}}, nil
}

func (f *rosterCostForge) GetPullRequest(_ deskkit.ForgeRepo, n int) (*deskkit.PullRequest, error) {
	f.details = append(f.details, n)
	return &deskkit.PullRequest{Number: n, State: "closed", Merged: true}, nil
}

func installRosterCostForge(t *testing.T) *rosterCostForge {
	t.Helper()
	provider := &rosterCostForge{lists: make(map[string]int)}
	previous := forgeFor
	t.Cleanup(func() { forgeFor = previous })
	forgeFor = func(slug string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		owner, name, _ := strings.Cut(slug, "/")
		return provider, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	return provider
}

func TestListReusesPositiveOpenRowsAndConfirmsMissingBeacons(t *testing.T) {
	home := rosterSetup(t)
	writeTestBeacon(t, home, Beacon{Session: "worker", OpenWork: []WorkEntry{
		{Repo: "tracker", PR: 11}, {Repo: "tracker", PR: 12}, {Repo: "tracker", PR: 13},
	}})
	provider := installRosterCostForge(t)
	if err := cmdList(); err != nil {
		t.Fatal(err)
	}
	if len(provider.details) != 1 || provider.details[0] != 13 {
		t.Fatalf("individual reads = %v, want only 13", provider.details)
	}
	for _, slug := range deskkit.AllowedRepos() {
		if provider.lists[slug] != 1 {
			t.Fatalf("repository %s read %d times, want one", slug, provider.lists[slug])
		}
	}
	got := readTestBeacon(t, home, "worker")
	if got == nil || len(got.OpenWork) != 2 || got.OpenWork[0].PR != 11 || got.OpenWork[1].PR != 12 {
		t.Fatalf("unexpected surviving work: %+v", got)
	}
}

func TestListAmbiguousLegacyBeaconPreservesOwnership(t *testing.T) {
	home := installRosterEnv(t, partialRosterNoRepos+"ASSAY_ALLOWED_REPOS=a/tracker:ci:private,b/tracker:ci:private\n")
	writeTestBeacon(t, home, Beacon{Session: "worker", OpenWork: []WorkEntry{
		{Repo: "tracker", PR: 11, What: "ambiguous open"},
		{Repo: "a/tracker", PR: 12, What: "explicit owner"},
		{Repo: "tracker", PR: 13, What: "ambiguous missing"},
	}})
	provider := installRosterCostForge(t)

	var rc int
	out := captureStdout(t, func() { rc = run([]string{"list"}) })
	if rc != deskkit.ExitOK {
		t.Fatalf("list exit %d: %s", rc, out)
	}
	for _, title := range []string{"a/tracker#11", "b/tracker#11", "a/tracker#12"} {
		if strings.Contains(out, title) {
			t.Errorf("possibly owned PR advertised as unclaimed: %s in %s", title, out)
		}
	}
	if !strings.Contains(out, "b/tracker#12") {
		t.Errorf("full ID in one repository hid another's unclaimed PR: %s", out)
	}
	for _, description := range []string{"ambiguous open", "ambiguous missing"} {
		if !strings.Contains(strings.Join(strings.Fields(out), " "), "? "+description) {
			t.Errorf("ambiguous state should be unknown for %s: %s", description, out)
		}
	}
	saved := readTestBeacon(t, home, "worker")
	if saved == nil || len(saved.OpenWork) != 3 || len(provider.details) != 0 {
		t.Errorf("ambiguous references must survive without guessed detail reads: saved=%+v, reads=%v", saved, provider.details)
	}
	out = captureStdout(t, func() { rc = run([]string{"mine", "--session", "worker"}) })
	fields := strings.Join(strings.Fields(out), " ")
	if rc != deskkit.ExitOK || !strings.Contains(fields, "? ambiguous open") || !strings.Contains(fields, "? ambiguous missing") {
		t.Errorf("mine should show unknown state for ambiguous entries: exit %d: %s", rc, out)
	}
	if len(provider.details) != 1 || provider.details[0] != 12 {
		t.Errorf("mine detail reads %v, want only the explicit repository entry", provider.details)
	}
}

// regression: #8709
func TestListChangeCoverage(t *testing.T) {
	const repo = "example-org/tracker"
	changes := []deskkit.OpenChange{
		{Number: 11, State: "OPEN", Title: "café review"},
		{Number: 12, State: "OPEN", Draft: true, Title: "first\nsecond\tline\u2028end\x1b\u202E"},
	}
	for _, tc := range []struct {
		name        string
		list        *deskkit.OpenChanges
		err         error
		wantProblem string
	}{
		{"empty", &deskkit.OpenChanges{}, nil, ""},
		{"complete at cap", &deskkit.OpenChanges{Changes: changes, Cap: 2}, nil, ""},
		{"capped", &deskkit.OpenChanges{Changes: changes, Cap: 2, TruncatedAtCap: true}, nil, "cap of 2"},
		{"failed", nil, deskkit.Unverifiable("read failed", nil), "read failed"},
		{"missing", nil, nil, "no result"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installRosterEnv(t, partialRosterNoRepos+"ASSAY_ALLOWED_REPOS="+repo+":ci:private\n")
			stubForgeReturning(t, nil, nil, tc.list, tc.err)
			var err error
			out := captureStdout(t, func() { err = cmdList() })
			owner := "(none)"
			if tc.wantProblem != "" {
				owner = "(unknown)"
				if deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable ||
					!strings.Contains(err.Error(), repo) || !strings.Contains(err.Error(), tc.wantProblem) {
					t.Errorf("incomplete listing must report %s and %q at exit 6, got %v", repo, tc.wantProblem, err)
				}
				if strings.Contains(out, "(none)") || strings.Contains(out, "unclaimed") || strings.Contains(out, "no registered work") {
					t.Errorf("incomplete listing claimed absence: %q", out)
				}
			} else if err != nil {
				t.Fatalf("complete listing: %v", err)
			}
			if tc.list == nil || len(tc.list.Changes) == 0 {
				if strings.Contains(out, "TITLE") {
					t.Errorf("unexpected title table: %q", out)
				}
				return
			}
			if tc.wantProblem != "" && !strings.Contains(out, "ownership unverified") {
				t.Errorf("missing ownership warning: %q", out)
			}
			if strings.Count(out, "first") != 1 || !strings.Contains(out, "first second line end\\u202E\n") {
				t.Errorf("expected one line per title: %q", out)
			}
			table := strings.Join(strings.Fields(out), " ")
			for _, want := range []string{owner + " #11 READY café review", owner + " #12 draft first second line end"} {
				if !strings.Contains(table, want) {
					t.Errorf("missing %q in %q", want, out)
				}
			}
		})
	}
}
