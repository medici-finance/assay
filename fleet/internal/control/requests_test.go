package control

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/kube"
)

// told is a forge that writes down each request with all it was given, once.
type told struct {
	forge.Forge
	mu   *sync.Mutex
	list *[]string
	late *[]string // requests that nothing would end before 3 minutes
}

func (f told) say(ctx context.Context, call string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if end, ok := ctx.Deadline(); !ok || time.Until(end) > 3*time.Minute {
		*f.late = append(*f.late, call)
	}
	if s := call + fmt.Sprintf(" %q", args); !slices.Contains(*f.list, s) {
		*f.list = append(*f.list, s)
	}
}

func (f told) Ref(ctx context.Context, repo, b string) (string, error) {
	f.say(ctx, "Ref", repo, b)
	return f.Forge.Ref(ctx, repo, b)
}
func (f told) FindPR(ctx context.Context, repo, b string) (int, error) {
	f.say(ctx, "FindPR", repo, b)
	return f.Forge.FindPR(ctx, repo, b)
}
func (f told) OpenPR(ctx context.Context, repo, b, title, body string) (int, error) {
	f.say(ctx, "OpenPR", repo, b, title, body)
	return f.Forge.OpenPR(ctx, repo, b, title, body)
}
func (f told) ClosePR(ctx context.Context, repo string, n int) error {
	f.say(ctx, "ClosePR", repo, fmt.Sprint(n))
	return f.Forge.ClosePR(ctx, repo, n)
}
func (f told) IsOpen(ctx context.Context, repo string, n int) (bool, error) {
	f.say(ctx, "IsOpen", repo, fmt.Sprint(n))
	return f.Forge.IsOpen(ctx, repo, n)
}
func (f told) Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error) {
	f.say(ctx, "Approved", repo, fmt.Sprint(n), sha, login)
	return f.Forge.Approved(ctx, repo, n, sha, login)
}
func (f told) Approve(ctx context.Context, repo string, n int, sha, body string) error {
	f.say(ctx, "Approve", repo, fmt.Sprint(n), sha, body)
	return f.Forge.Approve(ctx, repo, n, sha, body)
}
func (f told) Push(ctx context.Context, dir, repo, b, sha string, old *string) error {
	was := "whatever is there"
	if old != nil {
		was = *old
	}
	f.say(ctx, "Push", dir, repo, b, sha, was)
	return f.Forge.Push(ctx, dir, repo, b, sha, old)
}
func (f told) OpenPRs(ctx context.Context, repo string) ([]forge.PR, error) {
	f.say(ctx, "OpenPRs", repo)
	return f.Forge.OpenPRs(ctx, repo)
}
func (f told) Branches(ctx context.Context, repo string) ([]string, error) {
	f.say(ctx, "Branches", repo)
	return f.Forge.Branches(ctx, repo)
}
func (f told) FetchRef(ctx context.Context, dir, repo, ref string) (string, error) {
	f.say(ctx, "FetchRef", dir, repo, ref)
	return f.Forge.FetchRef(ctx, dir, repo, ref)
}
func (f told) SwapRef(ctx context.Context, dir, repo, ref, id, old string) error {
	f.say(ctx, "SwapRef", dir, repo, ref, id, old)
	return f.Forge.SwapRef(ctx, dir, repo, ref, id, old)
}
func (f told) Fetch(ctx context.Context, dir, repo string) (string, error) {
	f.say(ctx, "Fetch", dir, repo)
	return f.Forge.Fetch(ctx, dir, repo)
}

// toldPods is the same for the cluster.
type toldPods struct {
	kube.Pods
	told
}

func (p toldPods) Create(ctx context.Context, s kube.PodSpec) error {
	p.say(ctx, "Create", s.Name)
	return p.Pods.Create(ctx, s)
}
func (p toldPods) List(ctx context.Context) ([]kube.Pod, error) {
	p.say(ctx, "List")
	return p.Pods.List(ctx)
}
func (p toldPods) Delete(ctx context.Context, name string) error {
	p.say(ctx, "Delete", name)
	return p.Pods.Delete(ctx, name)
}
func (p toldPods) DeleteAll(ctx context.Context) error {
	p.say(ctx, "DeleteAll")
	return p.Pods.DeleteAll(ctx)
}

