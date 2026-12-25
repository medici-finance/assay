package publish

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
	"github.com/medici-finance/assay/verifyctl/token/githubtest"
)

var (
	baseSHA = strings.Repeat("b", 40)
	headSHA = strings.Repeat("a", 40)
	mainSHA = strings.Repeat("c", 40)
)

// hub is a Checks poster against the stand-in server, on a clock the test moves.
type hub struct {
	*testing.T
	*githubtest.Server
	c   *Checks
	dir string
	now time.Time
	n   int
}

func newHub(t *testing.T) *hub {
	t.Helper()
	h := &hub{T: t, dir: t.TempDir(), now: time.Unix(1_800_000_000, 0)}
	h.Server = githubtest.New(&key.PublicKey, func() time.Time { return h.now })
	t.Cleanup(h.Close)
	h.Repos["r"], h.Repos["quiet"], h.Repos["records"] = []string{headSHA, mainSHA, baseSHA}, []string{headSHA}, nil
	h.restart(50)
	return h
}

func (h *hub) restart(limit int) {
	h.Helper()
	clock := func() time.Time { return h.now }
	api, err := token.NewClient(h.URL, clock)
	if err != nil {
		h.Fatal(err)
	}
	budget, err := NewBudget(filepath.Join(h.dir, "writes.json"), limit, clock)
	if err != nil {
		h.Fatal(err)
	}
	tokens := &Tokens{App: &token.App{Client: api, ID: h.AppID, Installation: h.Installation, Key: key}, Want: token.WriteChecks, Now: clock}
	h.c = &Checks{API: api, Token: tokens.Get, Forget: tokens.Forget, AppID: h.AppID, Name: "assay/verify", RecordsURL: "https://forge.test/o/records/blob/main",
		Repos: []string{"o/r"}, Budget: budget, File: filepath.Join(h.dir, "checks.json"), Now: clock}
}

func (h *hub) result(id string, p credit.Purpose, o credit.Outcome, edit ...func(*record.Result)) Result {
	h.Helper()
	h.n++
	res := record.Result{CheckID: id, SpecDigest: "sha256:ab", Purpose: p, Outcome: o, DeliveryBase: baseSHA, DeliveryHead: headSHA, SubjectCommit: mainSHA, Discriminates: "base",
		Reason: "SECRET-reason", Image: "SECRET-image", Output: &record.Output{Excerpt: "SECRET-excerpt"}, Run: record.Object{Name: fmt.Sprintf("SECRET-%d", h.n)}}
	switch {
	case p.AtBase():
		res.SubjectCommit = baseSHA
	case p == credit.PremergeHead:
		res.SubjectCommit = headSHA
	}
	for _, e := range edit {
		e(&res)
	}
	st := record.New(res, []record.Subject{{Name: "git:o/r", Digest: map[string]string{"gitCommit": res.SubjectCommit}}})
	r, err := NewResult(fmt.Sprintf("sha256:%064x", h.n), st)
	if err != nil {
		h.Fatal(err)
	}
	return r
}

func (h *hub) writes() int { return h.Count("POST /repos") + h.Count("PATCH /repos") }

func (h *hub) one(status, conclusion, title string) *githubtest.Run {
	h.Helper()
	if len(h.Runs) != 1 {
		h.Fatalf("%d Check Runs, want 1", len(h.Runs))
	}
	r := h.Runs[0]
	got := ""
	if r.Conclusion != nil {
		got = *r.Conclusion
	}
	if r.Status != status || got != conclusion || r.Output["title"] != title {
		h.Fatalf("Check Run is %s %q %q, want %s %q %q", r.Status, got, r.Output["title"], status, conclusion, title)
	}
	return r
}

func TestOneCheckRunIsUpdated(t *testing.T) {
	h := newHub(t)
	rs := []Result{h.result("s/01#1", credit.Postmerge, credit.Pass)}
	post := func() {
		t.Helper()
		if err := h.c.Post(ctx, rs); err != nil {
			t.Fatal(err)
		}
	}
	post()
	first := h.one("completed", "success", "PASS").ID
	post()
	h.restart(50)
	post()
	if h.writes() != 1 {
		t.Fatalf("%d writes for one result", h.writes())
	}
	rs = append(rs, h.result("s/01#2", credit.Postmerge, credit.Fail))
	post()
	if r := h.one("completed", "failure", "FAIL"); r.ID != first || r.HeadSHA != mainSHA || h.Count("PATCH") != 1 {
		t.Errorf("not an update: %+v", r)
	}
	for _, issued := range h.Tokens {
		if issued.Repo != "o/r" || fmt.Sprint(issued.Permissions) != "map[checks:write metadata:read]" {
			t.Errorf("posted with %+v", issued)
		}
	}
}

