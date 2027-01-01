package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const forkBody = "## Options\nA. Today\nB. Tomorrow (recommended)"

// gateBody is a decision-gate card for brief num of stream, whose reply depends on the brief.
func gateBody(stream string, num int) string {
	return strings.NewReplacer("sdlc", stream, "18", fmt.Sprint(num)).Replace(gateMarker + gatePair + gateAsk)
}

func addBrief(r *hubRepo, stream string, num int) {
	readme := "docs/streams/" + stream + "/README.md"
	file := fmt.Sprintf("brief-%d-x.md", num)
	r.files[readme] += fmt.Sprintf("- [%d](%s)\n", num, file)
	r.files["docs/streams/"+stream+"/"+file] = strings.NewReplacer("sdlc", stream, "18", fmt.Sprint(num)).Replace(gateBriefFile("2"))
}

// realQueue is the size of the queue that was measured: four repositories, one with a long
// backlog, some 600 issues to judge, and among them the cases in which a shared read could differ.
func realQueue(t *testing.T) (*fakeHub, []string) {
	repos := []string{"example-org/large", "example-org/middle", "example-org/small", "example-org/idle"}
	h := newFakeHub(t, repos...)
	size := map[string][2]int{repos[0]: {1700, 400}, repos[1]: {260, 150}, repos[2]: {90, 60}, repos[3]: {30, 0}}
	for repo, of := range size {
		r := h.repos[repo]
		for n := 1; n <= of[0]; n++ {
			is := hubIssue{number: n, title: fmt.Sprint("issue ", n), by: hubWorker, body: forkBody, labels: []string{"bug"}, pr: n%11 == 0}
			if n <= of[1]*11/10 && !is.pr {
				is.labels = []string{[]string{"needs-decision", "Help Wanted", "question", "urgent"}[n%4]}
				is.comments = []hubComment{{by: hubWorker, body: "CI refreshed."}}
				switch n % 20 {
				case 4:
					stream := fmt.Sprint("s", n%7)
					is.labels, is.body, is.comments = []string{"needs-decision"}, gateBody(stream, n), nil
					addBrief(r, stream, n)
				case 5:
					is.labels, is.by = []string{"verify-gate"}, hubActions
				case 6:
					is.by = hubPasser
				case 7:
					is.edited = hubStamp
				case 8:
					is.comments = append(is.comments, hubComment{by: hubAda, body: "A."})
				case 12:
					is.comments = append(is.comments, hubComment{by: hubAda, body: "A.", hidden: true})
				case 16:
					is.comments = append(is.comments, hubComment{by: hubAda, body: "A.", updated: "2026-05-02T10:00:00Z"})
				}
			}
			h.add(repo, is)
		}
	}
	// The ruling is on the second page of the thread.
	long := h.repos[repos[0]].issues[40]
	for range 120 {
		long.comments = append(long.comments, hubComment{by: hubPasser, body: "noise"})
	}
	long.comments = append(long.comments, hubComment{by: hubAda, body: "B."})
	h.repos[repos[0]].issues[60].by = hubNobody
	return h, repos
}

func changes(t *testing.T, args ...string) (changeBatch, string, int) {
	t.Helper()
	var out, diag bytes.Buffer
	code := run(append([]string{"changes"}, args...), &out, &diag, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
	var b changeBatch
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &b); err != nil {
			t.Fatal(err)
		}
	}
	b.Receipt = map[bool]string{true: "", false: "yes"}[b.Receipt == ""]
	return b, diag.String(), code
}

func sameJSON(t *testing.T, what string, got, want any) {
	t.Helper()
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if !bytes.Equal(a, b) {
		i := 0
		for i < min(len(a), len(b)) && a[i] == b[i] {
			i++
		}
		t.Errorf("%s differs at %d:\n got  %.400s\n want %.400s", what, i, a[max(0, i-150):], b[max(0, i-150):])
	}
}

// oneByOne judges the queue by the reads of each issue alone, as `show` does.
func oneByOne(t *testing.T) {
	t.Helper()
	readChangeAction = readInboxAction
	t.Cleanup(func() { readChangeAction = nil })
}

