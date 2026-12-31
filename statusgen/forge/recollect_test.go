package forge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Check 11 of derived-board/10 collects the merged pull requests a second time and compares them with
// the list the brief was decided on. That list left the tree with the search it was made for, so it is
// read from the history: a blob's name and digest say which one it is.
const (
	recollectRepo   = "medici-finance/assay"
	recollectBrief  = "derived-board/07"
	recollectSource = "2ce1c568280985e8ba8f7286fb53a006639287b5" // a commit that holds both files

	inventoryBlob = "ec481a945d1b763134b17136c7a9dcb6f979adfa"
	inventorySHA  = "91ed060386c207729f12ddf6b6911c424f70709155a7bb5829fed1c823b32cf2"
	cohortBlob    = "a3a6dbeef619a60e5cc10d66ea5bd85d42db6cf7"
	cohortSHA     = "c39158eaf2ba5918444f1961c49008a4eb009aad07832eb9621fb01f1631a4ac"

	recollectClean   = "checked-clean"
	recollectFailed  = "checked-failed"
	recollectUnknown = "could-not-check"
	recollectPerPage = 100
)

// keptPull is what the list keeps of a pull request, in the order its digest is made of.
type keptPull struct {
	Number   int    `json:"number"`
	State    string `json:"state"`
	Draft    bool   `json:"draft"`
	Body     string `json:"body"`
	MergedAt string `json:"merged_at"`
	Merge    string `json:"merge_commit_sha"`
	Head     struct {
		SHA string `json:"sha"`
		Ref string `json:"ref"`
	} `json:"head"`
}

type keptFile struct {
	Filename string `json:"filename"`
	Status   string `json:"status"`
	Previous string `json:"previous_filename"`
}

type inventory struct {
	Cutoff  time.Time `json:"cutoff"`
	Records []struct {
		Number   int     `json:"number"`
		MergedAt string  `json:"merged_at"`
		Kept     string  `json:"kept_sha256"`
		Files    *string `json:"files_sha256"`
	} `json:"records"`
}

type cohort struct {
	Members []struct {
		Number int      `json:"number"`
		Paths  []string `json:"paths"`
	} `json:"members"`
}

type recollectBounds struct {
	pages, filePages, requests int
	response, total            int64
	time                       time.Duration
}

var recollectLimits = recollectBounds{pages: 100, filePages: 30, requests: 200, response: 8 << 20, total: 512 << 20, time: 180 * time.Second}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func keptDigest(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return digest(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
}

func historyBlob(blob, sum string, into any) error {
	out, err := exec.Command("git", "cat-file", "blob", blob).Output()
	if err != nil {
		return fmt.Errorf("blob %s is not in this history; fetch commit %s: %w", blob, recollectSource, err)
	}
	if got := digest(out); got != sum {
		return fmt.Errorf("blob %s has sha256 %s, not %s", blob, got, sum)
	}
	return json.Unmarshal(out, into)
}

// namedPaths is how a pull request can be a candidate for the brief: by its trailer, or by the brief's
// name anywhere in its branch or body. The list calls the second one "backfill".
func namedPaths(p keptPull) (paths []string) {
	for _, name := range []string{recollectBrief, strings.Replace(recollectBrief, "/", "-", 1)} {
		if strings.Contains(p.Head.Ref, name) || strings.Contains(p.Body, name) {
			paths = []string{"backfill"}
		}
	}
	for _, id := range Briefs(p.Body) {
		if string(id) == recollectBrief {
			return append(paths, "trailer")
		}
	}
	return paths
}

// recollector reads the forge inside fixed bounds. Every request goes through RoundTrip, so nothing but
// the two reads it announces can leave.
type recollector struct {
	base, token string
	limits      recollectBounds
	next        http.RoundTripper
	w           io.Writer

	allowed map[string]bool // the paths that may be read now
	calls   int
	bytes   int64
}

// say prints one line of the receipt. A line that is lost fails the check, which looks for the last one.
func (r *recollector) say(format string, args ...any) {
	_, _ = fmt.Fprintf(r.w, format+"\n", args...)
}

func (r *recollector) RoundTrip(q *http.Request) (*http.Response, error) {
	at := *q.URL
	at.RawQuery = ""
	switch {
	case q.Method != http.MethodGet || !r.allowed[at.String()]:
		return nil, fmt.Errorf("refused: %s %s is not one of the announced reads", q.Method, at.String())
	case r.calls >= r.limits.requests:
		return nil, fmt.Errorf("refused: the bound of %d requests is spent", r.limits.requests)
	}
	r.calls++
	return r.next.RoundTrip(q)
}

func (r *recollector) get(ctx context.Context, path, query string, into any) error {
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, r.base+path+"?"+query, nil)
	if err != nil {
		return err
	}
	q.Header.Set("Authorization", "Bearer "+r.token)
	q.Header.Set("Accept", "application/vnd.github+json")
	c := http.Client{Transport: r, Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(q)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }() // the body was read whole, or the read has failed already
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s?%s: status %d", path, query, resp.StatusCode)
	}
	room := min(r.limits.response, r.limits.total-r.bytes)
	body, err := io.ReadAll(io.LimitReader(resp.Body, room+1))
	r.bytes += int64(len(body))
	if err != nil {
		return err
	}
	if int64(len(body)) > room {
		return fmt.Errorf("GET %s?%s: the response is over the byte bound", path, query)
	}
	r.say("recollect: read %s?%s %d bytes sha256 %s", path, query, len(body), digest(body))
	return json.Unmarshal(body, into)
}