// Whatever was lost, the answer or our own notes, the Check Run on the commit is found again.
func TestNeverASecondCheckRun(t *testing.T) {
	h := newHub(t)
	h.Add("r", mainSHA, "assay/verify", 5)                           // another App's, same name
	h.Add("r", mainSHA, "assay/verify", h.AppID).ExternalID = "desk" // same App, another holder
	h.Add("r", mainSHA, "assay/verify", 5).ExternalID = externalID
	others := len(h.Runs)
	rs := []Result{h.result("s/01#1", credit.Postmerge, credit.Pass)}
	h.Force = func(r *http.Request) *githubtest.Reply {
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/check-runs") {
			return &githubtest.Reply{Lost: true}
		}
		return nil
	}
	if err := h.c.Post(ctx, rs); err == nil {
		t.Fatal("a lost answer went unnoticed")
	}
	h.Force = nil
	if err := h.c.Post(ctx, rs); err != nil || h.writes() != 1 {
		t.Fatalf("no pause after a failure: %d writes, %v", h.writes(), err)
	}
	h.now = h.now.Add(2 * time.Minute)
	if err := h.c.Post(ctx, rs); err != nil || h.writes() != 1 || len(h.Runs) != others+1 {
		t.Fatalf("%d writes, %d new Check Runs: %v", h.writes(), len(h.Runs)-others, err)
	}
	for range 120 { // ours is no longer on the first page
		h.Add("r", mainSHA, "assay/verify", h.AppID).ExternalID = "desk"
		others++
	}
	h.dir = t.TempDir() // the notes are gone
	h.restart(50)
	rs = append(rs, h.result("s/01#2", credit.Postmerge, credit.Fail))
	if err := h.c.Post(ctx, rs); err != nil || h.Count("PATCH") != 1 || len(h.Runs) != others+1 {
		t.Fatalf("%d updates, %d new Check Runs: %v", h.Count("PATCH"), len(h.Runs)-others, err)
	}
	// A Check Run that GitHub no longer knows is looked up, not updated for ever.
	h.Runs = slices.DeleteFunc(h.Runs, func(r *githubtest.Run) bool { return r.ExternalID == externalID && r.App["id"] == h.AppID })
	rs = append(rs, h.result("s/01#3", credit.Postmerge, credit.Fail))
	if err := h.c.Post(ctx, rs); token.Status(err) != 404 {
		t.Fatal(err)
	}
	h.now = h.now.Add(2 * time.Minute)
	if err := h.c.Post(ctx, rs); err != nil || len(h.Runs) != others+1 {
		t.Fatalf("%d new Check Runs: %v", len(h.Runs)-others, err)
	}
}

func TestWritesStayInTheBudget(t *testing.T) {
	h := newHub(t)
	h.restart(10)
	var rs []Result
	step := func() {
		rs = append(rs, h.result("s/01#1", credit.Drift, credit.Pass, func(r *record.Result) { r.CheckID = fmt.Sprint(h.n) }))
		if err := h.c.Post(ctx, rs); err != nil && !errors.Is(err, ErrBudget) {
			t.Fatal(err)
		}
	}
	for range 30 {
		step()
		h.now = h.now.Add(time.Minute)
	}
	if h.writes() != 10 {
		t.Fatalf("%d writes in half an hour with a budget of 10", h.writes())
	}
	h.restart(10) // a restart does not start the hour again
	step()
	if h.writes() != 10 {
		t.Fatal("a restart reset the budget")
	}
	h.now = h.now.Add(time.Hour)
	step()
	if r := h.one("completed", "success", "PASS"); h.writes() != 11 || strings.Count(r.Output["summary"], "[record]") != len(rs) {
		t.Errorf("%d writes; the last one is not up to date", h.writes())
	}
	for _, n := range []int{0, 101} {
		if _, err := NewBudget("x", n, time.Now); err == nil {
			t.Errorf("a budget of %d was accepted", n)
		}
	}
}

func TestBudgetIsSpentOnTheUrgentFirst(t *testing.T) {
	h := newHub(t)
	h.restart(1)
	at := func(sha string) func(*record.Result) { return func(r *record.Result) { r.SubjectCommit = sha } }
	rs := []Result{h.result("a", credit.BackfillMain, credit.Pass, at(headSHA)), h.result("b", credit.PremergeHead, credit.Fail, at(mainSHA)), h.result("c", credit.Drift, credit.Pass, at(baseSHA))}
	if err := h.c.Post(ctx, rs); !errors.Is(err, ErrBudget) {
		t.Fatal(err)
	}
	if h.one("completed", "failure", "FAIL").HeadSHA != mainSHA {
		t.Error("the pull request had to wait")
	}
}

func TestRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		reply githubtest.Reply
		wait  time.Duration
		held  bool
	}{
		"rate limit":     {githubtest.Reply{Status: 403, Message: "You have exceeded a secondary rate limit.", Header: map[string]string{"Retry-After": "600"}}, 10 * time.Minute, true},
		"no permission":  {githubtest.Reply{Status: 403, Message: "Resource not accessible by integration"}, time.Minute, false},
		"server error":   {githubtest.Reply{Status: 502, Message: "Server Error"}, time.Minute, false},
		"bad token":      {githubtest.Reply{Status: 401, Message: "Bad credentials"}, time.Minute, false},
		"unknown commit": {githubtest.Reply{Status: 422, Message: "No commit found for SHA"}, time.Minute, false},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			rs := []Result{h.result("a", credit.Postmerge, credit.Pass)}
			h.Force = func(r *http.Request) *githubtest.Reply {
				if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/check-runs") {
					return &c.reply
				}
				return nil
			}
			err := h.c.Post(ctx, rs)
			if token.Status(err) != c.reply.Status || !strings.Contains(err.Error(), c.reply.Message) {
				t.Fatalf("reported as %v", err)
			}
			if held := h.c.Budget.Held() != nil; held != c.held {
				t.Errorf("everything is held back: %v, want %v", held, c.held)
			}
			h.now = h.now.Add(c.wait - time.Second)
			_ = h.c.Post(ctx, rs)
			if h.writes() != 1 {
				t.Errorf("sent again after %s", c.wait-time.Second)
			}
			h.Force = nil
			h.now = h.now.Add(2 * time.Second)
			if err := h.c.Post(ctx, rs); err != nil {
				t.Fatal(err)
			}
			h.one("completed", "success", "PASS")
			if minted := h.Count("POST /app"); (minted == 2) != (name == "bad token") {
				t.Errorf("minted %d tokens", minted)
			}
		})
	}
}

// One commit that GitHub does not know must not keep others from being posted, and a
// failing repository is asked less and less often.
func TestRefusalsDoNotSpread(t *testing.T) {
	h := newHub(t)
	gone := h.result("a", credit.PremergeHead, credit.Fail, func(r *record.Result) { r.SubjectCommit = strings.Repeat("d", 40) })
	rs := []Result{gone, h.result("b", credit.Postmerge, credit.Pass)}
	if err := h.c.Post(ctx, rs); token.Status(err) != 422 {
		t.Fatal(err)
	}
	h.one("completed", "success", "PASS")

	h = newHub(t)
	h.Granted = map[string]string{"contents": "write", "metadata": "read"}
	rs = []Result{h.result("b", credit.Postmerge, credit.Pass)}
	for range 24 * 60 {
		_ = h.c.Post(ctx, rs)
		h.now = h.now.Add(time.Minute)
	}
	if n := h.Count("POST /app"); n < 5 || n > 15 {
		t.Errorf("asked %d times in a day for a permission the App does not have", n)
	}
}

func TestOnlyListedRepositories(t *testing.T) {
	h := newHub(t)
	r := h.result("a", credit.Postmerge, credit.Pass)
	r.repo = "o/quiet"
	if err := h.c.Post(ctx, []Result{r}); err != nil || len(h.Log) != 0 {
		t.Errorf("contacted GitHub about a repository that is not listed: %v %v", h.Log, err)
	}
}