// A run over the measured queue answers what the reads of each issue alone answer.
func TestChangesReadsTheQueueTogether(t *testing.T) {
	h, repos := realQueue(t)
	got, diag, code := changes(t, append(repos, "--consumer", "a")...)
	first := h.sent()
	if len(got.Events) < 80 || len(got.CouldNotCheck) == 0 {
		t.Fatalf("%d events, %d unchecked, exit %d: %.300s", len(got.Events), len(got.CouldNotCheck), code, diag)
	}
	again, _, _ := changes(t, append(repos, "--consumer", "a")...)
	repeat := h.sent()
	sameJSON(t, "a repeat", again, got)

	oneByOne(t)
	want, wantDiag, wantCode := changes(t, append(repos, "--consumer", "b")...)
	alone := h.sent()
	sameJSON(t, "the batch", got, want)
	if diag != wantDiag || code != wantCode {
		t.Errorf("exit %d and %.200s, want %d and %.200s", code, diag, wantCode, wantDiag)
	}
	t.Logf("requests: %d, on a repeat %d; with a read for each part of each issue %d", len(first), len(repeat), len(alone))
	if len(first) > 30 || len(repeat) > len(first) {
		t.Errorf("%d and %d requests:\n%s", len(first), len(repeat), strings.Join(first, "\n"))
	}
}

// small is a repository with one issue of every outcome that a consumer can see.
func small(t *testing.T) (*fakeHub, *hubRepo, string) {
	const repo = "example-org/tracker"
	h := newFakeHub(t, repo)
	for n := 1; n <= 12; n++ {
		h.add(repo, hubIssue{number: n, title: fmt.Sprint("issue ", n), by: hubWorker, body: forkBody, labels: []string{"needs-decision"},
			comments: []hubComment{{by: hubWorker, body: "CI refreshed."}}})
	}
	return h, h.repos[repo], repo
}

// What the forge does not give in a shared answer costs that issue alone, and an issue that cannot
// be read at all is named while the others are judged (#7824, #8158).
func TestChangesOneLostIssueIsNotTheRest(t *testing.T) {
	inShared := func(change func(repo hubObj)) func(bool, string, hubObj) {
		return func(shared bool, _ string, env hubObj) {
			if shared {
				change(env)
			}
		}
	}
	slot := func(env hubObj, a string) hubObj {
		return env["data"].(hubObj)["repository"].(hubObj)[a].(hubObj)
	}
	fault := func(path ...any) func(hubObj) {
		return func(env hubObj) {
			env["errors"] = []any{hubObj{"message": "internal", "path": append([]any{"repository", "a4"}, path...)}}
		}
	}
	for name, tc := range map[string]struct {
		set  func(*fakeHub)
		lost bool // the own reads fail as well
		most int
	}{
		"nothing is wrong": {set: func(*fakeHub) {}, most: 2},
		"the issue is null": {set: func(h *fakeHub) {
			h.after = inShared(func(env hubObj) { env["data"].(hubObj)["repository"].(hubObj)["a4"] = nil })
		}, most: 5},
		"an error about the issue":  {set: func(h *fakeHub) { h.after = inShared(fault()) }, most: 5},
		"an error about its thread": {set: func(h *fakeHub) { h.after = inShared(fault("comments")) }, most: 3},
		"its thread does not end": {set: func(h *fakeHub) {
			h.after = inShared(func(env hubObj) { slot(env, "a4")["comments"].(hubObj)["pageInfo"] = nil })
		}, most: 3},
		"its edit time is left out":   {set: func(h *fakeHub) { h.after = inShared(func(env hubObj) { delete(slot(env, "a4"), "lastEditedAt") }) }, most: 3},
		"the query itself is refused": {set: func(h *fakeHub) { h.noShared = true }, most: 100},
		"its own reads fail too": {set: func(h *fakeHub) {
			h.after = inShared(fault())
			h.before = func(what string) (int, string) {
				if strings.HasSuffix(what, " 5") {
					return 502, "bad gateway"
				}
				return 0, ""
			}
		}, lost: true, most: 8},
	} {
		t.Run(name, func(t *testing.T) {
			h, _, repo := small(t)
			tc.set(h)
			got, diag, code := changes(t, repo)
			sent := h.sent()
			want := 12
			if tc.lost {
				want = 11
				if len(got.CouldNotCheck) != 1 || got.CouldNotCheck[0].ID != repo+"#5" || !strings.Contains(diag, repo+"#5") {
					t.Errorf("unchecked %v: %s", got.CouldNotCheck, diag)
				}
			} else if len(got.CouldNotCheck) != 0 {
				t.Errorf("unchecked %v", got.CouldNotCheck)
			}
			if code != 0 || len(got.Events) != want || len(sent) > tc.most {
				t.Errorf("exit %d, %d events, %d requests: %v", code, len(got.Events), len(sent), sent)
			}
		})
	}
}

