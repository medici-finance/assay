package controller

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/staged"
	"github.com/medici-finance/assay/verifyctl/token"
)

var (
	sha  = func(c string) string { return strings.Repeat(c, 40) }
	base = sha("b")
	head = sha("a")
	key  = func() *rsa.PrivateKey { k, _ := rsa.GenerateKey(rand.Reader, 2048); return k }()
)

func newRun(t *testing.T, purpose credit.Purpose, edit func(*v1alpha1.VerifyRunSpec)) *v1alpha1.VerifyRun {
	t.Helper()
	at := head
	if purpose.AtBase() {
		at = base
	}
	s := v1alpha1.VerifyRunSpec{
		Check: v1alpha1.Check{APIVersion: v1alpha1.CheckAPIVersion, ID: "s/01#1", Lane: "offline", Image: "verify-runner",
			Sources:       []v1alpha1.CheckSource{{Repo: "o/subject", At: "subject", Path: "/src/subject"}},
			Run:           v1alpha1.CheckRun{Argv: []string{"tools/check", "$$ $(HOME)"}, Timeout: metav1.Duration{Duration: time.Minute}},
			Expect:        v1alpha1.Expect{Exit: 3, Output: &v1alpha1.OutputMatch{Regex: "^REFUSED$", Lines: "1"}},
			Discriminates: "base", RowDigest: "sha256:" + strings.Repeat("2", 64)},
		Image:    "registry.test/runner@sha256:" + strings.Repeat("1", 64),
		Sources:  []v1alpha1.ResolvedSource{{Repo: "o/subject", Commit: at}},
		Delivery: v1alpha1.Delivery{Base: base, Head: head}, Purpose: purpose,
	}
	if edit != nil {
		edit(&s)
	}
	var err error
	if s.SpecDigest, err = check.Digest(s.Check); err != nil {
		t.Fatal(err)
	}
	run := &v1alpha1.VerifyRun{ObjectMeta: metav1.ObjectMeta{Namespace: "checks", UID: "run-uid"}, Spec: s}
	if run.Name, err = check.Name(s); err != nil {
		t.Fatal(err)
	}
	return run
}

type logs struct {
	out  string
	next *string // of the compare Job, if set
	err  error
}

func (l *logs) Read(_ context.Context, _, pod, _ string, _ int64) ([]byte, error) {
	if l.next != nil && strings.HasSuffix(pod, "-compare-x") {
		return []byte(*l.next), l.err
	}
	return []byte(l.out), l.err
}

type minter struct {
	asked []string
	err   error
}

func (m *minter) Mint(_ context.Context, repo string, want token.Permissions) (token.Token, error) {
	m.asked = append(m.asked, fmt.Sprint(repo, want))
	return token.Token{Value: fmt.Sprintf("token-%d", len(m.asked))}, m.err
}

// rig is a controller on a fake API server, plus a stand-in for the Job controller and kubelet.
type rig struct {
	*testing.T
	c          client.Client
	r          *Reconciler
	logs       *logs
	dir        string
	now        time.Time
	created    []string // every Job ever created
	mint       *minter
	failNext   func(op string, o client.Object) error
	failDelete func(client.Object) error
	run        types.NamespacedName
}

func newRig(t *testing.T, runs ...*v1alpha1.VerifyRun) *rig {
	t.Helper()
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	_ = v1alpha1.AddToScheme(s)
	g := &rig{T: t, logs: &logs{out: "REFUSED\n"}, mint: &minter{}, dir: t.TempDir(), now: time.Unix(1_800_000_000, 0)}
	trip := func(op string, o client.Object) error {
		_, isRun := o.(*v1alpha1.VerifyRun)
		_, isPod := o.(*corev1.Pod)
		if g.failNext == nil || isPod || op == "status" && !isRun { // the stand-in's own writes
			return nil
		}
		return g.failNext(op, o)
	}
	b := fake.NewClientBuilder().WithScheme(s).WithStatusSubresource(&v1alpha1.VerifyRun{}, &batchv1.Job{}, &corev1.Pod{}).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
				if j, ok := o.(*batchv1.Job); ok {
					j.UID = types.UID(fmt.Sprintf("job-%d", len(g.created)+1))
				}
				if err := c.Create(ctx, o, opts...); err != nil {
					return err
				}
				if j, ok := o.(*batchv1.Job); ok {
					g.created = append(g.created, j.Name)
				}
				return trip("create", o)
			},
			Delete: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.DeleteOption) error {
				if g.failDelete != nil {
					if err := g.failDelete(o); err != nil {
						return err
					}
				}
				return c.Delete(ctx, o, opts...)
			},
			SubResourceUpdate: func(ctx context.Context, c client.Client, sub string, o client.Object, opts ...client.SubResourceUpdateOption) error {
				if err := trip("status", o); err != nil {
					return err
				}
				return c.SubResource(sub).Update(ctx, o, opts...)
			},
		})
	for _, r := range runs {
		b = b.WithObjects(r)
		g.run = client.ObjectKeyFromObject(r)
	}
	g.c = b.Build()
	signer, err := record.NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	g.r = &Reconciler{Client: g.c, Logs: g.logs, Store: record.Dir(g.dir), Signer: signer, Now: func() time.Time { return g.now },
		Config: Config{Namespace: "checks", Repos: []string{"o/subject", "O/Sibling"}, StorageSize: "1Gi", MaxActive: 1, StageDeadline: time.Minute, Backoff: 30 * time.Second,
			InputRetry: 10 * time.Minute, ProbeTargets: []string{"192.0.2.1:443"}, StageServiceAccount: "verify-stage", WitnessServiceAccount: "verify-witness", Tokens: g.mint, GitHubAPI: "https://api.test"}}
	return g
}