// walk reads the pull requests, oldest first, until one was opened after the cutoff. What was merged by
// the cutoff was opened by it, so the read does not grow with the repository.
func (r *recollector) walk(ctx context.Context, cutoff time.Time) (map[int]keptPull, error) {
	path := "/repos/" + recollectRepo + "/pulls"
	r.allowed = map[string]bool{r.base + path: true}
	seen, merged := map[int]bool{}, map[int]keptPull{}
	var last time.Time
	for page := 1; page <= r.limits.pages; page++ {
		var pulls []struct {
			keptPull
			Created time.Time `json:"created_at"`
		}
		if err := r.get(ctx, path, fmt.Sprintf("state=all&sort=created&direction=asc&per_page=%d&page=%d", recollectPerPage, page), &pulls); err != nil {
			return nil, err
		}
		for _, p := range pulls {
			if seen[p.Number] {
				return nil, fmt.Errorf("the forge returned #%d twice", p.Number)
			}
			if p.Created.Before(last) {
				return nil, fmt.Errorf("#%d is out of order, so the end of the read is not known", p.Number)
			}
			seen[p.Number], last = true, p.Created
			if p.MergedAt == "" {
				continue
			}
			at, err := time.Parse(time.RFC3339, p.MergedAt)
			if err != nil {
				return nil, fmt.Errorf("#%d: %w", p.Number, err)
			}
			if !at.After(cutoff) {
				merged[p.Number] = p.keptPull
			}
		}
		if len(pulls) < recollectPerPage || last.After(cutoff) {
			r.say("recollect: the walk ended on page %d with %d records, the last opened %s; %d merged by the cutoff", page, len(pulls), last.Format(time.RFC3339), len(merged))
			return merged, nil
		}
	}
	return nil, fmt.Errorf("the walk did not end within %d pages", r.limits.pages)
}

func (r *recollector) files(ctx context.Context, number int) ([]keptFile, error) {
	path := fmt.Sprintf("/repos/%s/pulls/%d/files", recollectRepo, number)
	r.allowed = map[string]bool{r.base + path: true}
	all := []keptFile{}
	for page := 1; page <= r.limits.filePages; page++ {
		var files []keptFile
		if err := r.get(ctx, path, fmt.Sprintf("per_page=%d&page=%d", recollectPerPage, page), &files); err != nil {
			return nil, err
		}
		if all = append(all, files...); len(files) < recollectPerPage {
			return all, nil
		}
	}
	return nil, fmt.Errorf("the files of #%d did not end within %d pages", number, r.limits.filePages)
}

