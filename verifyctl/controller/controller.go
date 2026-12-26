// Package controller runs VerifyRuns. All state is in the VerifyRun's status, the
// Jobs it names and the record store, so the process can stop at any point.
package controller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/medici-finance/assay/statusgen/gowatch"
	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
)

const (
	maxInfraFailures = 3
	// maxTries ends the wait for a missing input: about eight hours with the default
	// -input-retry. The poller makes a new run once per sweep, so the wait goes on, slower.
	maxTries    = 50
	poll        = 5 * time.Second
	logPatience = 10 * time.Minute
)

// Logs reads a finished container's log, up to limit bytes.
type Logs interface {
	Read(ctx context.Context, namespace, pod, container string, limit int64) ([]byte, error)
}

// ClusterLogs reads through the API server.
type ClusterLogs struct{ kubernetes.Interface }

// Read implements Logs.
func (l ClusterLogs) Read(ctx context.Context, ns, pod, container string, limit int64) ([]byte, error) {
	r, err := l.CoreV1().Pods(ns).GetLogs(pod, &corev1.PodLogOptions{Container: container, LimitBytes: &limit}).Stream(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(io.LimitReader(r, limit))
}

// Reconciler drives one VerifyRun at a time. Client must read live, not from a cache:
// acting on a stale status could create a Job that has already run and been deleted.
type Reconciler struct {
	Client client.Client
	Logs   Logs
	Store  record.Store
	Signer *record.Signer
	Config Config
	Now    func() time.Time
}

// SetupWithManager watches runs, and Jobs by their run label. Jobs of a run that was
// deleted while the controller was down are found the same way at startup.
func (r *Reconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).For(&v1alpha1.VerifyRun{}).
		Watches(&batchv1.Job{}, handler.EnqueueRequestsFromMapFunc(func(_ context.Context, o client.Object) []reconcile.Request {
			name := o.GetLabels()[labelRun]
			if name == "" {
				return nil
			}
			return []reconcile.Request{{NamespacedName: types.NamespacedName{Namespace: o.GetNamespace(), Name: name}}}
		})).Complete(r)
}

// Reconcile moves a run forward by at most one step.
func (r *Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	if req.Namespace != r.Config.Namespace {
		return ctrl.Result{}, nil
	}
	run := &v1alpha1.VerifyRun{}
	if err := r.Client.Get(ctx, req.NamespacedName, run); apierrors.IsNotFound(err) {
		return ctrl.Result{}, r.sweep(ctx, req.Name)
	} else if err != nil {
		return ctrl.Result{}, err
	}
	switch run.Status.Phase {
	case v1alpha1.PhaseStaging:
		return r.stage(ctx, run)
	case v1alpha1.PhaseWitnessing:
		return r.witness(ctx, run)
	case "":
		if err := check.Validate(run.Name, run.Spec); err != nil {
			return ctrl.Result{}, r.conclude(ctx, run, verdict{credit.Spec, err.Error()}, nil)
		}
	}
	return r.next(ctx, run)
}

// next handles a run with nothing in flight: it cleans up, then starts the next try
// if one is due and there is room for it.
func (r *Reconciler) next(ctx context.Context, run *v1alpha1.VerifyRun) (ctrl.Result, error) {
	if err := errors.Join(r.sweep(ctx, run.Name), r.dropTokens(ctx, run)); err != nil {
		return ctrl.Result{}, err
	}
	st := &run.Status
	final := st.Phase == v1alpha1.PhaseDone || st.Phase == v1alpha1.PhaseHeld && st.NotBefore == nil
	if final {
		return ctrl.Result{}, nil
	}
	if st.NotBefore != nil {
		if wait := st.NotBefore.Sub(r.Now()); wait > 0 {
			return ctrl.Result{RequeueAfter: wait}, nil
		}
	}
	runs := &v1alpha1.VerifyRunList{}
	if err := r.Client.List(ctx, runs, client.InNamespace(run.Namespace)); err != nil {
		return ctrl.Result{}, err
	}
	busy := 0
	for i := range runs.Items {
		o := &runs.Items[i]
		if o.Status.Phase == v1alpha1.PhaseStaging || o.Status.Phase == v1alpha1.PhaseWitnessing || r.goesBefore(o, run) {
			busy++
		}
	}
	if busy >= r.Config.MaxActive {
		return ctrl.Result{RequeueAfter: poll}, nil
	}
	st.Phase, st.Try, st.NotBefore = v1alpha1.PhaseStaging, st.Try+1, nil
	st.StageJob, st.WitnessJob, st.CompareJob, st.StagedDigest, st.ExitCode = nil, nil, nil, "", nil
	return ctrl.Result{RequeueAfter: time.Millisecond}, r.Client.Status().Update(ctx, run)
}