func (g *rig) step() error {
	_, err := g.r.Reconcile(context.Background(), ctrl.Request{NamespacedName: g.run})
	return err
}

func (g *rig) steps(n int) {
	g.Helper()
	for range n {
		if err := g.step(); err != nil {
			g.Fatal(err)
		}
	}
}

func (g *rig) get() *v1alpha1.VerifyRun {
	g.Helper()
	run := &v1alpha1.VerifyRun{}
	if err := g.c.Get(context.Background(), g.run, run); err != nil {
		g.Fatal(err)
	}
	return run
}

func (g *rig) secrets() []corev1.Secret {
	l := &corev1.SecretList{}
	_ = g.c.List(context.Background(), l)
	return l.Items
}

func (g *rig) jobs() []batchv1.Job {
	l := &batchv1.JobList{}
	_ = g.c.List(context.Background(), l)
	return l.Items
}

func term(name string, exit int32, reason, msg string) corev1.ContainerStatus {
	t := metav1.Unix(1_799_999_000, 0)
	return corev1.ContainerStatus{Name: name, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{
		ExitCode: exit, Reason: reason, Message: msg, StartedAt: t, FinishedAt: metav1.Unix(t.Unix()+5, 0)}}}
}

// end finishes the current Job: init and main are its two container statuses.
func (g *rig) end(suffix string, init, main corev1.ContainerStatus, edits ...func(*batchv1.Job, *corev1.Pod)) {
	g.Helper()
	ctx := context.Background()
	st := g.get().Status
	job := &batchv1.Job{}
	if err := g.c.Get(ctx, types.NamespacedName{Namespace: "checks", Name: fmt.Sprintf("%s-%d-%s", g.run.Name, st.Try, suffix)}, job); err != nil {
		g.Fatal(err)
	}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "checks", Name: job.Name + "-x", UID: "pod-uid", Labels: map[string]string{batchv1.ControllerUidLabel: string(job.UID)}}}
	pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses = []corev1.ContainerStatus{init}, []corev1.ContainerStatus{main}
	cond := batchv1.JobCondition{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}
	if init.State.Terminated.ExitCode != 0 || main.State.Terminated == nil || main.State.Terminated.ExitCode != 0 {
		cond = batchv1.JobCondition{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonBackoffLimitExceeded}
	}
	job.Status.Conditions = []batchv1.JobCondition{cond}
	for _, e := range edits {
		e(job, pod)
	}
	if err := errors.Join(g.c.Create(ctx, pod), g.c.Status().Update(ctx, job)); err != nil {
		g.Fatal(err)
	}
}

func (g *rig) endStage() {
	g.Helper()
	g.end("stage", term("source", 0, "Completed", "{}"), term("cache", 0, "Completed", `{"digest":"sha256:staged"}`))
}

func (g *rig) endWitness(exit int32, reason, msg string) {
	g.Helper()
	g.end("witness", term("seed", 0, "Completed", `{"egress":["192.0.2.1:443 refused"]}`), term("witness", exit, reason, msg))
}

// toWitness takes a fresh run to a created witness Job.
func (g *rig) toWitness() { g.Helper(); g.steps(2); g.endStage(); g.steps(2) }

func (g *rig) records() []record.Statement {
	g.Helper()
	st, err := record.Dir(g.dir).Load(&key.PublicKey)
	if err != nil {
		g.Fatal(err)
	}
	return st
}

func (g *rig) want(phase v1alpha1.Phase, o credit.Outcome, records int) *v1alpha1.VerifyRun {
	g.Helper()
	run, recs := g.get(), g.records()
	if run.Status.Phase != phase || run.Status.Outcome != o || len(recs) != records {
		g.Fatalf("phase %s outcome %s records %d (%s), want %s %s %d", run.Status.Phase, run.Status.Outcome, len(recs), run.Status.Reason, phase, o, records)
	}
	return run
}

