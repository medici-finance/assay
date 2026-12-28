package gitx

import (
	"os/exec"
	"strings"
	"testing"
)

// The fleet's own commit speaks for a brief, whoever else named the brief before or after it. A job counts from its first commit.
func TestTrailersOfTheFleet(t *testing.T) {
	r, err := Init(t.Context(), t.TempDir()+"/r.git")
	if err != nil {
		t.Fatal(err)
	}
	git := func(in string, args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", string(r), "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Stdin = strings.NewReader(in)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	tree, tip := git("", "mktree"), ""
	commit := func(msg string) string {
		args := []string{"commit-tree", tree}
		if tip != "" {
			args = append(args, "-p", tip)
		}
		tip = git(msg, args...)
		return tip
	}
	hand := commit("by hand\n\nBrief: s/1\nBrief: s/2\n")
	first := commit("one\n\nBrief: s/1\nFleet-Job: aa\n")
	second := commit("one again\n\nBrief: s/1\nFleet-Job: aa\n")
	commit("by hand\n\nBrief: s/1\n")
	commit("three\n\nFleet-Job: cc\n")
	commit("Brief: s/4 and\nFleet-Job: dd are only talked about here\n\nnothing\n")
	commit("five, by hand\n\nFleet-Job: ee did half of it.\n\nBrief: s/5\n")
	got, err := r.Both(t.Context(), tip, "Brief", "Fleet-Job")
	if err != nil || len(got) != 1 || got["s/1"] != second {
		t.Errorf("briefs: %v %v, want only s/1 at %s", got, err, second)
	}
	if jobs, err := r.Trailers(t.Context(), "", tip, "Fleet-Job"); err != nil || jobs["aa"] != first {
		t.Errorf("jobs: %v %v, want aa at %s", jobs, err, first)
	}
	// What a merge brought in names no job: a build's own commit can say what it likes.
	side := git("a build's commit\n\nBrief: s/6\nFleet-Job: ff\n", "commit-tree", tree, "-p", second)
	merged := git("merge\n\nFleet-Job: gg\n", "commit-tree", tree, "-p", tip, "-p", side)
	if jobs, err := r.Trailers(t.Context(), second, merged, "Fleet-Job"); err != nil || len(jobs) != 2 || jobs["gg"] != merged || jobs["cc"] == "" {
		t.Errorf("jobs since %s: %v %v", second, jobs, err)
	}
	if got, err := r.Both(t.Context(), merged, "Brief", "Fleet-Job"); err != nil || len(got) != 1 {
		t.Errorf("briefs: %v %v", got, err)
	}
	if got, err := r.Both(t.Context(), hand, "Brief", "Fleet-Job"); err != nil || len(got) != 0 {
		t.Errorf("briefs before the fleet: %v %v", got, err)
	}
	if _, err := r.Both(t.Context(), "nowhere", "Brief", "Fleet-Job"); err == nil {
		t.Error("no such commit, and no error")
	}
}