// A body that is edited while the queue is read is not offered as its author's words: when an issue
// is read again after the shared answer, so is the time of its last edit.
func TestChangesNeverOffersABodyThatWasEditedMeanwhile(t *testing.T) {
	for name, change := range map[string]func(row hubObj){
		"the author is not named":   func(row hubObj) { row["author"] = nil },
		"the labels go on":          func(row hubObj) { row["labels"].(hubObj)["pageInfo"].(hubObj)["hasNextPage"] = true },
		"the labels are lost":       func(row hubObj) { row["labels"] = nil },
		"the edit time is left out": func(row hubObj) { delete(row, "lastEditedAt") },
		"the thread is lost":        func(row hubObj) { row["comments"] = nil },
	} {
		t.Run(name, func(t *testing.T) {
			h, r, repo := small(t)
			h.after = func(shared bool, _ string, env hubObj) {
				if !shared {
					return
				}
				rows, slots := sharedSlots(env)
				for _, a := range slots {
					if row := rows[a].(hubObj); row["number"] == float64(5) {
						change(row)
					}
				}
				r.issues[5].body, r.issues[5].edited = strings.Replace(forkBody, "Today", "EDITED", 1), hubStamp
			}
			got, _, code := changes(t, repo)
			for _, e := range got.Events {
				if strings.Contains(fmt.Sprint(*e.Action), "EDITED") {
					t.Errorf("offered: %+v", *e.Action)
				}
			}
			if code != 0 || len(got.Events) < 11 || len(got.CouldNotCheck) != 0 {
				t.Errorf("exit %d, %d events, unchecked %v", code, len(got.Events), got.CouldNotCheck)
			}
		})
	}
}

// Where GitHub takes no query, `changes` marks what the reads of each issue alone mark, in the same words, and
// costs hardly more than they do.
func TestChangesWithoutQueriesIsLikeOneByOne(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		most   int // requests; the 80 issues and 78 edit times are 158
	}{
		"its limit is used up":      {403, `{"message":"API rate limit exceeded for installation"}`, 83},
		"its limit, in the answer":  {200, `{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`, 83},
		"the credential is refused": {401, `{"message":"Bad credentials"}`, 165},
		"it is down":                {502, "bad gateway", 200},
	} {
		t.Run(name, func(t *testing.T) {
			h, r, repo := small(t)
			for n := 13; n <= 80; n++ {
				is := *r.issues[1]
				is.number = n
				h.add(repo, is)
			}
			r.issues[5].by = hubPasser
			r.issues[6].by, r.issues[6].labels = hubActions, []string{"verify-gate", "needs-decision"}
			h.before = func(what string) (int, string) {
				if strings.HasPrefix(what, "issues") || strings.HasPrefix(what, "list") && !strings.Contains(what, "by label") {
					return 0, ""
				}
				return tc.status, tc.body
			}
			got, _, _ := changes(t, repo, "--consumer", "a")
			sent := h.sent()
			oneByOne(t)
			want, _, _ := changes(t, repo, "--consumer", "b")
			sameJSON(t, "the batch", got, want)
			if len(want.CouldNotCheck) != 78 {
				t.Errorf("%d unchecked", len(want.CouldNotCheck))
			}
			if len(sent) > tc.most {
				t.Errorf("%d requests", len(sent))
			}
		})
	}
}

// With every limit used up, each issue is named as unchecked, and none costs another request.
func TestChangesStopsAtTheLimit(t *testing.T) {
	h, _, repo := small(t)
	h.before = func(what string) (int, string) {
		if !strings.HasPrefix(what, "list") {
			return 403, `{"message":"API rate limit exceeded"}`
		}
		return 0, ""
	}
	got, _, code := changes(t, repo)
	if sent := h.sent(); code != 0 || len(got.Events) != 0 || len(got.CouldNotCheck) != 12 || len(sent) != 3 {
		t.Errorf("exit %d, %d events, %d unchecked, %v", code, len(got.Events), len(got.CouldNotCheck), sent)
	}
}

