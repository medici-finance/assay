package control

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/kube"
)

// blindPods cannot be listed.
type blindPods struct{ kube.Pods }

func (blindPods) List(context.Context) ([]kube.Pod, error) {
	return nil, errors.New("the cluster is busy")
}

// A cluster that cannot say which pods run has not lost them.
func TestUnreadablePodsAreNotLost(t *testing.T) {
	r := newRig(t)
	r.idle()
	c := r.still(t)
	r.queue(t, c, "s/0", "s/1")
	r.attempt(t, "s/0", "build", "x")
	r.sql(t, `INSERT INTO attempts (job_id,kind,n,subject,pod) VALUES (2,'build',1,'x','new')`)
	c.Pods = blindPods{r.pods}
	if err := c.pods(context.Background()); err == nil {
		t.Error("no error")
	}
	r.expect(t, "live", "2", `SELECT count(*)::text FROM attempts WHERE live`)
}

// One controller leads at a time. It stops when its lock is gone, and gives the lock back when it ends.
func TestOneControllerLeads(t *testing.T) {
	r := newRig(t)
	a, b := r.still(t), r.still(t)
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	short, end := context.WithCancel(ctx)
	defer end()
	ended := make(chan error, 1)
	go func() { ended <- a.lead(short) }()
	eventually(t, "a leads", a.Leads)
	second, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	if err := b.lead(second); err != nil || second.Err() != nil {
		t.Errorf("a second one led beside the first: %v", err)
	}
	const holders = `SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND objid=$1 AND database=(SELECT oid FROM pg_database WHERE datname=current_database())`
	r.sql(t, `SELECT pg_terminate_backend(pid) FROM pg_locks WHERE locktype='advisory' AND objid=$1 AND database=(SELECT oid FROM pg_database WHERE datname=current_database())`, lockID)
	if err := <-ended; err == nil || ctx.Err() != nil || a.Leads() {
		t.Errorf("without its lock it went on: %v", err)
	}
	go func() { ended <- a.lead(short) }()
	eventually(t, "a leads again", a.Leads)
	end()
	<-ended
	if n := r.count(t, holders, lockID); n != 0 || a.Leads() {
		t.Error("it ended and still holds the lock")
	}
}