func TestOutcomes(t *testing.T) {
	for _, c := range []struct {
		name    string
		purpose credit.Purpose
		exit    int32
		out     string
		want    credit.Outcome
		notes   string
	}{
		{"pass on main", credit.Postmerge, 3, "REFUSED\n", credit.Pass, ""},
		{"a go test found its test", credit.Postmerge, 3, "REFUSED\n", credit.Pass, "none \"^TestA$\"\nran \"^TestA$\"\n"},
		{"a go test found none", credit.Postmerge, 3, "REFUSED\n", credit.Fail, "ran \"^TestA$\"\nnone \"^TestB$\"\n"},
		{"a go test found none at base", credit.PostmergeBase, 3, "REFUSED\n", credit.NonDiscriminating, "none \"^TestB$\"\n"},
		{"fail beside a go test that found none", credit.Postmerge, 0, "REFUSED\n", credit.Fail, "none \"^TestB$\"\n"},
		{"wrong exit", credit.Postmerge, 0, "REFUSED\n", credit.Fail, ""},
		{"wrong output", credit.Postmerge, 3, "ok\n", credit.Fail, ""},
		{"extra line", credit.Postmerge, 3, "REFUSED\nmore\n", credit.Fail, ""},
		{"fail at base", credit.PostmergeBase, 1, "", credit.Fail, ""},
		{"pass at base", credit.PostmergeBase, 3, "REFUSED\n", credit.NonDiscriminating, ""},
		{"pass at authoring", credit.Author, 3, "REFUSED\n", credit.NonDiscriminating, ""},
		{"output over the limit", credit.Postmerge, 3, strings.Repeat("x", check.MaxOutput+1), credit.Spec, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t, newRun(t, c.purpose, nil))
			g.toWitness()
			g.logs.out = c.out
			g.endWitness(c.exit, "Error", c.notes)
			g.steps(3)
			run := g.want(v1alpha1.PhaseDone, c.want, 1)
			p := g.records()[0].Predicate
			if *p.ExitCode != c.exit || p.StagedDigest != "sha256:staged" || p.StageJob == nil || p.WitnessJob == nil || len(p.EgressProbe) != 1 || p.Pod.UID != "pod-uid" {
				t.Errorf("record is incomplete: %+v", p)
			}
			if _, err := os.Stat(g.dir + "/" + strings.TrimPrefix(run.Status.RecordDigest, "sha256:") + ".json"); err != nil {
				t.Error(err)
			}
			if j := g.jobs(); len(j) != 0 {
				t.Errorf("%d Jobs left behind", len(j))
			}
			if len(g.created) != 2 {
				t.Errorf("created %v", g.created)
			}
		})
	}
}

// A cluster fault is retried and never becomes an answer, whatever exit code came with it.
func TestInfraIsNeverAnAnswer(t *testing.T) {
	ok := term("seed", 0, "Completed", "{}")
	for name, fault := range map[string]func(*rig){
		"oom":    func(g *rig) { g.endWitness(3, "OOMKilled", "") },
		"killed": func(g *rig) { g.endWitness(137, "Error", "") },
		"seed failed": func(g *rig) {
			g.end("witness", term("seed", 1, "Error", `{"error":"open"}`), term("witness", 3, "Error", ""))
		},
		"no such tool": func(g *rig) { g.endWitness(128, "StartError", "exec: permission denied") },
		"no exit code": func(g *rig) { g.end("witness", ok, corev1.ContainerStatus{Name: "witness"}) },
		"evicted": func(g *rig) {
			g.end("witness", ok, term("witness", 3, "Error", ""), func(_ *batchv1.Job, p *corev1.Pod) { p.Status.Reason = "Evicted" })
		},
		"deadline": func(g *rig) {
			g.end("witness", ok, term("witness", 3, "Error", ""), func(j *batchv1.Job, _ *corev1.Pod) {
				j.Status.Conditions[0].Reason = batchv1.JobReasonDeadlineExceeded
				j.Status.Conditions[0].Type = batchv1.JobFailed
			})
		},
		"past timeout": func(g *rig) {
			g.end("witness", ok, term("witness", 3, "Error", ""), func(_ *batchv1.Job, p *corev1.Pod) {
				p.Status.ContainerStatuses[0].State.Terminated.FinishedAt = metav1.Unix(1_799_999_090, 0)
			})
		},
		"disrupted": func(g *rig) {
			g.end("witness", ok, term("witness", 3, "Error", ""), func(_ *batchv1.Job, p *corev1.Pod) {
				p.Status.Conditions = []corev1.PodCondition{{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue}}
			})
		},
		"job lost": func(g *rig) {
			for _, j := range g.jobs() {
				_ = g.c.Delete(context.Background(), &j)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := newRig(t, newRun(t, credit.PostmergeBase, nil))
			for try := int32(1); try <= maxInfraFailures; try++ {
				g.toWitness()
				_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
				fault(g)
				g.steps(1)
				if got := g.get().Status; got.InfraFailures != try {
					t.Fatalf("try %d: %d infra failures (%s)", try, got.InfraFailures, got.Reason)
				}
				if try < maxInfraFailures {
					g.want(v1alpha1.PhasePending, "", 0)
					made := len(g.created)
					g.steps(2) // before the backoff ends nothing starts
					if len(g.created) != made {
						t.Fatal("retried before the backoff ended")
					}
					g.now = g.now.Add(5 * time.Minute)
				}
				_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
			}
			g.want(v1alpha1.PhaseHeld, credit.Infra, 1)
			g.now = g.now.Add(24 * time.Hour)
			g.steps(3)
			if len(g.created) != 2*maxInfraFailures {
				t.Errorf("created %v", g.created)
			}
		})
	}
}