func receipt(t *testing.T, args ...string) (changeBatch, string) {
	t.Helper()
	var out, diag bytes.Buffer
	if code := run(append([]string{"changes"}, args...), &out, &diag, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)); code != 0 {
		t.Fatalf("exit %d: %s", code, diag.String())
	}
	var b changeBatch
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &b); err != nil {
			t.Fatal(err)
		}
	}
	return b, b.Receipt
}

// An act that was delivered is withdrawn when the forge says that it is over. Every run sees what changed since, whatever
// the forge's own time of the last change says.
func TestChangesAfterADelivery(t *testing.T) {
	h, r, repo := small(t)
	kinds := func(b changeBatch) string {
		var out []string
		for _, e := range b.Events {
			out = append(out, strings.TrimPrefix(e.ID, repo)+" "+e.Kind)
		}
		return strings.Join(out, ", ")
	}
	_, id := receipt(t, repo)
	receipt(t, repo, "--ack", id)
	h.sent()
	if b, _ := receipt(t, repo); len(b.Events) != 0 {
		t.Fatalf("nothing changed: %s", kinds(b))
	}
	if sent := h.sent(); len(sent) != 2 {
		t.Errorf("a repeat sent %v", sent)
	}
	r.issues[2].closed = true
	delete(r.issues, 3)
	r.issues[4].labels = []string{"bug"}
	r.issues[5].comments = append(r.issues[5].comments, hubComment{by: hubAda, body: "A."})
	r.issues[6].edited = hubStamp
	r.issues[7].body = strings.Replace(forkBody, "Today", "Monday", 1)
	r.issues[8].labels = nil
	r.issues[8].closed = true
	b, _ := receipt(t, repo)
	if got, want := kinds(b), "#2 withdrawn, #3 withdrawn, #4 withdrawn, #5 withdrawn, #6 withdrawn, #8 withdrawn, #7 changed"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	// A ruling that is hidden, edited or taken back does not stand.
	for _, c := range []hubComment{{by: hubAda, body: "A.", hidden: true}, {by: hubWorker, body: "A."}} {
		r.issues[5].comments[1] = c
		if b, _ = receipt(t, repo); !strings.Contains(kinds(b), "#5 changed") {
			t.Errorf("%+v: %s", c, kinds(b))
		}
	}
	r.issues[5].comments[1] = hubComment{by: hubAda, body: "A.", updated: "2026-05-02T10:00:00Z"}
	if b, _ = receipt(t, repo); len(b.CouldNotCheck) != 1 || b.CouldNotCheck[0].ID != repo+"#5" {
		t.Errorf("an edited ruling: %+v", b)
	}
}

// A forge that does not give the list by label is read whole, and so is a brief that is a
// link or that the shared query does not give.
func TestChangesWhereTheForgeGivesLess(t *testing.T) {
	h, r, repo := small(t)
	for n := 13; n < 450; n++ {
		h.add(repo, hubIssue{number: n, by: hubWorker, labels: []string{"bug"}})
	}
	for n := 1; n <= 2; n++ {
		r.issues[n].body, r.issues[n].comments = gateBody("s", n), nil
		addBrief(r, "s", n)
	}
	want, _, _ := changes(t, repo, "--consumer", "a")
	if len(want.Events) != 12 || !strings.Contains(fmt.Sprint(*want.Events[0].Action), "Ruling-Subject") {
		t.Fatalf("%d events, first %+v", len(want.Events), want.Events[0].Action)
	}
	if n := len(h.sent()); n > 5 {
		t.Errorf("%d requests", n)
	}
	for name, set := range map[string]func(bool){
		"no list by label": func(on bool) { h.noLabelled = on },
		"no files":         func(on bool) { h.noFiles = on },
		"a link":           func(on bool) { r.links["docs/streams/s/brief-1-x.md"] = on },
	} {
		set(true)
		got, _, _ := changes(t, repo, "--consumer", name)
		set(false)
		sameJSON(t, name, got, want)
	}
}