func TestContentIsOutcomeAndLinkOnly(t *testing.T) {
	h := newHub(t)
	var rs []Result
	for _, p := range credit.Purposes {
		for _, o := range credit.Outcomes {
			rs = append(rs, h.result("SECRET-check", p, o))
		}
	}
	for i := range 2 * maxLines {
		rs = append(rs, h.result(fmt.Sprintf("SECRET-%d", i), credit.Postmerge, credit.Pass))
	}
	outcome := `(PASS|FAIL|NONDISCRIMINATING|INFRA|INPUT|UNSTABLE|SPEC|DISPUTE)`
	allowed := regexp.MustCompile(`^(- ` + outcome + `: \[record\]\(https://forge\.test/o/records/blob/main/records/[0-9a-f]{2}/[0-9a-f]{64}\.json\)` +
		`|The checks that have finished for this commit, each with its signed record\. This does not say that every check was run\.` +
		`|With the change:|Without the change, where FAIL is the wanted outcome:|[0-9]+ more are not listed\.|)$`)
	title := regexp.MustCompile(`^(` + outcome + `|Not finished)$`)
	for _, b := range boards(rs) {
		c := b.render(h.c.RecordsURL)
		if !title.MatchString(c.Output.Title) {
			t.Errorf("title %q", c.Output.Title)
		}
		for line := range strings.SplitSeq(c.Output.Summary, "\n") {
			if !allowed.MatchString(line) {
				t.Errorf("line %q", line)
			}
		}
		if len(c.Output.Summary) > 65535 {
			t.Errorf("summary is %d characters", len(c.Output.Summary))
		}
	}
	st := record.New(record.Result{CheckID: "a", Purpose: credit.Postmerge, Outcome: "text of any kind", SubjectCommit: mainSHA}, []record.Subject{{Name: "git:o/r"}})
	if _, err := NewResult("sha256:x", st); err == nil {
		t.Error("an unknown outcome would be posted as it is")
	}
}

func TestConclusion(t *testing.T) {
	guard := func(r *record.Result) { r.Discriminates = "guard" }
	attempt := func(n int32) func(*record.Result) { return func(r *record.Result) { r.Attempt = n } }
	type run struct {
		id   string
		p    credit.Purpose
		o    credit.Outcome
		edit func(*record.Result)
	}
	for name, c := range map[string]struct {
		runs  []run
		where string
		want  string
	}{
		"pass on main":               {[]run{{"a", credit.Postmerge, credit.Pass, nil}}, mainSHA, "success"},
		"fail on main":               {[]run{{"a", credit.Postmerge, credit.Fail, nil}, {"b", credit.Postmerge, credit.Pass, nil}}, mainSHA, "failure"},
		"held run":                   {[]run{{"a", credit.Postmerge, credit.Infra, nil}, {"b", credit.Postmerge, credit.Pass, nil}}, mainSHA, "action_required"},
		"missing input":              {[]run{{"a", credit.Postmerge, credit.Input, nil}}, mainSHA, "action_required"},
		"unstable":                   {[]run{{"a", credit.Postmerge, credit.Unstable, nil}}, mainSHA, "action_required"},
		"bad spec":                   {[]run{{"a", credit.Postmerge, credit.Spec, nil}}, mainSHA, "failure"},
		"head and base":              {[]run{{"a", credit.PremergeHead, credit.Pass, nil}, {"a", credit.PremergeBase, credit.Fail, nil}}, headSHA, "success"},
		"base has not run":           {[]run{{"a", credit.PremergeHead, credit.Pass, nil}}, headSHA, "in_progress"},
		"base ran for another check": {[]run{{"a", credit.PremergeHead, credit.Pass, nil}, {"b", credit.PremergeBase, credit.Fail, nil}}, headSHA, "in_progress"},
		"guard needs no base":        {[]run{{"a", credit.PremergeHead, credit.Pass, guard}}, headSHA, "success"},
		"only the base ran":          {[]run{{"a", credit.PostmergeBase, credit.Fail, nil}}, headSHA, "in_progress"},
		"passes at the base":         {[]run{{"a", credit.PremergeHead, credit.Pass, nil}, {"a", credit.PremergeBase, credit.NonDiscriminating, nil}}, headSHA, "failure"},
		"rerun after a held run":     {[]run{{"a", credit.Postmerge, credit.Infra, nil}, {"a", credit.Postmerge, credit.Pass, attempt(1)}}, mainSHA, "success"},
		"rerun until it passes":      {[]run{{"a", credit.Postmerge, credit.Fail, nil}, {"a", credit.Postmerge, credit.Pass, attempt(1)}}, mainSHA, "failure"},
	} {
		h := newHub(t)
		var rs []Result
		for _, r := range c.runs {
			if r.edit == nil {
				r.edit = func(*record.Result) {}
			}
			rs = append(rs, h.result(r.id, r.p, r.o, r.edit))
		}
		for range 2 {
			b := boards(rs)
			got := b[0].render("u")
			if len(b) != 1 || b[0].commit != c.where || got.Conclusion != c.want && got.Status != c.want {
				t.Errorf("%s: %s %q on %.4s", name, got.Status, got.Conclusion, b[0].commit)
			}
			for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 { // order does not matter
				rs[i], rs[j] = rs[j], rs[i]
			}
		}
	}
}