// recollectDiff compares what the forge returned with the list. failed: the list left a pull request out,
// or names the candidates wrongly. unsure: a listed one is gone or was changed, so the list cannot be judged.
func recollectDiff(inv inventory, co cohort, fresh map[int]keptPull) (failed, unsure []string) {
	listed := map[int]string{}
	for _, rec := range inv.Records {
		if at, err := time.Parse(time.RFC3339, rec.MergedAt); err == nil && !at.After(inv.Cutoff) {
			listed[rec.Number] = rec.Kept
		}
	}
	members := map[int][]string{}
	for _, m := range co.Members {
		members[m.Number] = slices.Sorted(slices.Values(m.Paths))
	}
	for _, n := range slices.Sorted(maps.Keys(fresh)) {
		p := fresh[n]
		if kept, ok := listed[n]; !ok {
			failed = append(failed, fmt.Sprintf("#%d was merged by the cutoff and is not in the list", n))
		} else if kept != keptDigest(p) {
			unsure = append(unsure, fmt.Sprintf("#%d was changed after the list was made", n))
		}
		if got := namedPaths(p); !slices.Equal(got, members[n]) {
			failed = append(failed, fmt.Sprintf("#%d is a candidate by %v, and the list has %v", n, got, members[n]))
		}
	}
	for _, n := range slices.Sorted(maps.Keys(listed)) {
		if _, ok := fresh[n]; !ok {
			unsure = append(unsure, fmt.Sprintf("the forge no longer returns #%d", n))
		}
	}
	return failed, unsure
}

func (r *recollector) run(inv inventory, co cohort) (verdict string, why []string) {
	unknown := func(err error) (string, []string) { return recollectUnknown, []string{err.Error()} }
	if r.token == "" {
		return unknown(errors.New("no forge token, so nothing was read"))
	}
	var numbers []int
	want := map[int]string{}
	for _, rec := range inv.Records {
		if at, err := time.Parse(time.RFC3339, rec.MergedAt); err == nil && !at.After(inv.Cutoff) && rec.Files != nil {
			numbers, want[rec.Number] = append(numbers, rec.Number), *rec.Files
		}
	}
	slices.Sort(numbers)
	l := r.limits
	r.say("recollect: target GET %s/repos/%s/pulls, oldest first, two walks of at most %d pages", r.base, recollectRepo, l.pages)
	r.say("recollect: file lists GET %s/repos/%s/pulls/{n}/files, once each, at most %d pages, for %v", r.base, recollectRepo, l.filePages, numbers)
	r.say("recollect: bounds %d requests, %d bytes a response, %d bytes in all, %s, no retries, redirects refused", l.requests, l.response, l.total, l.time)
	ctx, stop := context.WithTimeout(context.Background(), l.time)
	defer stop()
	start := time.Now()
	fresh, err := r.walk(ctx, inv.Cutoff)
	if err != nil {
		return unknown(err)
	}
	again, err := r.walk(ctx, inv.Cutoff)
	if err != nil {
		return unknown(err)
	}
	if !maps.Equal(fresh, again) {
		return unknown(errors.New("the two walks disagree"))
	}
	failed, unsure := recollectDiff(inv, co, fresh)
	if len(failed) > 0 {
		return recollectFailed, append(failed, unsure...)
	}
	if len(unsure) > 0 {
		return recollectUnknown, unsure
	}
	for _, n := range numbers {
		files, err := r.files(ctx, n)
		if err != nil {
			return unknown(err)
		}
		if keptDigest(files) != want[n] {
			return unknown(fmt.Errorf("the files of #%d are not the ones in the list", n))
		}
	}
	r.say("recollect: cost %d requests, %d bytes, %s", r.calls, r.bytes, time.Since(start).Round(time.Millisecond))
	r.say("recollect: agreed on %d pull requests, %d candidates and %d file lists", len(fresh), len(co.Members), len(numbers))
	r.say("RECOLLECT %s", recollectClean)
	return recollectClean, nil
}