// goesBefore reports whether o is ready to start and more urgent than run, so that a
// free place is left to it. A held run never goes before another.
func (r *Reconciler) goesBefore(o, run *v1alpha1.VerifyRun) bool {
	st := o.Status
	if o.Name == run.Name || st.Phase != "" && st.Phase != v1alpha1.PhasePending || st.NotBefore != nil && st.NotBefore.After(r.Now()) {
		return false
	}
	return cmp.Or(cmp.Compare(o.Spec.Purpose.Rank(), run.Spec.Purpose.Rank()),
		o.CreationTimestamp.Compare(run.CreationTimestamp.Time), cmp.Compare(o.Name, run.Name)) < 0
}

func (r *Reconciler) stage(ctx context.Context, run *v1alpha1.VerifyRun) (ctrl.Result, error) {
	if run.Status.StageJob == nil {
		if v := r.Config.allowed(run.Spec.Check.Sources); v.outcome != "" {
			return ctrl.Result{}, r.fail(ctx, run, v, nil)
		}
		if v, err := r.volume(ctx, run); err != nil {
			return ctrl.Result{}, err
		} else if v.outcome != "" {
			return ctrl.Result{}, r.fail(ctx, run, v, nil)
		}
		if v, err := r.giveTokens(ctx, run); err != nil {
			return ctrl.Result{}, err
		} else if v.outcome != "" {
			return ctrl.Result{}, r.fail(ctx, run, v, nil)
		}
	}
	failure, pod, wait, err := r.job(ctx, run, &run.Status.StageJob, r.Config.stageJob(run))
	if err == nil && run.Status.StageJob != nil && (!wait || pod != nil && terminated(pod.Status.InitContainerStatuses, "source") != nil) {
		// The sources are there, or never will be. The check does not start before this worked.
		err = r.dropTokens(ctx, run)
	}
	if err != nil || wait {
		return ctrl.Result{RequeueAfter: poll}, err
	}
	if v := missingImage(pod); v.outcome != "" {
		return ctrl.Result{}, r.fail(ctx, run, v, pod)
	}
	digest, v := stageResult(failure, pod)
	if v.outcome != "" {
		return ctrl.Result{}, r.fail(ctx, run, v, pod)
	}
	run.Status.StagedDigest, run.Status.Phase = digest, v1alpha1.PhaseWitnessing
	r.condition(run, "Staged", metav1.ConditionTrue, "Staged", digest)
	return ctrl.Result{RequeueAfter: time.Millisecond}, r.Client.Status().Update(ctx, run)
}

// volume makes the try's volume claim. One that is there already is ours from before a
// crash, or it is from another run and what is in it cannot be trusted. The next try uses
// another name.
func (r *Reconciler) volume(ctx context.Context, run *v1alpha1.VerifyRun) (verdict, error) {
	want := r.Config.pvc(run)
	if err := r.Client.Create(ctx, want); !apierrors.IsAlreadyExists(err) {
		return verdict{}, err
	}
	have := &corev1.PersistentVolumeClaim{}
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(want), have); err != nil {
		return verdict{}, err
	}
	if have.Labels[labelRunUID] != string(run.UID) || have.DeletionTimestamp != nil {
		return infra("the volume claim %s is not one that this run can use", have.Name), nil
	}
	return verdict{}, nil
}