// The sign-off cards of a repository share the default-branch read and one run of the generator, and
// the last look at the branch still decides.
func TestChangesJudgesCardsAtOneRevision(t *testing.T) {
	h, r, repo := small(t)
	r.issues = map[int]*hubIssue{}
	fixture := gittest.NewFixture(t)
	if err := os.MkdirAll(filepath.Join(fixture.Dir, ".github/workflows"), 0o700); err != nil {
		t.Fatal(err)
	}
	sha := fixture.CommitFile(t, ".github/workflows/verify-gate-close.yml", "name: verify-gate-close\n", "install close workflow")
	if _, err := fixture.Git("remote", "add", "origin", "https://github.com/"+repo+".git"); err != nil {
		t.Fatal(err)
	}
	if deskkit.RepoSlugForDir(fixture.Dir) != repo {
		t.Skip("git rewrites the remote of the fixture here")
	}
	t.Setenv(deskkit.RootsEnv, repo+"="+fixture.Dir)
	r.head = sha
	var cards []any
	for n := 1; n <= 5; n++ {
		p := acceptancePacket{Repository: repo, Purpose: "verification-acceptance", Local: fmt.Sprintf("example/%02d", n), Source: sha, Run: "deadbeef", SourceURL: "https://example.test/proof"}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		body := "<!-- verify-gate: " + p.Local + " -->\n\n<!-- assay-card: " + string(raw) + " -->\n\nPacket."
		cards = append(cards, map[string]any{"body": body, "card": p})
		h.add(repo, hubIssue{number: n, by: hubActions, labels: []string{"verify-gate"}, body: body})
	}
	runner, look := runReaderFn, lookPathFn
	t.Cleanup(func() { runReaderFn, lookPathFn = runner, look })
	lookPathFn = func(string) (string, error) { return "/fixture/statusgen", nil }
	generated := 0
	moved := strings.Repeat("c", 40)
	moveAfter := -1 // closing checks until the branch moves
	runReaderFn = func(_ string, args []string) ([]byte, []byte, error) {
		if args[0] == "--root" {
			generated++
			raw, err := json.Marshal(cards)
			return raw, nil, err
		}
		if moveAfter--; moveAfter == 0 {
			r.head = moved
		}
		return nil, nil, nil
	}
	got, _, _ := changes(t, repo)
	if sent := h.sent(); len(got.Events) != 5 || generated != 1 || len(sent) != 4 {
		t.Errorf("%d events, %d runs of the generator, %v", len(got.Events), generated, sent)
	}
	moveAfter = 5
	got, _, _ = changes(t, repo)
	if len(got.Events) != 0 || len(got.CouldNotCheck) != 5 || !strings.Contains(got.CouldNotCheck[0].Act, "Check out "+moved[:12]) {
		t.Errorf("the branch moved while the last card was judged: %+v", got)
	}

	// A forge without a shared read has each card judged by its own reads alone, as `show` does.
	r.head, moveAfter = sha, -1
	get := forgeFor
	t.Cleanup(func() { forgeFor = get })
	forgeFor = func(repo string, o ...deskkit.RequestObserver) (deskkit.Forge, deskkit.ForgeRepo, error) {
		f, fr, err := get(repo, o...)
		return struct{ deskkit.Forge }{f}, fr, err
	}
	h.sent()
	got, _, _ = changes(t, repo, "--consumer", "a")
	sent := h.sent()
	oneByOne(t)
	want, _, _ := changes(t, repo, "--consumer", "b")
	sameJSON(t, "without a shared read", got, want)
	if alone := h.sent(); len(got.Events) != 5 || len(sent) != 1+5*4 || !slices.Equal(sent, alone) {
		t.Errorf("%d events, sent %v, want %v", len(got.Events), sent, alone)
	}
}

