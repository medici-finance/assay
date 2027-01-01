package main

import (
	"strings"
	"testing"
)

func checkCmds(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("printed command lacks %q in:\n%s", want, got)
		}
	}
}

// The prompt is pasted by an agent. The home and base are paths, and a resumed change's branch
// name is chosen by its author.
//
// regression: #9665
func TestPromptCmdPathsQuoted(t *testing.T) {
	const br, qbr = "feat/x;$(id)", "'feat/x;$(id)'"
	for _, dir := range []string{"/w/a b", "/w/a;b"} {
		home := dir + "/home"
		git, qhome := "git -C '"+dir+"' ", "'"+home+"'"

		prompt, err := assemblePrompt(dispatchOpts{kit: "worker", root: dir}, dispatchPlan{repo: allowedRepo}, home)
		if err != nil {
			t.Fatal(err)
		}
		checkCmds(t, prompt, git+"worktree add "+qhome+" refs/remotes/origin/main --detach")

		var b strings.Builder
		writeResumeIsolation(&b, dispatchPlan{branch: br}, dir, home)
		checkCmds(t, b.String(), git+"fetch origin\n"+git+"worktree add "+qhome+" "+qbr+"\n")

		for pr, ref := range map[int]string{5: "5", 0: "<N>"} {
			b.Reset()
			writeReviewAssignment(&b, dispatchOpts{kit: "review", pr: pr}, dispatchPlan{}, allowedRepo, home)
			checkCmds(t, b.String(), "git -C "+qhome+" fetch origin ",
				"/"+ref+"/head && git -C "+qhome+" checkout FETCH_HEAD")
		}

		b.Reset()
		writeVerifierAssignment(&b, dispatchOpts{kit: "verifier", brief: dir + "/brief.md"}, dispatchPlan{}, allowedRepo, home)
		checkCmds(t, b.String(), "`deskdispatch --check-verifier --root "+qhome+" --brief '"+dir+"/brief.md'`")

		b.Reset()
		parent := dir + "/verify-x"
		writeVerifyParentLine(&b, parent+"/home", nil)
		checkCmds(t, b.String(), "use `GOMODCACHE='"+parent+"/.modcache'` with `GOPROXY=off`")

		plan := dispatchPlan{dl: deliverable{active: true, repo: allowedRepo, trackingRepo: "o/tracking", trackingRoot: dir}}
		b.Reset()
		writeWorkerAssignment(&b, dispatchOpts{kit: "worker"}, plan, allowedRepo)
		checkCmds(t, b.String(), "Run `deskpr create --root '"+dir+"'` ")
		b.Reset()
		writeShepherdAssignment(&b, dispatchOpts{kit: "worker"}, plan, allowedRepo)
		checkCmds(t, b.String(), "Run `deskpr update --root '"+dir+"'` ")
	}
}

// regression: #9665
func TestClaimToolPathQuoted(t *testing.T) {
	t.Setenv("DESK_LOOP", "")
	const key, br = "repo--stream--05", "feat/x;y"
	for _, dir := range []string{"/w/a b", "/w/a;b"} {
		script := dir + "/" + claimScriptRel
		tool := "'" + script + "'"
		o := dispatchOpts{item: "stream/05", kit: "worker"}
		plan := dispatchPlan{claimKey: key, claimReleaseHint: script, branch: br}

		var b strings.Builder
		writeReleaseClaim(&b, o, plan, allowedRepo)
		checkCmds(t, b.String(), "```\n"+tool+` release "`+key+`" --repo `+allowedRepo)

		line := captureStderr(t, func() { o.notLaunched(plan, allowedRepo, "/tmp/home") })
		checkCmds(t, line,
			"`"+tool+` progress "`+key+`" --repo `+allowedRepo+" --branch '"+br+"'`",
			"`"+tool+` release "`+key+`" --repo `+allowedRepo+"`")

		got := releaseClaim(o, script, claimAuth{}, key, allowedRepo)
		checkCmds(t, got, "release it by hand: "+tool+" release "+key+" --repo "+allowedRepo)
	}
}
