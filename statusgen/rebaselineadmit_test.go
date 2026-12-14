package main

import (
	"strings"
	"testing"
)

// regression: #8881
func TestRebaselineCrossRepoAdmit(t *testing.T) {
	const (
		vt   = "Verification-Table: delivery=1111111111111111111111111111111111111111 base=2222222222222222222222222222222222222222 original=2222222222222222222222222222222222222222"
		rb   = "Re-Baseline: commit=3333333333333333333333333333333333333333 approval=https://github.com/example-org/tracking/issues/4#issuecomment-5"
		home = "/work/deliverable"
	)
	for _, tc := range []struct {
		name, record, admitted, repo, want string
	}{
		{"same-repo", vt + "\n" + rb, "", "", ""},
		{"cross-repo-admitted", vt + "\n" + rb + " home=example-org/deliverable", home, "example-org/deliverable", ""},
		{"cross-repo-no-record", vt + "\n" + rb, home, "example-org/deliverable", "only a re-baseline record naming home= admits a cross-repository run"},
		{"cross-repo-protected", vt, home, "example-org/deliverable", "requires host execution and same-repository admission"},
		{"record-no-admission", vt + "\n" + rb + " home=example-org/deliverable", "", "", "has no cross-repository admission"},
		{"wrong-home", vt + "\n" + rb + " home=example-org/other", home, "example-org/deliverable", "is not the admitted deliverable home"},
		{"unreadable-home", vt + "\n" + rb + " home=example-org/deliverable", home, "", "is not the admitted deliverable home"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			why := rebaselineAdmission(tc.record, tc.admitted, tc.repo)
			if (tc.want == "") != (why == "") || !strings.Contains(why, tc.want) {
				t.Fatalf("wanted %q, got %q", tc.want, why)
			}
		})
	}
	if transition, why := acceptanceRecordKind(vt + "\n" + rb + " home=example-org/deliverable"); why != "" || !transition {
		t.Fatalf("cross-repository record kind %v %q", transition, why)
	}
	if _, why := acceptanceRecordKind(vt + "\n" + rb + " home=not a repo"); why == "" {
		t.Fatal("malformed home admitted")
	}
	// The human approval binds home=: naming a home the approval did not
	// name refuses before any credit.
	f := rbFixtureAt(t, false)
	f.descriptor += " home=example-org/deliverable"
	if _, why := f.plan(t); !strings.Contains(why, "exact re-baseline payload") {
		t.Fatalf("unapproved home admitted: %q", why)
	}
	f.payload = strings.Replace(f.payload, "home=none", "home=example-org/deliverable", 1)
	if _, why := f.plan(t); why != "" {
		t.Fatalf("approved home refused: %q", why)
	}
}