// The page shows what the reads of each issue alone show.
func TestHTMLReadsTheQueueTogether(t *testing.T) {
	h, repos := realQueue(t)
	rows, failures := fetchQueue(repos)
	if len(failures) != 0 || len(rows) < 400 {
		t.Fatal(len(rows), failures)
	}
	h.sent()
	got := readDetails(rows)
	sent := h.sent()
	if len(sent) >= 25 || len(rows)-len(got) > 2 {
		t.Errorf("%d requests for %d issues, %d left", len(sent), len(rows), len(rows)-len(got))
	}
	for i, row := range rows {
		if i%7 != 0 && row.Number != 40 {
			continue
		}
		owner, name, _ := splitRepo(row.Repo)
		if d, ok := got[i]; ok {
			sameJSON(t, fmt.Sprint(row.Repo, "#", row.Number), d, fetchDetail(deskkit.ForgeRepo{Owner: owner, Name: name}, row.Number))
		}
	}
	alone := h.sent()
	t.Logf("html details: %d requests for %d issues; about %d alone", len(sent), len(rows), len(alone)*7)
}

// A thread that the shared read lost is not shown as an empty one.
func TestHTMLReadsALostThreadAlone(t *testing.T) {
	h, _, repo := small(t)
	h.after = func(shared bool, _ string, env hubObj) {
		if shared {
			env["errors"] = []any{hubObj{"message": "internal", "path": []any{"repository", "a4", "comments"}}}
		}
	}
	rows, _ := fetchQueue([]string{repo})
	got := readDetails(rows)
	if len(rows) != 12 || len(got) != 11 {
		t.Fatalf("%d of %d issues", len(got), len(rows))
	}
	for i, row := range rows {
		if _, ok := got[i]; ok == (row.Number == 5) {
			t.Errorf("#%d: read %v", row.Number, ok)
		}
	}
}

// An issue whose label is changed for another while the queue is listed carries one at any moment:
// it is in the table, and its act is offered.
func TestAnIssueIsListedWhileItsLabelChanges(t *testing.T) {
	const repo = "example-org/tracker"
	h := newFakeHub(t, repo)
	for n := 1; n <= 600; n++ {
		is := hubIssue{number: n, title: fmt.Sprint("issue ", n), by: hubWorker, body: forkBody, labels: []string{"bug"}}
		if n%3 == 0 {
			is.labels = []string{"needs-decision"}
		}
		h.add(repo, is)
	}
	moved := []*hubIssue{h.repos[repo].issues[3], h.repos[repo].issues[597]}
	label := func(l string) {
		for _, is := range moved {
			is.labels = []string{l}
		}
	}
	lists := 0
	h.before = func(what string) (int, string) {
		if strings.HasPrefix(what, "list") {
			if lists++; lists == 2 {
				label("needs-decision")
			}
		}
		return 0, ""
	}
	label("help wanted")
	rows, failures := fetchQueue([]string{repo})
	if lists < 2 || len(rows) != 200 || len(failures) != 0 {
		t.Errorf("%d rows, want 200: %v", len(rows), failures)
	}
	lists = 0
	label("help wanted")
	b, _, _ := changes(t, repo)
	if lists < 2 || len(b.Events) != 200 || len(b.CouldNotCheck) != 0 {
		t.Errorf("%d events and %d unchecked, want 200", len(b.Events), len(b.CouldNotCheck))
	}
}

// sharedSlots names the issues that a shared answer gives.
func sharedSlots(env hubObj) (r hubObj, slots []string) {
	r, _ = env["data"].(hubObj)["repository"].(hubObj)
	for i := range 100 {
		if a := fmt.Sprint("a", i); r[a] != nil {
			slots = append(slots, a)
		}
	}
	return r, slots
}

// lose takes the issues from the numbered one on out of a shared answer, or only a part of them.
func lose(from int, part ...any) func(hubObj) {
	return func(env hubObj) {
		r, all := sharedSlots(env)
		errs := []any{}
		for _, a := range all[min(from, len(all)):] {
			if len(part) == 0 {
				r[a] = nil
			}
			errs = append(errs, hubObj{"type": "RESOURCE_LIMITS_EXCEEDED", "message": "internal", "path": append([]any{"repository", a}, part...)})
		}
		env["errors"] = errs
	}
}