// giveTokens stores fresh source tokens for a staging Job that does not exist yet. A
// Secret from before a crash is replaced: what is in it may be about to expire, and the
// controller has no right to look.
func (r *Reconciler) giveTokens(ctx context.Context, run *v1alpha1.VerifyRun) (verdict, error) {
	if r.Config.Tokens == nil {
		return verdict{}, nil
	}
	err := r.Client.Get(ctx, client.ObjectKeyFromObject(r.Config.stageJob(run)), &batchv1.Job{})
	if !apierrors.IsNotFound(err) {
		return verdict{}, err
	}
	tokens := map[string]string{}
	for _, s := range run.Spec.Check.Sources {
		t, err := r.Config.Tokens.Mint(ctx, s.Repo, token.ReadSource)
		if e, ok := errors.AsType[*token.Error](err); ok && e.Status == http.StatusUnprocessableEntity {
			// GitHub's answer when the installation does not cover the repository.
			return verdict{credit.Input, "no read access to " + s.Repo + ": " + e.Message}, nil
		} else if err != nil {
			return verdict{}, err
		}
		tokens[path.Base(s.Path)] = t.Value
	}
	if err := r.dropTokens(ctx, run); err != nil {
		return verdict{}, err
	}
	return verdict{}, r.Client.Create(ctx, r.Config.tokenSecret(run, tokens))
}

// dropTokens deletes the try's Secret. The source container has already ended the tokens.
func (r *Reconciler) dropTokens(ctx context.Context, run *v1alpha1.VerifyRun) error {
	if r.Config.Tokens == nil {
		return nil
	}
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: run.Namespace, Name: tokenName(run)}}
	return client.IgnoreNotFound(r.Client.Delete(ctx, s))
}

func (r *Reconciler) witness(ctx context.Context, run *v1alpha1.VerifyRun) (ctrl.Result, error) {
	c := run.Spec.Check
	w, wait, err := r.command(ctx, run, &run.Status.WitnessJob, r.Config.witnessJob(run), c.Run.Argv)
	if err != nil || wait {
		return ctrl.Result{RequeueAfter: poll}, err
	}
	run.Status.ExitCode = w.exit
	switch {
	case w.v.outcome == credit.Fail || w.v.outcome == credit.Spec:
		return ctrl.Result{}, r.conclude(ctx, run, w.v, w.pod)
	case w.v.outcome != "":
		return ctrl.Result{}, r.fail(ctx, run, w.v, w.pod)
	}
	var derived *check.Derived
	hollow := w.hollow
	reason := ""
	if o := c.Expect.Output; o != nil && o.CompareTo != nil {
		d, wait, err := r.command(ctx, run, &run.Status.CompareJob, r.Config.compareJob(run), o.CompareTo.Argv)
		if err != nil || wait {
			return ctrl.Result{RequeueAfter: poll}, err
		}
		switch {
		case d.v.outcome == credit.Fail || d.v.outcome == credit.Spec:
			return ctrl.Result{}, r.conclude(ctx, run, verdict{d.v.outcome, "compare_to: " + d.v.reason}, w.pod)
		case d.v.outcome != "":
			return ctrl.Result{}, r.fail(ctx, run, verdict{d.v.outcome, "compare_to: " + d.v.reason}, d.pod)
		}
		hollow = hollow || d.hollow
		derived = &check.Derived{Exit: *d.exit, Output: d.out}
		if *d.exit != 0 {
			reason = fmt.Sprintf("the compare_to command exited %d, so there is no expected value", *d.exit)
		}
	}
	ok, matches := check.Evaluate(c.Expect, *w.exit, w.out, derived)
	o := judge(run.Spec, ok)
	if o == credit.Pass && hollow {
		o, reason = credit.Fail, "a go test ran no test"
	}
	return ctrl.Result{}, r.concludeWith(ctx, run, verdict{o, reason}, w.pod, matches, record.NewOutput(w.out))
}