// A command that is killed or hangs, with no cause in the cluster, is retried; if it does it
// every time that counts against the check, never for it.
func TestDyingIsNoWayOutOfAFail(t *testing.T) {
	ok := term("seed", 0, "Completed", "{}")
	running := func(g *rig, suffix string) {
		started := metav1.NewTime(g.now.Add(-3 * time.Minute)) // the timeout is one
		g.end(suffix, ok, corev1.ContainerStatus{Name: "witness", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: started}}},
			func(j *batchv1.Job, _ *corev1.Pod) { j.Status.Conditions = nil })
	}
	guard := func(s *v1alpha1.VerifyRunSpec) { s.Check.Discriminates, s.Check.GuardReason = "guard", "r" }
	for name, c := range map[string]struct {
		purpose credit.Purpose
		edit    func(*v1alpha1.VerifyRunSpec)
		die     func(*rig)
		want    credit.Outcome
	}{
		"killed on main":       {credit.Postmerge, nil, func(g *rig) { g.endWitness(137, "Error", "") }, credit.Fail},
		"killed guard, author": {credit.Author, guard, func(g *rig) { g.endWitness(137, "Error", "") }, credit.Fail},
		"killed at the base":   {credit.PostmergeBase, nil, func(g *rig) { g.endWitness(137, "Error", "") }, credit.Infra},
		"killed at authoring":  {credit.Author, nil, func(g *rig) { g.endWitness(137, "Error", "") }, credit.Infra},
		"hangs on main":        {credit.Drift, nil, func(g *rig) { running(g, "witness") }, credit.Fail},
		"hangs at the base":    {credit.PostmergeBase, nil, func(g *rig) { running(g, "witness") }, credit.Infra},
		"late on main": {credit.Drift, nil, func(g *rig) {
			g.end("witness", ok, term("witness", 3, "Error", ""), func(_ *batchv1.Job, p *corev1.Pod) {
				p.Status.ContainerStatuses[0].State.Terminated.FinishedAt = metav1.Unix(1_799_999_090, 0)
			})
		}, credit.Fail},
		"compare_to hangs":      {credit.Postmerge, withCompare, func(g *rig) { g.endWitness(3, "Error", ""); g.steps(1); running(g, "compare") }, credit.Fail},
		"out of memory on main": {credit.Postmerge, nil, func(g *rig) { g.endWitness(137, "OOMKilled", "") }, credit.Infra},
		"lost by the kubelet":   {credit.Postmerge, nil, func(g *rig) { g.endWitness(137, "ContainerStatusUnknown", "") }, credit.Infra},
		"lost by a reboot":      {credit.Postmerge, nil, func(g *rig) { g.endWitness(255, "Unknown", "") }, credit.Infra},
		"evicted on main": {credit.Postmerge, nil, func(g *rig) {
			g.end("witness", ok, term("witness", 137, "Error", ""), func(_ *batchv1.Job, p *corev1.Pod) { p.Status.Reason = "Evicted" })
		}, credit.Infra},
		"Pod deleted on main": {credit.Postmerge, nil, func(g *rig) {
			g.end("witness", ok, term("witness", 137, "Error", ""), func(_ *batchv1.Job, p *corev1.Pod) { p.Finalizers = []string{"batch.kubernetes.io/job-tracking"} })
			_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
		}, credit.Infra},
	} {
		t.Run(name, func(t *testing.T) {
			g := newRig(t, newRun(t, c.purpose, c.edit))
			clear := func() {
				pods := &corev1.PodList{}
				_ = g.c.List(context.Background(), pods)
				for _, p := range pods.Items {
					p.Finalizers = nil
					_ = g.c.Update(context.Background(), &p)
					_ = g.c.Delete(context.Background(), &p)
				}
			}
			for try := 1; try <= maxInfraFailures; try++ {
				g.toWitness()
				clear()
				c.die(g)
				g.steps(1)
				if try < maxInfraFailures {
					g.want(v1alpha1.PhasePending, "", 0)
				}
				clear()
				g.now = g.now.Add(5 * time.Minute)
			}
			phase := v1alpha1.PhaseDone
			if c.want == credit.Infra {
				phase = v1alpha1.PhaseHeld
			}
			run := g.want(phase, c.want, 1)
			if run.Status.Reason == "" {
				t.Error("no reason")
			}
			made := len(g.created)
			g.now = g.now.Add(24 * time.Hour)
			g.steps(3)
			if len(g.created) != made || len(g.jobs()) != 0 {
				t.Errorf("the run goes on: created %v", g.created)
			}
		})
	}
}

func TestStillWithinTheTimeoutIsWaitedFor(t *testing.T) {
	g := newRig(t, newRun(t, credit.Postmerge, nil))
	g.toWitness()
	g.end("witness", term("seed", 0, "Completed", "{}"), corev1.ContainerStatus{Name: "witness", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(g.now.Add(-90 * time.Second))}}},
		func(j *batchv1.Job, _ *corev1.Pod) { j.Status.Conditions = nil })
	g.steps(2)
	if st := g.want(v1alpha1.PhaseWitnessing, "", 0).Status; st.InfraFailures != 0 {
		t.Error(st.Reason)
	}
}

