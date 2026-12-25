package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A lane that nobody watches reads every page of the forge with the token of its own job. One read
// without it fails, and the lane then says that nobody signed for it.
func TestTheLanesReadWithTheTokenOfTheirJob(t *testing.T) {
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "statusgen"), "..").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	stub := `#!/bin/sh
echo "$*" >> "$READS"
case "$*" in *--ci-workflow-token*) ;; *) echo "deskread: refused: no token of an app" >&2; exit 5 ;; esac
say() { echo '{"schema":1,"items":[{"repo":"acme/app","number":'"$n"','"$1"'}]}'; }
who='"author":{"login":"ada","id":20,"type":"User"}'
case "$*" in *app#3*) n=3 ;; *app#4*) n=4 ;; *) n=9 ;; esac
case "$*" in *"--issue acme/app#4"*) echo "deskread: could-not-check: acme/app#4 is a pull request" >&2; exit 6 ;; *"--change acme/app#3"*) echo "deskread: could-not-check: acme/app#3 is an issue" >&2; exit 6 ;; esac
case "$1" in
issues) echo '{"schema":1,"repos":[{"repo":"acme/app","issues":[{"number":9,"title":"a wish","state":"open","labels":[],"createdAt":"2029-12-01T00:00:00Z",'"$who"'}]}]}' ;;
issue) say '"issue":{"state":"open","title":"a wish","body":"please","labels":[],'"$who"'}' ;;
comments) if [ -n "$GONE" ]; then say '"comments":[]'; exit; fi
	say '"comments":[{"databaseId":'"${SIGNED:-77}"',"authorLogin":"ada","authorId":20,"authorType":"User","body":"R-6 and R-7 approved","createdAt":"2029-12-01T00:00:00Z","updatedAt":"'"${EDITED:-2029-12-01T00:00:00Z}"'"}]' ;;
change) say '"change":{"number":4,"state":"closed","title":"rules","headSha":"'"$SHA"'","mergeCommitSha":"'"$SHA"'","mergedAt":"2029-12-01T00:00:00Z","author":{"login":"worker[bot]","id":11,"type":"Bot"}}' ;;
reviews) say '"reviews":[]' ;;
change-trust) say '"trust":{"bodyHistoryKnown":true}' ;;
trust) say '"trust":{"bodyHistoryKnown":true}' ;;
label-events) say '"labelEvents":{"complete":true,"events":[]}' ;;
*) echo "deskread: refused: $1" >&2; exit 5 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	jobRoster(t)
	reads := filepath.Join(bin, "reads")
	t.Setenv("READS", reads)
	t.Setenv("ASSAY_HOME_REPO", "acme/app")
	t.Setenv("STATUSGEN_SCAN_PRIMARY_OK", "1")
	t.Setenv("SHA", strings.Repeat("a", 40))
	// A person signs where the rule was discussed: on an issue, or on the pull request that brought it.
	link := func(page string) string {
		return "**Sign-off:** https://github.com/acme/app/" + page + "#issuecomment-77\n\n"
	}
	r.write("docs/streams/issue-flow/rulings.md", "# Rulings\n\n## R-6\n\n"+link("pull/4")+"## R-7\n\n"+link("issues/3"))
	for lane, armed := range map[string]string{"--transcribe-scan": "CREATE ", "--transcribe-verdict": "no changes"} {
		cmd := exec.Command(filepath.Join(bin, "statusgen"), "--root", r.dir, lane, "--ci-workflow-token")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), armed) || strings.Contains(string(out), "INERT") {
			t.Errorf("%s: %v\n%s", lane, err, out)
		}
		for name, env := range map[string]string{
			"that was edited":                         "EDITED=2029-12-02T00:00:00Z",
			"nobody linked, in place of the link's":   "SIGNED=78",
			"that is gone, and nothing else is there": "GONE=1",
		} {
			why := "INERT"
			if env[0] != 'E' {
				why = "sign-off could not be read: the comment is not there"
			}
			cmd = exec.Command(cmd.Path, cmd.Args[1:]...)
			cmd.Env = append(os.Environ(), env)
			if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "INERT") || !strings.Contains(string(out), why) {
				t.Errorf("%s ran on a sign-off %s: %v\n%s", lane, name, err, out)
			}
		}
	}
	// Pull request 4 and issue 3 have the comment. A link that names the other kind leads nowhere, and nothing else is tried.
	for _, page := range []string{"issues/4", "pull/3"} {
		r.write("docs/streams/issue-flow/rulings.md", "# Rulings\n\n## R-6\n\n"+link(page)+"## R-7\n\n"+link(page))
		for _, lane := range []string{"--transcribe-scan", "--transcribe-verdict"} {
			out, err := exec.Command(filepath.Join(bin, "statusgen"), "--root", r.dir, lane, "--ci-workflow-token").CombinedOutput()
			if err != nil || !strings.Contains(string(out), "INERT") || !strings.Contains(string(out), "sign-off could not be read: ") {
				t.Errorf("%s with a sign-off at %s, whose link names the other kind: %v\n%s", lane, page, err, out)
			}
		}
	}
	asked, err := os.ReadFile(reads)
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.Lines(string(asked)) {
		if !strings.Contains(l, " --ci-workflow-token") {
			t.Errorf("read without the token of the job: %s", l)
		}
	}
}

// The list of cards compares with the commit
// it links to, which is no change, so it asks no more than the digest of the same sign-offs. The
// close of a card asks about its own brief.
func TestTheSignOffJobsAskOnlyWhatTheyNeed(t *testing.T) {
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "statusgen"), "..").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte("#!/bin/sh\necho \"$*\" >> \"$READS\"\nexit 6\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	r.write("docs/streams/alpha/brief-01-one.md", brief("01", "depends: []\ndecision-issue: 5\n"))
	r.write("docs/streams/alpha/brief-02-two.md", brief("02", "depends: []\ndecision-issue: 6\n"))
	r.record(`{"v":1,"kind":"state","brief":"alpha/01","at":"2030-01-01T00:00:00Z","by":{"login":"worker[bot]","uid":11,"kind":"app"},"basis":"recorded","state":{"to":"done"}}`)
	r.commit(worker, "done")
	jobRoster(t)
	t.Setenv("ASSAY_HOME_REPO", "acme/app")
	asked := map[string][]string{}
	for _, list := range []string{"--verify-issues", "--signoff-digest", "--close-verify"} {
		reads := filepath.Join(bin, list)
		cmd := exec.Command(filepath.Join(bin, "statusgen"), "--root", r.dir, list, "--forge", "--ci-workflow-token")
		if list == "--close-verify" {
			cmd.Args = append(cmd.Args, "--ref", "alpha/01")
		}
		cmd.Env = append(os.Environ(), "READS="+reads)
		_ = cmd.Run() // nothing could be read
		raw, err := os.ReadFile(reads)
		if err != nil {
			t.Fatal(err)
		}
		asked[list] = strings.Split(strings.TrimSpace(string(raw)), "\n")
		slices.Sort(asked[list])
	}
	if cards, digest := asked["--verify-issues"], asked["--signoff-digest"]; !slices.Equal(cards, digest) {
		t.Errorf("the list of cards asked\n%s\nthe digest\n%s", strings.Join(cards, "\n"), strings.Join(digest, "\n"))
	}
	if n := func(list string) int { return strings.Count(strings.Join(asked[list], "\n"), "app#6") }; n("--signoff-digest") == 0 || n("--close-verify") > 0 {
		t.Errorf("about the other brief the digest asked %d times and the close of a card %d times", n("--signoff-digest"), n("--close-verify"))
	}
}

func TestTheQueueOfAJobNeedsTheForge(t *testing.T) {
	r := newRepo(t)
	for ci, want := range map[string]int{"": Yes, "true": Unchecked} {
		if code, out := r.under([]string{"GITHUB_ACTIONS=" + ci}, "--signoff-digest"); code != want || strings.Contains(out, "Nothing is awaiting") != (want == Yes) {
			t.Errorf("GITHUB_ACTIONS=%q: exit %d, %s", ci, code, out)
		}
	}
}