// ran is one finished command. exit and out are set only when v is empty: a Fail there
// means the commit has no such program, and a Spec that it printed too much.
type ran struct {
	pod    *corev1.Pod
	exit   *int32
	out    []byte
	hollow bool // as gowatch noticed it in the runner image
	v      verdict
}

// command drives one witness Job to its end and reads what the command left behind.
func (r *Reconciler) command(ctx context.Context, run *v1alpha1.VerifyRun, ref **v1alpha1.JobRef, want *batchv1.Job, argv []string) (ran, bool, error) {
	failure, pod, wait, err := r.job(ctx, run, ref, want)
	if err != nil || wait {
		return ran{}, wait, err
	}
	w := ran{pod: pod}
	if w.v = missingImage(pod); w.v.outcome != "" {
		return w, false, nil
	}
	t, notRunnable, v := witnessResult(run.Spec.Check.Run.Timeout.Duration, argv, failure, pod, r.Now())
	if w.v = v; v.outcome != "" {
		return w, false, nil
	}
	w.exit, w.hollow = &t.ExitCode, gowatch.Hollow([]byte(t.Message))
	if notRunnable {
		w.v = verdict{credit.Fail, "the commit has no " + argv[0]}
		return w, false, nil
	}
	out, err := r.Logs.Read(ctx, pod.Namespace, pod.Name, "witness", check.MaxOutput+1)
	switch {
	case err != nil && r.Now().Sub(t.FinishedAt.Time) < logPatience:
		return w, false, fmt.Errorf("read witness log: %w", err)
	case err != nil:
		w.v = infra("the witness log cannot be read: %v", err)
	case len(out) > check.MaxOutput:
		w.v = verdict{credit.Spec, "the check printed more than the output limit"}
	}
	w.out = out
	return w, false, nil
}

// job creates the wanted Job once and reports on it. The UID is saved as soon as the
// Job exists: a Job with a saved UID that is gone was lost, and is never made again
// under the same name.
func (r *Reconciler) job(ctx context.Context, run *v1alpha1.VerifyRun, ref **v1alpha1.JobRef, want *batchv1.Job) (failure string, pod *corev1.Pod, wait bool, err error) {
	have := &batchv1.Job{}
	if *ref == nil {
		err = r.Client.Create(ctx, want)
		if err != nil && !apierrors.IsAlreadyExists(err) {
			return "", nil, false, err
		}
		if err = r.Client.Get(ctx, client.ObjectKeyFromObject(want), have); err != nil {
			return "", nil, false, err
		}
		if have.Labels[labelRunUID] != string(run.UID) {
			// Left over from a deleted run of the same name.
			return "", nil, true, r.sweep(ctx, run.Name)
		}
		*ref = &v1alpha1.JobRef{Name: have.Name, UID: string(have.UID)}
		log.FromContext(ctx).Info("job started", "job", have.Name, "uid", have.UID)
		return "", nil, true, r.Client.Status().Update(ctx, run)
	}
	err = r.Client.Get(ctx, client.ObjectKeyFromObject(want), have)
	if apierrors.IsNotFound(err) || err == nil && string(have.UID) != (*ref).UID {
		return "JobLost", nil, false, nil
	} else if err != nil {
		return "", nil, false, err
	}
	pods := &corev1.PodList{}
	if err = r.Client.List(ctx, pods, client.InNamespace(run.Namespace), client.MatchingLabels{batchv1.ControllerUidLabel: (*ref).UID}); err != nil {
		return "", nil, false, err
	}
	if len(pods.Items) == 1 {
		pod = &pods.Items[0]
	}
	done, failure := finished(have)
	return failure, pod, !done && missingImage(pod).outcome == "" && !overtime(run.Spec.Check.Run.Timeout.Duration, pod, r.Now()), nil
}