func TestWaitingForAnInputEnds(t *testing.T) {
	run := newRun(t, credit.Postmerge, nil)
	run.Status.Try = maxTries - 2
	g := newRig(t, run)
	g.r.Config.Repos = nil
	for range 5 {
		g.steps(3)
		g.now = g.now.Add(11 * time.Minute)
	}
	st := g.want(v1alpha1.PhaseHeld, credit.Input, 1).Status
	if st.Try != maxTries || st.NotBefore != nil {
		t.Errorf("try %d, next at %v", st.Try, st.NotBefore)
	}
}

func TestOnlyConfiguredRepositoriesAreRead(t *testing.T) {
	sibling := newRun(t, credit.Postmerge, func(s *v1alpha1.VerifyRunSpec) {
		s.Check.Sources = append(s.Check.Sources, v1alpha1.CheckSource{Repo: "o/private", At: "main", Path: "/src/p"})
		s.Sources = append(s.Sources, v1alpha1.ResolvedSource{Repo: "o/private", Commit: base})
	})
	g := newRig(t, sibling)
	g.steps(3)
	if run := g.want(v1alpha1.PhaseHeld, credit.Input, 1); !strings.Contains(run.Status.Reason, "o/private") {
		t.Errorf("reason %q", run.Status.Reason)
	}
	if len(g.mint.asked) != 0 || len(g.created) != 0 {
		t.Errorf("minted %v, created %v", g.mint.asked, g.created)
	}
	g.r.Config.Repos = append(g.r.Config.Repos, "o/private")
	g.now = g.now.Add(11 * time.Minute)
	g.steps(2)
	if len(g.created) != 1 {
		t.Error("the run did not resume")
	}
}

func TestReasonsAreScrubbed(t *testing.T) {
	secret := "ghs_" + strings.Repeat("a", 36)
	g := newRig(t, newRun(t, credit.Postmerge, nil))
	for try := 1; try <= maxInfraFailures; try++ {
		g.steps(2)
		_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
		g.end("stage", term("source", 1, "Error", `{"error":"fatal: https://x:`+secret+`@h/ `+strings.Repeat("y", 3000)+`"}`), corev1.ContainerStatus{Name: "cache"})
		g.steps(1)
		run := g.get()
		for _, text := range []string{run.Status.Reason, fmt.Sprint(run.Status.Conditions)} {
			if strings.Contains(text, secret) || !strings.Contains(text, "[removed]") || strings.Contains(text, strings.Repeat("y", maxReason)) {
				t.Fatalf("try %d: %s", try, text)
			}
		}
		g.now = g.now.Add(5 * time.Minute)
	}
	g.want(v1alpha1.PhaseHeld, credit.Infra, 1)
	if r := g.records()[0].Predicate.Reason; strings.Contains(r, secret) || len(r) > maxReason+10 || !strings.HasPrefix(r, "source exited 1") {
		t.Errorf("the record says %q", r)
	}
}