// What a restarted controller makes again must be what it was, or it is not used.
func TestSavedWorkIsWhatItWas(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	base := r.head(t)
	_, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "s/0", "s/1")
	_, data := r.saved(t, c, base)
	fresh := r.still(t)
	_, err = fresh.Main(ctx)
	ok(t, err)
	other := "0123456789012345678901234567890123456789"
	r.sql(t, `INSERT INTO bundles (job_id,kind,sha,data) VALUES (1,'head',$1,$2)`, other, data)
	if err := fresh.needHead(ctx, 1, other); err == nil {
		t.Error("another commit was taken for the saved one")
	}
	head := r.change(t, fresh, base, map[string]string{"g": "x"})
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (2,$1,$2,$3)`, other, base, head)
	if err := fresh.needCandidate(ctx, other); !errors.Is(err, errRebuild) {
		t.Errorf("another merge was taken for the candidate: %v", err)
	}
}

// Each kind of work has its own time, and the worker is told of it. Work that is on main already is not compared with what was before.
func TestWhatAWorkerIsTold(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	c.Cfg.BuildLimit, c.Cfg.CheckLimit, c.Cfg.WorkerEnv = 7*time.Hour, 3*time.Hour, map[string]string{"GOPROXY": "p"}
	if c.limit("build") != 7*time.Hour || c.limit("review") != 7*time.Hour || c.limit("check") != 3*time.Hour {
		t.Error("limits are mixed up")
	}
	seen := &onePod{Pods: r.pods}
	c.Pods = seen
	ok(t, c.create(ctx, 5, 1, "check", "p"))
	if s := seen.spec; s.Env["GOPROXY"] != "p" || s.Env["FLEET_TOKEN"] != c.Token(5) || s.LimitSecs < 3*3600 || s.LimitSecs > 4*3600 {
		t.Errorf("%+v", s)
	}
	main, err := c.Main(ctx)
	ok(t, err)
	r.queue(t, c, "s/0", "s/1")
	r.sql(t, `UPDATE jobs SET checks='[{"id":"1","class":"ci","run":"go test -run TestX ./...","expect":[{"kind":"exit","value":"0"}]},{"id":"2","class":"human","text":"is it nice?"}]'`)
	r.sql(t, `UPDATE jobs SET built=true WHERE key='s/1'`)
	head := r.change(t, c, main, map[string]string{"x_test.go": "package x"})
	r.sql(t, `INSERT INTO candidates (job_id,sha,parent_sha,head_sha) VALUES (1,$1,$2,$1)`, head, main)
	for key, old := range map[string]bool{"s/0": true, "s/1": false} {
		s, err := c.SpecFor(ctx, r.attempt(t, key, "check", head))
		if err != nil || (s.Old != nil) != old || s.LimitSecs != 3*3600 {
			t.Errorf("%s: %+v %v", key, s, err)
		}
		if len(s.Checks) != 1 || s.Checks[0].ID != "1" {
			t.Errorf("%s: a worker is given checks that it cannot run: %+v", key, s.Checks)
		}
	}
}

type onePod struct {
	kube.Pods
	spec kube.PodSpec
}

func (p *onePod) Create(_ context.Context, s kube.PodSpec) error { p.spec = s; return nil }

// Every setting of the owner reaches the pod, and what the worker has to know reaches the worker.
func TestSettingsReachPodAndWorker(t *testing.T) {
	r, c := trainRig(t)
	ctx := context.Background()
	pods := &onePod{Pods: r.pods}
	c.Pods = pods
	c.Cfg.URL, c.Cfg.Image, c.Cfg.CPU, c.Cfg.Memory, c.Cfg.MemoryLimit, c.Cfg.Disk, c.Cfg.CPULimit = "http://c", "image", "1", "2Gi", "3Gi", "4Gi", "5"
	c.Cfg.RuntimeClass, c.Cfg.NodeSelector, c.Cfg.WorkerEnv = "gvisor", map[string]string{"pool": "work"}, map[string]string{"A": "b"}
	c.Cfg.Site, c.Cfg.Model, c.Cfg.Lease, c.Cfg.BuildLimit, c.Cfg.CheckLimit = forge.Site{Git: "https://forge", Repo: "o/r"}, "model", 12*time.Second, time.Hour, 2*time.Hour
	for kind, limit := range map[string]int{"build": 3600, "review": 3600, "check": 7200} {
		ok(t, c.create(ctx, 7, 5, kind, "p-"+kind))
		want := kube.PodSpec{Name: "p-" + kind, Image: "image", CPU: "1", Memory: "2Gi", MemoryLimit: "3Gi", Disk: "4Gi", CPULimit: "5", RuntimeClass: "gvisor",
			NodeSelector: map[string]string{"pool": "work"}, Env: map[string]string{"FLEET_URL": "http://c", "FLEET_TOKEN": c.Token(7), "A": "b"},
			Labels: map[string]string{"fleet/job": "5", "fleet/kind": kind}, LimitSecs: limit + 300}
		if !reflect.DeepEqual(pods.spec, want) {
			t.Errorf("%s:\n%+v, want\n%+v", kind, pods.spec, want)
		}
	}
	main := r.head(t)
	r.queue(t, c, "a")
	r.sql(t, `UPDATE jobs SET state='building', base_sha=$1`, main)
	id := r.attempt(t, "a", "build", main)
	s, err := c.SpecFor(ctx, id)
	ok(t, err)
	got := []any{s.Attempt, s.Key, s.Kind, s.RepoPath, s.Origin, s.Subject, s.SubjectRef, s.Model, s.LeaseSecs, s.LimitSecs}
	if want := []any{id, "a", "build", "/git/repo", "https://forge/o/r.git", main, attemptRef(id), "model", 12, 3600}; !reflect.DeepEqual(got, want) {
		t.Errorf("the worker is told\n%v, want\n%v", got, want)
	}
}

// A controller that stands by keeps near main, and leaves a forge that does not answer in peace.
func TestStandingByIsNoFlood(t *testing.T) {
	r := newRig(t)
	c := r.still(t)
	f := &faulty{Forge: r.forge, err: errLost}
	c.Forge = f
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	c.warm(ctx)
	if n := f.count["Fetch"]; n != 1 {
		t.Errorf("%d requests in less than half a second", n)
	}
	c.Forge = r.forge
	ctx, cancel = context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	c.warm(ctx)
	if c.main != r.head(t) {
		t.Errorf("it is at %q", c.main)
	}
}