// fail retries INFRA, and a command that died, with backoff, and holds INPUT until the input
// appears or the tries are used up. Only the last INFRA, and the first INPUT, become records.
func (r *Reconciler) fail(ctx context.Context, run *v1alpha1.VerifyRun, v verdict, pod *corev1.Pod) error {
	v.reason = tidy(v.reason)
	if v.outcome == credit.Infra || v.outcome == died {
		run.Status.InfraFailures++
		if n := run.Status.InfraFailures; n < maxInfraFailures {
			run.Status.Phase, run.Status.Reason = v1alpha1.PhasePending, v.reason
			run.Status.NotBefore = &metav1.Time{Time: r.Now().Add(r.Config.Backoff << (n - 1))}
			r.condition(run, "Complete", metav1.ConditionFalse, "Retrying", v.reason)
			return r.Client.Status().Update(ctx, run)
		}
		v.outcome = afterRetries(run.Spec, v.outcome)
	}
	return r.conclude(ctx, run, v, pod)
}

func (r *Reconciler) conclude(ctx context.Context, run *v1alpha1.VerifyRun, v verdict, pod *corev1.Pod) error {
	return r.concludeWith(ctx, run, v, pod, nil, nil)
}

// concludeWith writes the record, then the status that names it. A crash in between
// repeats both with identical bytes. Jobs are deleted only after the status is saved.
func (r *Reconciler) concludeWith(ctx context.Context, run *v1alpha1.VerifyRun, v verdict, pod *corev1.Pod, matches []check.Match, out *record.Output) error {
	st := &run.Status
	v.reason = tidy(v.reason)
	v, err := r.compare(ctx, run, v)
	if err != nil {
		return err
	}
	if v.outcome != credit.Input || st.Outcome != credit.Input {
		data, digest, err := r.Signer.Seal(statement(run, v, pod, matches, out))
		if err != nil {
			return err
		}
		if err := r.Store.Put(ctx, digest, data); err != nil {
			return fmt.Errorf("store record: %w", err)
		}
		st.RecordDigest = digest
	}
	st.Outcome, st.Reason, st.Phase, st.NotBefore = v.outcome, v.reason, v1alpha1.PhaseDone, nil
	status := metav1.ConditionTrue
	switch v.outcome {
	case credit.Infra:
		st.Phase, status = v1alpha1.PhaseHeld, metav1.ConditionFalse
	case credit.Input:
		st.Phase, status = v1alpha1.PhaseHeld, metav1.ConditionFalse
		if st.Try < maxTries {
			st.NotBefore = &metav1.Time{Time: r.Now().Add(r.Config.InputRetry)}
		}
	}
	r.condition(run, "Complete", status, string(v.outcome), v.reason)
	if st.Phase == v1alpha1.PhaseHeld && st.NotBefore == nil {
		r.condition(run, v1alpha1.ConditionHeld, metav1.ConditionTrue, string(v.outcome), v.reason)
	}
	log.FromContext(ctx).Info("run concluded", "outcome", v.outcome, "record", st.RecordDigest)
	return r.Client.Status().Update(ctx, run)
}