// A claim's name can be worked out early, so the name alone does not make it ours.
func TestVolumeOfAnotherRunIsNotUsed(t *testing.T) {
	run := newRun(t, credit.Postmerge, nil)
	other := run.DeepCopy()
	other.UID, other.Status.Try = "other", 1
	g := newRig(t, run)
	claim := g.r.Config.pvc(other)
	claim.Labels = map[string]string{labelRunUID: "other"}
	if err := g.c.Create(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	g.steps(2)
	if st := g.want(v1alpha1.PhasePending, "", 0).Status; st.InfraFailures != 1 || len(g.created) != 0 {
		t.Fatalf("%d failures, created %v", st.InfraFailures, g.created)
	}
	g.now = g.now.Add(5 * time.Minute)
	g.toWitness()
	if len(g.created) != 2 {
		t.Errorf("created %v", g.created)
	}
}

func TestOnlyGuardChecksLearnTheDelivery(t *testing.T) {
	for _, guard := range []bool{false, true} {
		run := newRun(t, credit.Postmerge, func(s *v1alpha1.VerifyRunSpec) {
			if withCompare(s); guard {
				s.Check.Discriminates, s.Check.GuardReason = "guard", "r"
			}
		})
		g := newRig(t, run)
		for _, j := range []*batchv1.Job{g.r.Config.witnessJob(run), g.r.Config.compareJob(run)} {
			raw, _ := json.Marshal(j.Spec.Template.Spec)
			if got := strings.Contains(string(raw), "DELIVERY_") && strings.Contains(string(raw), base); got != guard {
				t.Errorf("guard %v: %s is told the delivery's commits: %v", guard, j.Name, got)
			}
		}
	}
}

func TestProgramMissingFromTheCommitIsAFail(t *testing.T) {
	g := newRig(t, newRun(t, credit.PostmergeBase, nil))
	g.toWitness()
	g.endWitness(128, "StartError", `exec: "tools/check": stat tools/check: no such file or directory`)
	g.steps(2)
	g.want(v1alpha1.PhaseDone, credit.Fail, 1)
}

func TestMissingInputHoldsAndResumes(t *testing.T) {
	g := newRig(t, newRun(t, credit.Postmerge, nil))
	missing := func() {
		g.end("stage", term("source", staged.ExitInput, "Error", `{"error":"no such commit"}`), corev1.ContainerStatus{Name: "cache"})
	}
	g.steps(2)
	missing()
	g.steps(3)
	g.want(v1alpha1.PhaseHeld, credit.Input, 1)
	for range 5 { // stays held past the infrastructure limit, with no new record
		_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
		g.now = g.now.Add(11 * time.Minute)
		g.steps(2)
		missing()
		g.steps(1)
		g.want(v1alpha1.PhaseHeld, credit.Input, 1)
	}
	_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
	g.now = g.now.Add(11 * time.Minute)
	g.toWitness()
	g.endWitness(3, "Error", "")
	g.steps(1)
	g.want(v1alpha1.PhaseDone, credit.Pass, 2)
}

// The process may die after any write. Whatever happens next, each Job is made once,
// the run ends the same way and there is one record.
func TestCrashAnywhere(t *testing.T) {
	t.Run("plain", func(t *testing.T) { crashAnywhere(t, nil, 2) })
	t.Run("compare", func(t *testing.T) { crashAnywhere(t, withCompare, 3) })
}

func crashAnywhere(t *testing.T, edit func(*v1alpha1.VerifyRunSpec), jobs int) {
	boom := errors.New("crash")
	drive := func(g *rig) {
		ended := map[string]bool{}
		for range 40 {
			_ = g.step()
			st := g.get().Status
			for _, j := range g.jobs() {
				if done, _ := finished(&j); done || ended[j.Name] {
					continue
				}
				switch {
				case strings.HasSuffix(j.Name, "-stage") && st.Phase == v1alpha1.PhaseStaging:
					g.endStage()
				case strings.HasSuffix(j.Name, "-witness") && st.Phase == v1alpha1.PhaseWitnessing:
					g.endWitness(3, "Error", "")
				case strings.HasSuffix(j.Name, "-compare") && st.Phase == v1alpha1.PhaseWitnessing:
					g.end("compare", term("seed", 0, "Completed", "{}"), term("witness", 0, "Completed", ""))
				}
				ended[j.Name] = true
			}
		}
	}
	writes := 0
	g := newRig(t, newRun(t, credit.Postmerge, edit))
	g.failNext = func(string, client.Object) error { writes++; return nil }
	drive(g)
	g.want(v1alpha1.PhaseDone, credit.Pass, 1)
	if writes < 8 {
		t.Fatalf("only %d writes", writes)
	}
	want := g.get().Status.RecordDigest
	for at := 1; at <= writes; at++ {
		t.Run(fmt.Sprintf("write %d of %d", at, writes), func(t *testing.T) {
			g := newRig(t, newRun(t, credit.Postmerge, edit))
			n := 0
			g.failNext = func(string, client.Object) error {
				if n++; n == at {
					return boom
				}
				return nil
			}
			drive(g)
			run := g.want(v1alpha1.PhaseDone, credit.Pass, 1)
			if run.Status.Try != 1 || len(g.created) != jobs || run.Status.RecordDigest != want {
				t.Errorf("try %d, created %v, record %s, want 1, %d Jobs, %s", run.Status.Try, g.created, run.Status.RecordDigest, jobs, want)
			}
			if len(g.jobs()) != 0 || len(g.secrets()) != 0 {
				t.Error("Jobs or Secrets left behind")
			}
		})
	}
}

func TestBadSpecNeverStartsAPod(t *testing.T) {
	run := newRun(t, credit.Postmerge, nil)
	run.Spec.Check.Run.Argv = []string{"true"} // no longer what the digest covers
	g := newRig(t, run)
	g.steps(3)
	g.want(v1alpha1.PhaseDone, credit.Spec, 1)
	if len(g.created) != 0 {
		t.Errorf("created %v", g.created)
	}
}

func TestConcurrencyCapAndDeletedRun(t *testing.T) {
	first, second := newRun(t, credit.Postmerge, nil), newRun(t, credit.Drift, nil)
	second.UID = "second"
	g := newRig(t, first, second)
	g.run.Name = first.Name
	g.steps(2)
	g.run.Name = second.Name
	g.steps(3)
	if len(g.created) != 1 {
		t.Fatalf("cap of 1 ignored: %v", g.created)
	}
	if err := g.c.Delete(context.Background(), g.getNamed(first.Name)); err != nil {
		t.Fatal(err)
	}
	g.run.Name = first.Name
	g.steps(1)
	if len(g.jobs()) != 0 {
		t.Error("Jobs of a deleted run were left behind")
	}
	g.run.Name = second.Name
	g.steps(2)
	if len(g.created) != 2 {
		t.Errorf("second run never started: %v", g.created)
	}
}

func (g *rig) getNamed(n string) *v1alpha1.VerifyRun {
	r := &v1alpha1.VerifyRun{}
	_ = g.c.Get(context.Background(), types.NamespacedName{Namespace: "checks", Name: n}, r)
	return r
}

func TestRenderedJobs(t *testing.T) {
	g := newRig(t, newRun(t, credit.Postmerge, nil))
	g.toWitness()
	for _, j := range g.jobs() {
		p := j.Spec.Template.Spec
		if *j.Spec.BackoffLimit != 0 || p.RestartPolicy != corev1.RestartPolicyNever || *p.AutomountServiceAccountToken {
			t.Errorf("%s could run twice or holds a token", j.Name)
		}
		names := p.InitContainers[0].Name + "," + p.Containers[0].Name
		secrets := 0
		for _, v := range p.Volumes {
			if v.Secret != nil || v.Projected != nil {
				secrets++
			}
		}
		if strings.HasSuffix(j.Name, "-stage") {
			if names != "source,cache" || secrets != 1 || len(p.InitContainers) != 1 || len(p.Containers) != 1 {
				t.Errorf("staging shape: %s, %d secrets", names, secrets)
			}
			for _, m := range p.Containers[0].VolumeMounts {
				if m.Name == "source-credential" {
					t.Error("cache mounts the credential")
				}
			}
			continue
		}
		if names != "seed,witness" || secrets != 0 || len(p.InitContainers) != 1 || len(p.Containers) != 1 {
			t.Errorf("witness shape: %s, %d secrets", names, secrets)
		}
		if p.DNSPolicy != corev1.DNSNone || p.DNSConfig.Nameservers[0] != "127.0.0.1" {
			t.Error("witness has DNS")
		}
		if got := p.Containers[0].Command; got[0] != "tools/check" || got[1] != "$$$$ $$(HOME)" {
			t.Errorf("argv would be expanded by the kubelet: %q", got)
		}
		if got := strings.Join(p.InitContainers[0].Command, " "); !strings.Contains(got, "--digest=sha256:staged") || !strings.Contains(got, "--probe=192.0.2.1:443") {
			t.Errorf("seed command: %s", got)
		}
	}
}

func withCompare(s *v1alpha1.VerifyRunSpec) {
	s.Check.Expect.Output = &v1alpha1.OutputMatch{CompareTo: &v1alpha1.CompareTo{Argv: []string{"tools/derive"}}}
}

func (g *rig) endCompare(exit int32, reason, msg string) {
	g.Helper()
	g.end("compare", term("seed", 0, "Completed", "{}"), term("witness", exit, reason, msg))
}

func TestCompareTo(t *testing.T) {
	for _, c := range []struct {
		name, reason, msg, derived string
		exit                       int32
		want                       credit.Outcome
	}{
		{"same", "Completed", "", "REFUSED\n", 0, credit.Pass},
		{"other", "Completed", "", "ok\n", 0, credit.Fail},
		{"same, from a go test that found none", "Completed", "none \"^TestB$\"\n", "REFUSED\n", 0, credit.Fail},
		{"derivation failed", "Error", "", "REFUSED\n", 1, credit.Fail},
		{"no such program", "StartError", "stat tools/derive: no such file or directory", "", 128, credit.Fail},
		{"too much output", "Completed", "", strings.Repeat("x", check.MaxOutput+1), 0, credit.Spec},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t, newRun(t, credit.Postmerge, withCompare))
			g.toWitness()
			g.endWitness(3, "Error", "")
			g.steps(1)
			g.want(v1alpha1.PhaseWitnessing, "", 0)
			if len(g.created) != 3 || !strings.HasSuffix(g.created[2], "-compare") {
				t.Fatalf("created %v", g.created)
			}
			g.logs.next = &c.derived
			g.endCompare(c.exit, c.reason, c.msg)
			g.steps(3)
			g.want(v1alpha1.PhaseDone, c.want, 1)
			p := g.records()[0].Predicate
			if p.CompareJob == nil || p.CompareJob.Name != g.created[2] || p.Pod.Name != g.created[1]+"-x" || p.ExitCode == nil || *p.ExitCode != 3 {
				t.Errorf("record is incomplete: %+v", p)
			}
			if len(g.jobs()) != 0 {
				t.Error("Jobs left behind")
			}
		})
	}
}

