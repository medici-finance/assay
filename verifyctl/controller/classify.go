package controller

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/staged"
)

func sortedKeys(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }

// finished reports whether a Job has ended and, if it failed, the cluster's reason.
func finished(job *batchv1.Job) (done bool, failure string) {
	for _, c := range job.Status.Conditions {
		if c.Status == corev1.ConditionTrue && (c.Type == batchv1.JobComplete || c.Type == batchv1.JobFailed) {
			if c.Type == batchv1.JobFailed {
				failure = c.Reason
			}
			return true, failure
		}
	}
	return false, ""
}

func terminated(list []corev1.ContainerStatus, name string) *corev1.ContainerStateTerminated {
	for i := range list {
		if list[i].Name == name {
			return list[i].State.Terminated
		}
	}
	return nil
}

func message(t *corev1.ContainerStateTerminated) (m staged.Message) {
	if t != nil && json.Unmarshal([]byte(t.Message), &m) != nil {
		m = staged.Message{Error: t.Message}
	}
	return m
}

// verdict is what one finished or stuck Job amounts to. An empty outcome means the
// part in question succeeded.
type verdict struct {
	outcome credit.Outcome
	reason  string
}

func infra(format string, a ...any) verdict {
	return verdict{credit.Infra, fmt.Sprintf(format, a...)}
}

// died is the outcome of a command that was killed or ran out of time when nothing in the
// cluster explains it. It is retried like Infra and never recorded: see afterRetries.
const died credit.Outcome = "DIED"

// afterRetries is the outcome that remains when the last try gave no answer. A command that
// died counts against its check. At the base a FAIL would count for the check, so there it
// is Infra, which gives no credit.
func afterRetries(s v1alpha1.VerifyRunSpec, o credit.Outcome) credit.Outcome {
	switch {
	case o != died:
		return o
	case wantsFail(s):
		return credit.Infra
	}
	return credit.Fail
}

// allowed returns why the check may not read one of its sources.
func (c Config) allowed(sources []v1alpha1.CheckSource) verdict {
	for _, s := range sources {
		if !slices.ContainsFunc(c.Repos, func(r string) bool { return strings.EqualFold(r, s.Repo) }) {
			return verdict{credit.Input, s.Repo + " is not a repository this controller may read: see -poll-repos and -source-repos"}
		}
	}
	return verdict{}
}

const maxReason = 2048

// tidy makes a reason fit to be stored. Much of its text comes from programs and from the
// cluster, so it gets the same treatment as a check's output.
func tidy(reason string) string {
	reason = record.Scrub(reason)
	if len(reason) > maxReason {
		reason = strings.ToValidUTF8(reason[:maxReason], "") + " [cut]"
	}
	return reason
}

// podTrouble catches what the cluster did to the Pod, whatever its containers say.
func podTrouble(failure string, pod *corev1.Pod) verdict {
	if failure == batchv1.JobReasonDeadlineExceeded {
		return infra("the Job passed its deadline")
	}
	if pod == nil {
		return infra("the Job's Pod is gone (%s)", failure)
	}
	if pod.DeletionTimestamp != nil {
		return infra("the Job's Pod was deleted")
	}
	if pod.Status.Reason != "" { // Evicted, NodeLost, Preempting, ...
		return infra("Pod %s: %s", pod.Status.Reason, pod.Status.Message)
	}
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.DisruptionTarget && c.Status == corev1.ConditionTrue {
			return infra("Pod disrupted: %s", c.Reason)
		}
	}
	return verdict{}
}

// missingImage reports a Pod that waits for an image digest that does not exist. Any
// other pull problem is left to the Job's deadline.
func missingImage(pod *corev1.Pod) verdict {
	if pod == nil {
		return verdict{}
	}
	for _, c := range append(slices.Clone(pod.Status.InitContainerStatuses), pod.Status.ContainerStatuses...) {
		if w := c.State.Waiting; w != nil && (w.Reason == "ErrImagePull" || w.Reason == "ImagePullBackOff") &&
			(strings.Contains(w.Message, "not found") || strings.Contains(w.Message, "manifest unknown")) {
			return verdict{credit.Input, "the image digest does not exist: " + c.Image}
		}
	}
	return verdict{}
}