// TestCandidateRecollect reads the forge, so it runs only when it is asked to.
// regression: #2703
func TestCandidateRecollect(t *testing.T) {
	if os.Getenv("ASSAY_COHORT_RECHECK") != "1" {
		t.Skip("ASSAY_COHORT_RECHECK is not 1: the forge is not read")
	}
	var inv inventory
	var co cohort
	if err := errors.Join(historyBlob(inventoryBlob, inventorySHA, &inv), historyBlob(cohortBlob, cohortSHA, &co)); err != nil {
		t.Fatalf("recollect %s: %v", recollectUnknown, err)
	}
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("recollect %s: the revision was not read: %v", recollectUnknown, err)
	}
	fmt.Printf("recollect: revision %s, inventory sha256 %s, cohort sha256 %s\n", bytes.TrimSpace(head), inventorySHA, cohortSHA)
	r := &recollector{base: "https://api.github.com", token: os.Getenv("GITHUB_TOKEN"), limits: recollectLimits, next: http.DefaultTransport, w: os.Stdout}
	if verdict, why := r.run(inv, co); verdict != recollectClean {
		t.Fatalf("recollect %s:\n%s", verdict, strings.Join(why, "\n"))
	}
}

// recollectWorld is a small forge: 250 pull requests an hour apart, every seventh one open. #150 has the
// brief's trailer, #20 its name in the branch, #30 its name in the body.
type recollectWorld struct {
	pulls []map[string]any
	files map[int][]keptFile
	serve func(w http.ResponseWriter, q *http.Request, walk int) bool // true: it has answered
	walks int
	asked []string
}

func worldPull(n int, opened time.Time) map[string]any {
	return map[string]any{"number": n, "state": "closed", "draft": false, "body": nil, "created_at": opened.Format(time.RFC3339),
		"merged_at": opened.Add(time.Minute).Format(time.RFC3339), "merge_commit_sha": fmt.Sprintf("%040x", n),
		"head": map[string]any{"sha": fmt.Sprintf("%040x", 1000+n), "ref": fmt.Sprintf("branch-%d", n)}}
}

func newRecollectWorld() *recollectWorld {
	w := &recollectWorld{files: map[int][]keptFile{20: {{Filename: "a.go", Status: "added"}}, 30: {}, 150: {}}}
	for i := range 130 {
		w.files[150] = append(w.files[150], keptFile{fmt.Sprintf("f%d.go", i), "renamed", "old.go"})
	}
	for n := 1; n <= 250; n++ {
		p := worldPull(n, time.Date(2026, 1, 1, n, 0, 0, 0, time.UTC))
		switch {
		case n%7 == 0:
			p["state"], p["merged_at"], p["merge_commit_sha"] = "open", nil, nil
		case n == 20:
			p["head"].(map[string]any)["ref"] = "feat/derived-board-07-x"
		case n == 30:
			p["body"] = "after <derived-board/07> & others"
		case n == 150:
			p["body"] = "Delivers.\n\nBrief: derived-board/07\n"
		}
		w.pulls = append(w.pulls, p)
	}
	return w
}

// lists is the inventory and the cohort of the world as it is now, cut after #220.
func (f *recollectWorld) lists(t *testing.T) (inv inventory, co cohort) {
	t.Helper()
	inv.Cutoff = time.Date(2026, 1, 1, 220, 30, 0, 0, time.UTC)
	raw, _ := json.Marshal(f.pulls)
	var pulls []keptPull
	if err := json.Unmarshal(raw, &pulls); err != nil {
		t.Fatal(err)
	}
	for _, p := range pulls {
		inv.Records = append(inv.Records, struct {
			Number   int     `json:"number"`
			MergedAt string  `json:"merged_at"`
			Kept     string  `json:"kept_sha256"`
			Files    *string `json:"files_sha256"`
		}{Number: p.Number, MergedAt: p.MergedAt, Kept: keptDigest(p)})
		if files, ok := f.files[p.Number]; ok {
			sum := keptDigest(files)
			inv.Records[len(inv.Records)-1].Files = &sum
		}
	}
	if err := json.Unmarshal([]byte(`{"members":[{"number":150,"paths":["trailer","backfill"]},{"number":20,"paths":["backfill"]},{"number":30,"paths":["backfill"]}]}`), &co); err != nil {
		t.Fatal(err)
	}
	return inv, co
}