// compare turns an answer that contradicts another run at identical inputs into
// UNSTABLE: with two different answers, neither is the check's answer.
func (r *Reconciler) compare(ctx context.Context, run *v1alpha1.VerifyRun, v verdict) (verdict, error) {
	if !v.outcome.Completed() {
		return v, nil
	}
	runs := &v1alpha1.VerifyRunList{}
	if err := r.Client.List(ctx, runs, client.InNamespace(run.Namespace)); err != nil {
		return v, err
	}
	differ := false
	said := []string{fmt.Sprintf("%s attempt %d %s", run.Spec.Purpose, run.Spec.Attempt, v.outcome)}
	for _, o := range runs.Items {
		if o.Name == run.Name || !o.Status.Outcome.Completed() || o.Status.Outcome == "" || !run.Spec.SameInputs(o.Spec) {
			continue
		}
		differ = differ || o.Status.Outcome == credit.Unstable || (o.Status.Outcome == credit.Fail) != (v.outcome == credit.Fail)
		said = append(said, fmt.Sprintf("%s attempt %d %s", o.Spec.Purpose, o.Spec.Attempt, o.Status.Outcome))
	}
	if !differ {
		return v, nil
	}
	slices.Sort(said)
	return verdict{credit.Unstable, "runs at identical inputs disagree: " + strings.Join(said, ", ")}, nil
}

func (r *Reconciler) condition(run *v1alpha1.VerifyRun, kind string, s metav1.ConditionStatus, reason, msg string) {
	meta.SetStatusCondition(&run.Status.Conditions, metav1.Condition{Type: kind, Status: s, Reason: reason, Message: msg,
		ObservedGeneration: run.Generation, LastTransitionTime: metav1.Time{Time: r.Now()}})
}

func statement(run *v1alpha1.VerifyRun, v verdict, pod *corev1.Pod, matches []check.Match, out *record.Output) record.Statement {
	s, st := run.Spec, run.Status
	res := record.Result{
		CheckID: s.Check.ID, SpecDigest: s.SpecDigest, Lane: s.Check.Lane, Image: s.Image, Purpose: s.Purpose,
		DeliveryBase: s.Delivery.Base, DeliveryHead: s.Delivery.Head, Discriminates: s.Check.Discriminates, GuardReason: s.Check.GuardReason,
		Outcome: v.outcome, Reason: v.reason, ExitCode: st.ExitCode, Matches: matches, Output: out, StagedDigest: st.StagedDigest,
		Run: record.Object{Name: run.Name, UID: string(run.UID)}, Attempt: s.Attempt, Try: st.Try,
		StageJob: (*record.Object)(st.StageJob), WitnessJob: (*record.Object)(st.WitnessJob), CompareJob: (*record.Object)(st.CompareJob),
	}
	if pod != nil {
		res.Pod, res.Node = &record.Object{Name: pod.Name, UID: string(pod.UID)}, pod.Spec.NodeName
		res.EgressProbe = message(terminated(pod.Status.InitContainerStatuses, "seed")).Egress
		if t := terminated(pod.Status.ContainerStatuses, "witness"); t != nil {
			res.StartedAt, res.FinishedAt = t.StartedAt.UTC().Format(time.RFC3339), t.FinishedAt.UTC().Format(time.RFC3339)
		}
	}
	var commits []record.Subject
	for i, src := range s.Sources {
		if i == 0 {
			res.SubjectCommit = src.Commit
		}
		commits = append(commits, record.Subject{Name: "git:" + src.Repo, Digest: map[string]string{"gitCommit": src.Commit}})
	}
	return record.New(res, commits)
}

// sweep deletes every Job and volume claim that carries the run's label.
func (r *Reconciler) sweep(ctx context.Context, name string) error {
	sel := []client.ListOption{client.InNamespace(r.Config.Namespace), client.MatchingLabels{labelRun: name}}
	jobs, claims := &batchv1.JobList{}, &corev1.PersistentVolumeClaimList{}
	if err := r.Client.List(ctx, jobs, sel...); err != nil {
		return err
	}
	if err := r.Client.List(ctx, claims, sel...); err != nil {
		return err
	}
	var objs []client.Object
	for i := range jobs.Items {
		objs = append(objs, &jobs.Items[i])
	}
	for i := range claims.Items {
		objs = append(objs, &claims.Items[i])
	}
	for _, o := range objs {
		if o.GetDeletionTimestamp() != nil {
			continue
		}
		if err := r.Client.Delete(ctx, o, client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}
