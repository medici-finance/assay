package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
)

// finish runs one named run to its end with the given exit code; 3 is a PASS.
func (g *rig) finish(name string, exit int32) *v1alpha1.VerifyRun {
	g.Helper()
	g.run.Name = name
	g.toWitness()
	g.endWitness(exit, "Error", "")
	g.steps(2)
	_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
	return g.get()
}

func TestDisagreementIsUnstable(t *testing.T) {
	attempt := func(p credit.Purpose, n int32, edit func(*v1alpha1.VerifyRunSpec)) *v1alpha1.VerifyRun {
		r := newRun(t, p, func(s *v1alpha1.VerifyRunSpec) {
			s.Attempt = n
			if edit != nil {
				edit(s)
			}
		})
		r.CreationTimestamp = metav1.Unix(int64(n), 0)
		r.UID = types.UID(fmt.Sprintf("%s-%d", p, n))
		return r
	}
	otherImage := func(s *v1alpha1.VerifyRunSpec) { s.Image = strings.ReplaceAll(s.Image, "1111", "2222") }
	otherCommit := func(s *v1alpha1.VerifyRunSpec) { s.Sources[0].Commit = sha("c") }
	const pass, fail = 3, 1
	for _, c := range []struct {
		name          string
		first, second *v1alpha1.VerifyRun
		exits         [2]int32
		want          credit.Outcome
	}{
		{"FAIL then PASS", attempt(credit.Drift, 0, nil), attempt(credit.Drift, 1, nil), [2]int32{fail, pass}, credit.Unstable},
		{"PASS then FAIL", attempt(credit.Drift, 0, nil), attempt(credit.Drift, 1, nil), [2]int32{pass, fail}, credit.Unstable},
		{"across purposes", attempt(credit.Postmerge, 0, nil), attempt(credit.Drift, 0, nil), [2]int32{pass, fail}, credit.Unstable},
		{"at the base", attempt(credit.PostmergeBase, 0, nil), attempt(credit.PostmergeBase, 1, nil), [2]int32{fail, pass}, credit.Unstable},
		{"two FAIL", attempt(credit.Drift, 0, nil), attempt(credit.Drift, 1, nil), [2]int32{fail, fail}, credit.Fail},
		{"two PASS", attempt(credit.Drift, 0, nil), attempt(credit.Drift, 1, nil), [2]int32{pass, pass}, credit.Pass},
		{"another image", attempt(credit.Drift, 0, nil), attempt(credit.Drift, 1, otherImage), [2]int32{fail, pass}, credit.Pass},
		{"another commit", attempt(credit.Drift, 0, nil), attempt(credit.Drift, 1, otherCommit), [2]int32{fail, pass}, credit.Pass},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t, c.first, c.second)
			g.finish(c.first.Name, c.exits[0])
			got := g.finish(c.second.Name, c.exits[1])
			if got.Status.Outcome != c.want || got.Status.Phase != v1alpha1.PhaseDone {
				t.Fatalf("%s (%s), want %s", got.Status.Outcome, got.Status.Reason, c.want)
			}
			n := 0
			for _, r := range g.records() {
				if r.Predicate.Outcome == credit.Unstable {
					n++
					if !strings.Contains(r.Predicate.Reason, "FAIL") || r.Predicate.ExitCode == nil {
						t.Errorf("the record does not say what disagreed: %+v", r.Predicate)
					}
				}
			}
			if (n == 1) != (c.want == credit.Unstable) {
				t.Errorf("%d UNSTABLE records", n)
			}
		})
	}
	t.Run("infra beside an answer", func(t *testing.T) {
		first, second := attempt(credit.Drift, 0, nil), attempt(credit.Drift, 1, nil)
		first.Status.Phase, first.Status.Outcome = v1alpha1.PhaseHeld, credit.Infra
		g := newRig(t, first, second)
		if got := g.finish(second.Name, fail).Status.Outcome; got != credit.Fail {
			t.Errorf("%s", got)
		}
	})
	t.Run("after an unstable one", func(t *testing.T) {
		first, second := attempt(credit.Drift, 0, nil), attempt(credit.Drift, 1, nil)
		first.Status.Phase, first.Status.Outcome = v1alpha1.PhaseDone, credit.Unstable
		g := newRig(t, first, second)
		if got := g.finish(second.Name, pass).Status.Outcome; got != credit.Unstable {
			t.Errorf("%s", got)
		}
	})
}

func TestUrgentRunsStartFirst(t *testing.T) {
	backfill, drift, post := newRun(t, credit.BackfillMain, nil), newRun(t, credit.Drift, nil), newRun(t, credit.Postmerge, nil)
	backfill.UID, drift.UID, post.UID = "b", "d", "p"
	backfill.CreationTimestamp = metav1.Unix(1, 0)
	drift.CreationTimestamp, post.CreationTimestamp = metav1.Unix(2, 0), metav1.Unix(3, 0)
	g := newRig(t, backfill, drift, post)
	started := func(name string) bool {
		g.run.Name = name
		g.steps(1)
		return g.get().Status.Phase == v1alpha1.PhaseStaging
	}
	if started(backfill.Name) || started(drift.Name) || !started(post.Name) {
		t.Fatal("a less urgent run took the only place")
	}
	// A run that waits for its next try does not hold up the others.
	p := g.getNamed(post.Name)
	p.Status.Phase, p.Status.NotBefore = v1alpha1.PhasePending, &metav1.Time{Time: g.now.Add(time.Hour)}
	if err := g.c.Status().Update(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if started(backfill.Name) || !started(drift.Name) {
		t.Fatal("drift does not go before backfill")
	}
}

func TestHeldConditionMarksLostRuns(t *testing.T) {
	g := newRig(t, newRun(t, credit.Postmerge, nil))
	for range maxInfraFailures {
		g.toWitness()
		g.endWitness(137, "OOMKilled", "")
		g.steps(1)
		_ = g.c.DeleteAllOf(context.Background(), &corev1.Pod{}, client.InNamespace("checks"))
		g.now = g.now.Add(5 * time.Minute)
	}
	held := meta.FindStatusCondition(g.get().Status.Conditions, v1alpha1.ConditionHeld)
	if held == nil || held.Status != metav1.ConditionTrue || !held.LastTransitionTime.Time.Equal(g.now.Add(-5*time.Minute)) {
		t.Errorf("%+v", held)
	}
}