// stageResult reads a finished staging Job.
func stageResult(failure string, pod *corev1.Pod) (digest string, v verdict) {
	if v = podTrouble(failure, pod); v.outcome != "" {
		return "", v
	}
	src, cache := terminated(pod.Status.InitContainerStatuses, "source"), terminated(pod.Status.ContainerStatuses, "cache")
	switch {
	case src == nil:
		return "", infra("source did not finish")
	case src.ExitCode == staged.ExitInput:
		return "", verdict{credit.Input, message(src).Error}
	case src.ExitCode != 0:
		return "", infra("source exited %d (%s): %s", src.ExitCode, src.Reason, message(src).Error)
	case cache == nil:
		return "", infra("cache did not finish")
	case cache.ExitCode != 0:
		return "", infra("cache exited %d (%s): %s", cache.ExitCode, cache.Reason, message(cache).Error)
	case message(cache).Digest == "":
		return "", infra("cache reported no digest")
	}
	return message(cache).Digest, verdict{}
}

// overtime reports whether the check is still running past its timeout. Waiting for the
// Job's deadline would lose the proof: the cluster then deletes the Pod, and a check that
// hung looks like one that never started. The minute allows for a node's clock.
func overtime(timeout time.Duration, pod *corev1.Pod, now time.Time) bool {
	return pod != nil && slices.ContainsFunc(pod.Status.ContainerStatuses, func(c corev1.ContainerStatus) bool {
		return c.Name == "witness" && c.State.Running != nil && now.Sub(c.State.Running.StartedAt.Time) > timeout+time.Minute
	})
}

// witnessResult reads the check's own exit code from the kubelet's container status.
// It returns a verdict only when the check did not run to completion in a healthy pod.
// notRunnable is set when the tree under test has no such program: a real answer,
// though the command never started.
func witnessResult(timeout time.Duration, argv []string, failure string, pod *corev1.Pod, now time.Time) (t *corev1.ContainerStateTerminated, notRunnable bool, v verdict) {
	if v = podTrouble(failure, pod); v.outcome != "" {
		return nil, false, v
	}
	if seed := terminated(pod.Status.InitContainerStatuses, "seed"); seed == nil || seed.ExitCode != 0 {
		return nil, false, infra("seed failed: %s", message(seed).Error)
	}
	t = terminated(pod.Status.ContainerStatuses, "witness")
	switch {
	case overtime(timeout, pod, now):
		return nil, false, verdict{died, "the check ran past its timeout"}
	case t == nil:
		return nil, false, infra("the witness has no exit code")
	case t.Reason == "OOMKilled":
		return t, false, infra("the witness ran out of memory")
	case t.Reason == "StartError" || t.Reason == "ContainerCannotRun":
		// Only a program that belongs to the source tree can be the change's fault.
		if p := argv[0]; strings.Contains(p, "/") && !strings.HasPrefix(p, "/") && strings.Contains(t.Message, "no such file") {
			return t, true, verdict{}
		}
		return t, false, infra("the witness could not start: %s", t.Message)
	case t.Reason == "ContainerStatusUnknown" || t.Reason == "Unknown":
		// The kubelet or the container runtime lost the container and made the exit code up.
		return t, false, infra("the node lost the witness: %s", t.Message)
	case t.ExitCode == 137:
		return t, false, verdict{died, "the witness was killed, and the cluster gives no cause"}
	case t.FinishedAt.Sub(t.StartedAt.Time) > timeout+time.Second:
		return t, false, verdict{died, "the check ran past its timeout"}
	}
	return t, false, verdict{}
}

// wantsFail reports whether a FAIL of this run counts for the check.
func wantsFail(s v1alpha1.VerifyRunSpec) bool {
	return s.Check.Discriminates == "base" && (s.Purpose.AtBase() || s.Purpose == credit.Author)
}

// judge turns a completed run into its outcome.
func judge(s v1alpha1.VerifyRunSpec, assertions bool) credit.Outcome {
	switch {
	case !assertions:
		return credit.Fail
	case wantsFail(s):
		return credit.NonDiscriminating
	}
	return credit.Pass
}
