package writepolicy

import "testing"

// regression: #8686
func TestWindowsObservedIdentity(t *testing.T) {
	unc := func(host, path string) string { return "//" + host + "/" + path }
	extendedUNC := func(host, path string) string { return "//?/UNC/" + host + "/" + path }
	for _, tc := range []struct {
		root, target string
		want         Decision
	}{
		{"C:/Shared", "c:/SHARED/log", Deny},
		{"C:/Shared", "//?/C:/Shared/log", Deny},
		{"//?/C:/Shared", "C:/shared", Deny},
		{"C:/Shared", "C:/SharedCopy/log", Allow},
		{"C:/Shared", "//?/c:/shared/.claude/worktrees/branch/out", Allow},
		{unc("server", "share/folder"), extendedUNC("SERVER", "Share/Folder/log"), Deny},
		{extendedUNC("server", "share"), unc("SERVER", "share/file"), Deny},
		{unc("server", "share"), unc("server", "other/file"), Allow},
		{"C:/", "C:/Shared/file", Deny},
	} {
		cl := Classify(Request{Tool: "Write", Target: tc.target}, LexicalContext{Platform: Windows, Cwd: "D:/owned"})
		in := Evaluation{Classified: cl, ClassificationID: cl.ID(), Claim: ClaimObservation{Source: NoClaim},
			Policy:  Policy{Profile: LegacyHook, SharedRoot: tc.root, ProjectDir: "D:/owned"},
			Callout: CalloutObservation{State: CalloutUnconfigured}}
		if got := completeFixture(t, in, nil); got.Decision != tc.want {
			t.Errorf("root %q target %q got %+v, want %v", tc.root, tc.target, got, tc.want)
		}
	}
	if got := completeFixture(t, fixtureInput("Write", "/SHARED/out"), nil); got.Decision != Allow {
		t.Errorf("POSIX case was folded: %+v", got)
	}
}

// regression: #8686
func TestWindowsFailedObservation(t *testing.T) {
	cl := Classify(Request{Tool: "Write", Target: "C:/output"}, LexicalContext{Platform: Windows, Cwd: "D:/owned"})
	in := Evaluation{Classified: cl, ClassificationID: cl.ID(), Claim: ClaimObservation{Source: NoClaim},
		Policy:  Policy{Profile: LegacyHook, SharedRoot: "C:/shared", ProjectDir: "D:/owned"},
		Callout: CalloutObservation{State: CalloutUnconfigured},
		Paths:   []PathObservation{{Input: "C:\\output", State: PathFailed}}}
	if got := completeFixture(t, in, nil); got.Decision != Unknown || got.Reason != InvalidObservation {
		t.Fatalf("failed observation: %+v", got)
	}
}

// regression: #8686
func TestWindowsWorktreeDisplayName(t *testing.T) {
	cl := Classify(Request{Tool: "Write", Target: "C:/shared/out"}, LexicalContext{Platform: Windows, Cwd: "//?/C:/SHARED/.claude/worktrees/MyBranch/pkg"})
	in := Evaluation{Classified: cl, ClassificationID: cl.ID(), Claim: ClaimObservation{Source: NoClaim},
		Policy:  Policy{Profile: LegacyHook, SharedRoot: "C:/shared", ProjectDir: "C:/shared"},
		Callout: CalloutObservation{State: CalloutUnconfigured}}
	got := completeFixture(t, in, nil)
	if got.Decision != Deny || got.Detail.Home != "C:\\shared\\.claude\\worktrees\\MyBranch" {
		t.Fatalf("worktree display: %+v", got)
	}
}