// However many issues the shared query does not give, those whose own reads work are judged: the
// answer is that of the reads of each issue alone, on this poll and on the next.
func TestChangesReadsEveryLostIssueAlone(t *testing.T) {
	for name, tc := range map[string]struct {
		repo   string
		change func(hubObj)
		before func(string) (int, string)
		most   int
	}{
		"nothing":                         {most: 2},
		"every issue after the twentieth": {change: lose(20), most: 6},
		"the threads after the twentieth": {change: lose(20, "comments"), most: 6},
		"every thread":                    {change: lose(0, "comments"), most: 90},
		"every issue":                     {change: lose(0), most: 250},
		"an entry of every thread is missing": {change: func(env hubObj) {
			r, all := sharedSlots(env)
			for _, a := range all {
				r[a].(hubObj)["comments"].(hubObj)["nodes"] = []any{nil}
			}
		}, most: 90},
		"the shared query gets no answer": {before: func(what string) (int, string) {
			return map[bool]int{true: 502}[strings.HasPrefix(what, "shared")], "bad gateway"
		}, most: 400},
		// The name of a repository is in the text of every error about it.
		"every issue, and the name reads like a limit": {repo: "example-org/rate-limiter", change: lose(0), most: 250},
		"no answer, and the name reads like a limit": {repo: "example-org/rate_limit", before: func(what string) (int, string) {
			return map[bool]int{true: 502}[strings.HasPrefix(what, "shared")], "bad gateway"
		}, most: 400},
	} {
		t.Run(name, func(t *testing.T) {
			repo := cmp.Or(tc.repo, "example-org/tracker")
			h := newFakeHub(t, repo)
			for n := 1; n <= 80; n++ {
				h.add(repo, hubIssue{number: n, title: fmt.Sprint("issue ", n), by: hubWorker, body: forkBody, labels: []string{"needs-decision"}, comments: []hubComment{{by: hubWorker, body: "CI refreshed."}}})
			}
			h.before = tc.before
			h.after = func(shared bool, _ string, env hubObj) {
				if shared && tc.change != nil {
					tc.change(env)
				}
			}
			for range 2 {
				got, _, code := changes(t, repo)
				if sent := h.sent(); code != 0 || len(got.Events) != 80 || len(got.CouldNotCheck) != 0 || len(sent) > tc.most {
					t.Errorf("exit %d, %d events, %d unchecked, %d requests", code, len(got.Events), len(got.CouldNotCheck), len(sent))
				}
			}
		})
	}
}

// Issues whose own reads fail are named, and those after them are still read.
func TestChangesOneFailedOwnReadIsNotTheRest(t *testing.T) {
	h, _, repo := small(t)
	h.after = func(shared bool, _ string, env hubObj) {
		if shared {
			lose(0)(env)
		}
	}
	h.before = func(what string) (int, string) {
		for _, n := range []string{" 1", " 2", " 3", " 4"} {
			if strings.HasSuffix(what, n) {
				return 502, "bad gateway"
			}
		}
		return 0, ""
	}
	got, _, code := changes(t, repo)
	if code != 0 || len(got.Events) != 8 || len(got.CouldNotCheck) != 4 {
		t.Errorf("exit %d, %d events, %d unchecked", code, len(got.Events), len(got.CouldNotCheck))
	}
}

// Every repository costs the table one request for each hundred issues of the queue, and never more
// than the whole listing did. A run keeps to eight requests at once.
func TestTheQueueIsListedInFewRequests(t *testing.T) {
	var repos []string
	for i := range 10 {
		repos = append(repos, fmt.Sprint("example-org/r", i))
	}
	h := newFakeHub(t, repos...)
	plain, queue, most := 0, 0, 0
	for i, repo := range repos {
		total := 40 + 110*i // one to eleven pages
		for n := 1; n <= total; n++ {
			l := "bug"
			if n%5 == 0 {
				l = "question"
			}
			h.add(repo, hubIssue{number: n, by: hubWorker, body: forkBody, labels: []string{l}})
		}
		plain, queue, most = plain+(total+99)/100, queue+total/5, most+(total/5+99)/100
	}
	rows, failures := fetchQueue(repos)
	sent := h.sent()
	if len(rows) != queue || len(failures) != 0 {
		t.Errorf("%d rows, want %d: %v", len(rows), queue, failures)
	}
	if len(sent) > most || most > plain/3 {
		t.Errorf("%d requests, and %d pages of the whole listings: %v", len(sent), plain, sent)
	}
	h.delay = 20 * time.Millisecond
	h.most.Store(0)
	if _, _, code := changes(t, repos...); code != 0 || h.most.Load() > 8 || h.most.Load() < 2 {
		t.Errorf("exit %d, %d requests at once", code, h.most.Load())
	}
}