func TestCompareInfraIsNeverAnAnswer(t *testing.T) {
	g := newRig(t, newRun(t, credit.PostmergeBase, withCompare))
	g.toWitness()
	g.endWitness(3, "Error", "")
	g.steps(1)
	g.endCompare(0, "OOMKilled", "")
	g.steps(1)
	if st := g.want(v1alpha1.PhasePending, "", 0).Status; st.InfraFailures != 1 {
		t.Errorf("%d infra failures (%s)", st.InfraFailures, st.Reason)
	}
	_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
	g.now = g.now.Add(5 * time.Minute)
	g.toWitness()
	if st := g.get().Status; st.CompareJob != nil {
		t.Error("the next try still points at the last try's compare Job")
	}
}

func TestRenderedFixtures(t *testing.T) {
	run := newRun(t, credit.PostmergeBase, func(s *v1alpha1.VerifyRunSpec) {
		s.Check.Fixtures = []v1alpha1.Fixture{{Name: "bad.json", Ref: "git:x/bad.json"}}
	})
	g := newRig(t, run)
	g.toWitness()
	for _, j := range g.jobs() {
		p := j.Spec.Template.Spec
		if strings.HasSuffix(j.Name, "-stage") {
			if got := strings.Join(p.InitContainers[0].Command, " "); !strings.Contains(got, "--fixture=o/subject@"+head+"=bad.json:x/bad.json") {
				t.Errorf("the base run must read the delivery head's fixture: %s", got)
			}
			continue
		}
		mounted := false
		for _, m := range p.Containers[0].VolumeMounts {
			mounted = mounted || m.MountPath == "/fixtures" && m.ReadOnly && m.SubPath == "fixtures"
		}
		if !mounted {
			t.Error("the witness cannot read the fixtures, or can change them")
		}
	}
}