// All that the forge, the old tools and the people who read there get from a job on its way from the queue to main, and from one that is
// cancelled when its pull request is open: every request with everything in it, and the text of each object.
func TestWhatTheForgeIsTold(t *testing.T) {
	r := newRig(t)
	r.claim = "r"
	r.reviewer = &Identity{Login: "rev[bot]", Forge: identity{r.forge, "rev[bot]"}}
	ctx := context.Background()
	c := r.still(t)
	set(t, c, "auto", 10, 100000)
	var mu sync.Mutex
	var list, reviewer, cluster, late []string // the reviewer may be asked before the landing or after it
	c.Forge = told{r.forge, &mu, &list, &late}
	c.Reviewer = &Identity{Login: "rev[bot]", Forge: told{r.reviewer.Forge, &mu, &reviewer, &late}}
	c.Pods = toldPods{r.pods, told{nil, &mu, &cluster, &late}}
	base := r.head(t)
	r.queue(t, c, "s/01-A_b", "s/02")
	r.sql(t, `UPDATE jobs SET title=E'Fix\n the\tthing' WHERE id=1`)
	r.sql(t, `UPDATE jobs SET state='held', pr=77 WHERE id=2`)
	ok(t, c.Cancel(ctx, "kim", 2))
	r.act(t, c)
	for range 300 {
		if r.count(t, `SELECT count(*) FROM jobs WHERE state='done' AND NOT claimed`) == 1 {
			break
		}
		var wg sync.WaitGroup
		c.Tick(ctx, &wg)
		wg.Wait()
		sleep(ctx, 20*time.Millisecond)
	}
	if len(late) > 0 {
		t.Errorf("a forge or a cluster that hangs would hold up the loop: no limit for %q", late)
	}
	slices.Sort(cluster)
	if got := strings.Join(cluster, " "); got != `Create ["job-1-1-build"] Create ["job-1-2-review"] Create ["job-1-3-check"] Delete ["job-1-1-build"] Delete ["job-1-2-review"] Delete ["job-1-3-check"] List []` {
		t.Errorf("the cluster is asked: %s", got)
	}
	tag := "?"
	for _, l := range list {
		if w := strings.Fields(l); w[0] == "SwapRef" && tag == "?" {
			tag = strings.Trim(w[4], `"`)
		}
	}
	job := func(col string) string { return r.text(t, `SELECT `+col+` FROM jobs WHERE id=1`) }
	object := func(id string) string {
		return regexp.MustCompile(`> \d+ `).ReplaceAllString(git(t, string(c.Mirror), "cat-file", "-p", id), "> TIME ")
	}
	names := strings.NewReplacer(string(c.Mirror), "MIRROR", base, "BASE", job("head_sha"), "HEAD", job("landed_sha"), "MERGE", tag, "TAG", job("uid"), "UID", job("uid")[:12], "UID12")
	for _, part := range []struct{ what, got, want string }{
		{"the forge is asked", strings.Join(list, "\n"), `ClosePR ["o/r" "77"]
Fetch ["MIRROR" "o/r"]
FetchRef ["MIRROR" "o/r" "refs/dispatch/r--s--01-A_b"]
SwapRef ["MIRROR" "o/r" "refs/dispatch/r--s--01-A_b" "TAG" ""]
Ref ["o/r" "fleet/UID12-s-01-a-b"]
Push ["MIRROR" "o/r" "fleet/UID12-s-01-a-b" "HEAD" "whatever is there"]
FindPR ["o/r" "fleet/UID12-s-01-a-b"]
OpenPR ["o/r" "fleet/UID12-s-01-a-b" "Fix the thing" "Made by the Assay fleet, job 1.\n\nBrief: s/01-A_b\n"]
Push ["MIRROR" "o/r" "main" "MERGE" "BASE"]
SwapRef ["MIRROR" "o/r" "refs/dispatch/r--s--01-A_b" "" "TAG"]`},
		{"the forge is asked as the reviewer", strings.Join(reviewer, "\n"), `Approved ["o/r" "1" "HEAD" "rev[bot]"]
Approve ["o/r" "1" "HEAD" "The Assay fleet reviewed commit HEAD and found nothing that must change. The reviewing worker was not the one that made the change.\n\nOn-behalf-of: human:kim mode:unattended\n"]`},
		{"what lands is", object(job("landed_sha")), "tree " + git(t, string(c.Mirror), "rev-parse", job("head_sha")+"^{tree}") + `
parent BASE
parent HEAD
author Assay fleet <fleet@localhost> TIME +0000
committer Assay fleet <fleet@localhost> TIME +0000

Fix the thing

Brief: s/01-A_b
Fleet-Job: UID`},
		// deskclaim-ref finds the claim by its ref and reads the line. Both name the same brief.
		{"the claim is", object(tag), `object e69de29bb2d1d6434b8b29ae775ad8c2e48c5391
type blob
tag dispatch/r--s--01-A_b
tagger assay dispatch-claim <dispatch-claim@assay.invalid> TIME +0000

dispatch-claim r--s--01-A_b owner=fleet-UID state=dispatched branch=fleet/UID12-s-01-a-b note=Assay_fleet_job_1`},
		{"the history of the job is", r.text(t, `SELECT string_agg(concat_ws(' | ',attempt_id,kind,nullif(from_state,'')||' to '||to_state,actor,nullif(detail,'')),E'\n' ORDER BY id) FROM events WHERE job_id=1`), `state | test
claimed | controller | refs/dispatch/r--s--01-A_b
state | queued to building | controller
1 | attempt-start | controller | build job-1-1-build
1 | attempt-ok | worker | build: 
state | building to publishing | controller
state | publishing to reviewing | controller
2 | attempt-start | controller | review job-1-2-review
2 | attempt-ok | worker | review: 
state | reviewing to ready | reviewer
candidate | controller | MERGE on BASE
3 | attempt-start | controller | check job-1-3-check
3 | attempt-ok | worker | check: 
state | ready to landing | controller | MERGE
state | landing to done | controller | MERGE
claim-released | controller | refs/dispatch/r--s--01-A_b`},
		{"the evidence is", r.text(t, `SELECT string_agg(concat_ws(' | ',job_id,attempt_id,commit_sha,kind,row_id,command,exit_code,pass,unknown,output,output_sha),E'\n' ORDER BY id) FROM evidence`), "1 | 2 | HEAD | review | review |  | 0 | t | f |  | \n1 | 2 | HEAD | review | security |  | 0 | t | f |  | \n" +
			"1 | 3 | MERGE | check | 1 | look | 0 | t | f | good Fix\n the\tthing | " + strings.Repeat("ab", 32)},
	} {
		if got := names.Replace(part.got); got != part.want {
			t.Errorf("%s\n%s\nwant\n%s", part.what, got, part.want)
		}
	}
}