func (f *recollectWorld) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	f.asked = append(f.asked, q.URL.String())
	var number int
	page, err := strconv.Atoi(q.URL.Query().Get("page"))
	if err != nil {
		http.Error(w, "no page", http.StatusBadRequest)
		return
	}
	list := q.URL.Path == "/repos/"+recollectRepo+"/pulls"
	if list && page == 1 {
		f.walks++
	}
	if f.serve != nil && f.serve(w, q, f.walks) {
		return
	}
	cut := func(n int) (int, int) { return min(n, (page-1)*recollectPerPage), min(n, page*recollectPerPage) }
	if list {
		from, to := cut(len(f.pulls))
		_ = json.NewEncoder(w).Encode(f.pulls[from:to])
		return
	}
	if _, err := fmt.Sscanf(q.URL.Path, "/repos/"+recollectRepo+"/pulls/%d/files", &number); err != nil {
		http.NotFound(w, q)
		return
	}
	from, to := cut(len(f.files[number]))
	_ = json.NewEncoder(w).Encode(f.files[number][from:to])
}

// The recollection says clean only for a forge that agrees with the list, and otherwise says why not.
// regression: #2703
func TestRecollectVerdicts(t *testing.T) {
	const token = "a-token-for-the-test"
	page := func(q *http.Request) string { return q.URL.Query().Get("page") }
	for _, c := range []struct {
		name    string
		change  func(*recollectWorld, *recollector, *inventory, *cohort)
		verdict string
		why     string
	}{
		{"agrees", nil, recollectClean, ""},
		{"a page left out of the list", func(_ *recollectWorld, _ *recollector, inv *inventory, _ *cohort) {
			inv.Records = slices.Delete(inv.Records, 100, 200)
		}, recollectFailed, "#150 was merged by the cutoff and is not in the list"},
		{"a candidate left out", func(_ *recollectWorld, _ *recollector, _ *inventory, co *cohort) {
			co.Members = co.Members[:2]
		}, recollectFailed, "#30 is a candidate by [backfill], and the list has []"},
		{"a candidate too many", func(_ *recollectWorld, _ *recollector, _ *inventory, co *cohort) {
			co.Members[2].Number = 31
		}, recollectFailed, "#31 is a candidate by [], and the list has [backfill]"},
		{"the trailer path left out", func(_ *recollectWorld, _ *recollector, _ *inventory, co *cohort) {
			co.Members[0].Paths = []string{"backfill"}
		}, recollectFailed, "#150 is a candidate by [backfill trailer]"},
		{"a record changed", func(f *recollectWorld, _ *recollector, _ *inventory, _ *cohort) {
			f.pulls[40]["body"] = "edited"
		}, recollectUnknown, "#41 was changed after the list was made"},
		{"a record gone", func(f *recollectWorld, _ *recollector, _ *inventory, _ *cohort) {
			f.pulls = slices.Delete(f.pulls, 40, 41)
		}, recollectUnknown, "the forge no longer returns #41"},
		{"a file list changed", func(f *recollectWorld, _ *recollector, _ *inventory, _ *cohort) {
			f.files[150][129].Status = "added"
		}, recollectUnknown, "the files of #150 are not the ones in the list"},
		{"a record twice", func(f *recollectWorld, _ *recollector, _ *inventory, _ *cohort) {
			f.pulls = slices.Insert(f.pulls, 100, f.pulls[99])
		}, recollectUnknown, "returned #100 twice"},
		{"out of order", func(f *recollectWorld, _ *recollector, _ *inventory, _ *cohort) {
			f.pulls[3], f.pulls[4] = f.pulls[4], f.pulls[3]
		}, recollectUnknown, "#4 is out of order"},
		{"the walks disagree", func(f *recollectWorld, _ *recollector, _ *inventory, _ *cohort) {
			f.serve = func(_ http.ResponseWriter, _ *http.Request, walk int) bool {
				if walk == 2 {
					f.pulls[40]["body"] = "edited between the walks"
				}
				return false
			}
		}, recollectUnknown, "the two walks disagree"},
		{"too many pages", func(_ *recollectWorld, r *recollector, _ *inventory, _ *cohort) { r.limits.pages = 2 }, recollectUnknown, "did not end within 2 pages"},
		{"too many file pages", func(_ *recollectWorld, r *recollector, _ *inventory, _ *cohort) { r.limits.filePages = 1 }, recollectUnknown, "the files of #150 did not end within 1 pages"},
		{"too many requests", func(_ *recollectWorld, r *recollector, _ *inventory, _ *cohort) { r.limits.requests = 5 }, recollectUnknown, "the bound of 5 requests is spent"},
		{"a response too long", func(_ *recollectWorld, r *recollector, _ *inventory, _ *cohort) { r.limits.response = 1000 }, recollectUnknown, "over the byte bound"},
		{"too many bytes in all", func(_ *recollectWorld, r *recollector, _ *inventory, _ *cohort) { r.limits.total = 50_000 }, recollectUnknown, "over the byte bound"},
		{"too long", func(_ *recollectWorld, r *recollector, _ *inventory, _ *cohort) { r.limits.time = time.Nanosecond }, recollectUnknown, "deadline exceeded"},
		{"a redirect", func(f *recollectWorld, _ *recollector, _ *inventory, _ *cohort) {
			f.serve = func(w http.ResponseWriter, q *http.Request, _ int) bool {
				if page(q) == "2" {
					http.Redirect(w, q, "/elsewhere", http.StatusFound)
				}
				return page(q) == "2"
			}
		}, recollectUnknown, "status 302"},
		{"a refusal", func(f *recollectWorld, _ *recollector, _ *inventory, _ *cohort) {
			f.serve = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
				w.WriteHeader(http.StatusForbidden)
				return true
			}
		}, recollectUnknown, "status 403"},
		{"no token", func(_ *recollectWorld, r *recollector, _ *inventory, _ *cohort) { r.token = "" }, recollectUnknown, "nothing was read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newRecollectWorld()
			inv, co := f.lists(t)
			srv := httptest.NewServer(f)
			defer srv.Close()
			var out bytes.Buffer
			r := &recollector{base: srv.URL, token: token, limits: recollectLimits, next: srv.Client().Transport, w: &out}
			if c.change != nil {
				c.change(f, r, &inv, &co)
			}
			verdict, why := r.run(inv, co)
			said := strings.Join(why, "\n")
			if verdict != c.verdict || !strings.Contains(said, c.why) {
				t.Errorf("got %s: %s\nwant %s: %s", verdict, said, c.verdict, c.why)
			}
			if clean := strings.HasSuffix(out.String(), "\nRECOLLECT checked-clean\n"); clean != (c.verdict == recollectClean) {
				t.Errorf("clean marker: %t\n%s", clean, out.String())
			}
			if strings.Contains(out.String()+said, token) {
				t.Error("the token was printed")
			}
			if slices.Contains(f.asked, "/elsewhere") || r.token == "" && len(f.asked) > 0 {
				t.Errorf("read what it should not have: %v", f.asked)
			}
			if c.change == nil && len(f.asked) != 10 { // two walks of three pages, and four pages of files
				t.Errorf("%d requests: %v", len(f.asked), f.asked)
			}
		})
	}
}

// Only the announced reads leave.
// regression: #2703
func TestRecollectFence(t *testing.T) {
	r := &recollector{limits: recollectLimits, allowed: map[string]bool{"https://forge.test/repos/a/b/pulls": true},
		next: http.NewFileTransport(http.Dir(t.TempDir()))}
	for _, c := range []struct {
		method, url string
		ok          bool
	}{
		{"GET", "https://forge.test/repos/a/b/pulls?page=1", true},
		{"POST", "https://forge.test/repos/a/b/pulls", false},
		{"GET", "http://forge.test/repos/a/b/pulls", false},
		{"GET", "https://other.test/repos/a/b/pulls", false},
		{"GET", "https://forge.test/repos/a/b/pulls/7/files", false},
	} {
		at, err := url.Parse(c.url)
		if err != nil {
			t.Fatal(err)
		}
		if resp, err := r.RoundTrip(&http.Request{Method: c.method, URL: at}); (err == nil) != c.ok {
			t.Errorf("%s %s: %v", c.method, c.url, err)
		} else if err == nil {
			_ = resp.Body.Close()
		}
	}
	if r.calls != 1 {
		t.Errorf("%d requests left", r.calls)
	}
}