func TestSourceTokensLiveOnlyWhileFetching(t *testing.T) {
	run := newRun(t, credit.Postmerge, func(s *v1alpha1.VerifyRunSpec) {
		s.Check.Sources = append(s.Check.Sources, v1alpha1.CheckSource{Repo: "o/sibling", At: "pin:x", Path: "/src/sib"})
		s.Sources = append(s.Sources, v1alpha1.ResolvedSource{Repo: "o/sibling", Commit: base})
	})
	g := newRig(t, run)
	g.steps(2)
	if got := fmt.Sprint(g.mint.asked); got != "[o/subjectmap[contents:read] o/siblingmap[contents:read]]" {
		t.Errorf("minted %s", got)
	}
	all := g.secrets()
	if len(all) != 1 {
		t.Fatalf("%d Secrets", len(all))
	}
	s := all[0]
	if fmt.Sprint(s.StringData) != "map[sib:token-2 subject:token-1]" || s.Type != tokenSecretType || !*s.Immutable || s.OwnerReferences[0].UID != run.UID {
		t.Errorf("Secret: %+v", s)
	}
	stage := g.jobs()[0].Spec.Template.Spec
	if v := stage.Volumes[len(stage.Volumes)-1]; v.Secret == nil || v.Secret.SecretName != s.Name {
		t.Errorf("the staging Pod mounts %+v", v)
	}
	if !strings.Contains(strings.Join(stage.InitContainers[0].Command, " "), "--revoke-at=https://api.test") {
		t.Error("the source container does not end its tokens")
	}

	g.steps(1)
	if len(g.secrets()) != 1 {
		t.Fatal("the tokens went before they were used")
	}
	// The sources are fetched; the modules are still being downloaded.
	g.end("stage", term("source", 0, "Completed", "{}"), corev1.ContainerStatus{Name: "cache"}, func(j *batchv1.Job, _ *corev1.Pod) { j.Status.Conditions = nil })
	g.steps(1)
	if len(g.secrets()) != 0 || g.get().Status.Phase != v1alpha1.PhaseStaging {
		t.Error("the tokens outlive the fetch")
	}
}

// A crash left a token behind, and then the App lost its access.
func TestTokenOfAHeldRunIsDropped(t *testing.T) {
	g := newRig(t, newRun(t, credit.Postmerge, nil))
	g.failNext = func(_ string, o client.Object) error {
		if _, ok := o.(*corev1.Secret); ok {
			return errors.New("crash")
		}
		return nil
	}
	g.steps(1)
	if err := g.step(); err == nil || len(g.secrets()) != 1 {
		t.Fatalf("%d Secrets, %v", len(g.secrets()), err)
	}
	g.failNext, g.mint.err = nil, &token.Error{Status: 422}
	g.steps(2)
	g.want(v1alpha1.PhaseHeld, credit.Input, 1)
	if len(g.secrets()) != 0 {
		t.Error("the token was left behind")
	}
}

func TestNoWitnessWhileTheTokensAreThere(t *testing.T) {
	g := newRig(t, newRun(t, credit.Postmerge, nil))
	g.steps(2)
	g.endStage()
	g.failDelete = func(o client.Object) error {
		if _, ok := o.(*corev1.Secret); ok {
			return errors.New("not now")
		}
		return nil
	}
	if err := g.step(); err == nil || g.get().Status.Phase != v1alpha1.PhaseStaging {
		t.Errorf("went on to the check: %v", err)
	}
	g.failDelete = nil
	g.steps(1)
	if g.get().Status.Phase != v1alpha1.PhaseWitnessing || len(g.secrets()) != 0 {
		t.Error("did not recover")
	}
}

func TestTokenThatCannotBeMinted(t *testing.T) {
	g := newRig(t, newRun(t, credit.Postmerge, nil))
	g.mint.err = &token.Error{Status: 503, Message: "Server Error"}
	g.steps(1)
	for range 5 { // an outage is waited out; it uses up no try and starts nothing
		if err := g.step(); err == nil {
			t.Fatal("no error")
		}
	}
	if st := g.get().Status; st.InfraFailures != 0 || len(g.created) != 0 {
		t.Fatalf("%d failures, created %v", st.InfraFailures, g.created)
	}
	g.mint.err = fmt.Errorf("mint: %w", &token.Error{Status: 422, Message: "not accessible to the parent installation"})
	g.steps(1)
	if run := g.want(v1alpha1.PhaseHeld, credit.Input, 1); !strings.Contains(run.Status.Reason, "o/subject") {
		t.Errorf("reason %q", run.Status.Reason)
	}
	g.mint.err = nil
	g.now = g.now.Add(11 * time.Minute)
	g.toWitness()
	g.endWitness(3, "Error", "")
	g.steps(1)
	g.want(v1alpha1.PhaseDone, credit.Pass, 2)
}
