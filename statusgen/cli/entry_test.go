package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// TestAParkingAsksThePersonItNames: the refusal prints the line that this person posts, and with it
// the same change is clean.
func TestAParkingAsksThePersonItNames(t *testing.T) {
	const file, open = "docs/streams/findings/F-a-leaky-pipe.md", "---\nid: F-a-leaky-pipe\ndate: \"2029-12-30\"\ntitle: Leak\naffects: [alpha/01]\nresolved: false\nack: \"2029-12-30 alpha/01\"\n"
	r := newRepo(t)
	r.write(file, open+"---\n\nIt leaks.\n")
	r.commit(worker, "a finding")
	r.trunk()
	r.write(file, open+"parked-until: \""+r.now.AddDate(0, 0, 30).Format(time.DateOnly)+"\"\nparked-by: \"human:ada\"\nparked-reason: later\n---\n\nIt leaks.\n")
	r.commit(worker, "park it")
	jobRoster(t)
	says := func(cs ...tree.Comment) (int, string) {
		return r.under(nil, "--corroborate", "--pr", "7", "--forge-snapshot", r.snapshot(&tree.Forge{At: *r.now, PRs: map[int]*tree.PR{7: {
			Number: 7, State: "open", HeadSHA: r.git("rev-parse", "HEAD"), Comments: tree.Read(cs...), Reviews: tree.Read[tree.Review]()}}}))
	}
	code, out := says()
	line := regexp.MustCompile(`approve F-a-leaky-pipe entry [0-9a-f]{40}`).FindString(out)
	if code != No || line == "" {
		t.Fatalf("a typed name parks it: %d\n%s", code, out)
	}
	yes := tree.Comment{ID: 5, Author: fact.Actor{Login: "worker[bot]", UID: 11, Kind: "app"}, Body: line, At: *r.now}
	if code, out := says(yes); code != No || !strings.Contains(out, "gate-not-human") {
		t.Errorf("software said so: %d\n%s", code, out)
	}
	yes.Author = fact.Actor{Login: "ada", UID: 20, Kind: "human"}
	if code, out := says(yes); code != Yes {
		t.Errorf("she said so: %d\n%s", code, out)
	}
	if code, out := r.under(nil, "--lint", "--offline"); code != Yes || !strings.Contains(out, "gate-forge-unread") {
		t.Errorf("without the forge it is only pointed out: %d\n%s", code, out)
	}

	// A job that is told by its event which pull request this is asks for that one too.
	bin := t.TempDir()
	buildInto(t, bin)
	event, asked := filepath.Join(bin, "event.json"), filepath.Join(bin, "asked")
	for p, text := range map[string]string{event: `{"pull_request":{"number":7,"body":""},"repository":{"full_name":"acme/app"}}`,
		filepath.Join(bin, "deskread"): "#!/bin/sh\necho \"$*\" >> \"$READS\"\nexit 6\n"} {
		if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(filepath.Join(bin, "statusgen"), "--root", r.dir, "--lint", "--forge", "--ci-workflow-token")
	cmd.Env = append(os.Environ(), "READS="+asked, "GITHUB_EVENT_NAME=pull_request", "GITHUB_EVENT_PATH="+event, "ASSAY_HOME_REPO=acme/app")
	out1, _ := cmd.CombinedOutput() // nothing could be read
	if got, _ := os.ReadFile(asked); !regexp.MustCompile(`(?m)^comments .*--change acme/app#7`).Match(got) {
		t.Errorf("the pull request was not asked: %s\n%s", got, out1)
	}
}

// TestAParkIsNeverTooLong: with her yes it is refused all the same, by both commands, and a commit
// dated later than today does not move the limit.
// regression: #2013
func TestAParkIsNeverTooLong(t *testing.T) {
	const file, open = "docs/streams/findings/F-a-leaky-pipe.md", "---\nid: F-a-leaky-pipe\ndate: \"2029-12-30\"\ntitle: Leak\naffects: [alpha/01]\nresolved: false\nack: \"2029-12-30 alpha/01\"\n"
	r := newRepo(t)
	r.write(file, open+"---\n\nIt leaks.\n")
	r.commit(worker, "a finding")
	r.trunk()
	jobRoster(t)
	today := *r.now
	later := today.AddDate(0, 6, 0)
	t.Setenv("GIT_AUTHOR_DATE", later.Format(time.RFC3339))
	t.Setenv("GIT_COMMITTER_DATE", later.Format(time.RFC3339))
	for _, c := range []struct{ days, code int }{{90, Yes}, {91, No}} {
		r.write(file, open+"parked-until: \""+today.AddDate(0, 0, c.days).Format(time.DateOnly)+"\"\nparked-by: \"human:ada\"\nparked-reason: later\n---\n\nIt leaks.\n")
		r.commit(worker, "park it")
		if got := r.git("log", "-1", "--format=%cs"); got != later.Format(time.DateOnly) {
			t.Fatalf("the commit is dated %s, want %s", got, later.Format(time.DateOnly))
		}
		raw, err := os.ReadFile(filepath.Join(r.dir, file))
		if err != nil {
			t.Fatal(err)
		}
		at := r.snapshot(&tree.Forge{At: today, PRs: map[int]*tree.PR{7: {
			Number: 7, State: "open", HeadSHA: r.git("rev-parse", "HEAD"), Reviews: tree.Read[tree.Review](), Comments: tree.Read(tree.Comment{
				ID: 5, Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"}, Body: "approve F-a-leaky-pipe entry " + fact.Sum(raw), At: today})}}})
		for _, command := range []string{"--lint", "--corroborate"} {
			if code, out := r.under(nil, command, "--pr", "7", "--forge-snapshot", at); code != c.code || strings.Contains(out, "gate-park-too-long") != (c.code == No) {
				t.Errorf("%s, %d days: exit %d, want %d\n%s", command, c.days, code, c.code, out)
			}
		}
	}
}

// TestNoBaseSettlesNoFinding: with nothing to compare with, nobody can tell that it was open before.
// regression: #2013
func TestNoBaseSettlesNoFinding(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/findings/F-a-leaky-pipe.md", "---\nid: F-a-leaky-pipe\ndate: \"2029-12-30\"\ntitle: Leak\naffects: []\nresolved: true\nauthorized-by: \"human:ada\"\neffectiveness: go test\neffectiveness-date: \"2029-12-31\"\neffectiveness-by: ada\n---\n\nIt leaks.\n")
	r.commit(worker, "settle it")
	jobRoster(t)
	at := r.snapshot(&tree.Forge{At: clock})
	for command, says := range map[string]string{"--lint": "that matters for", "--corroborate": "[gate-no-base]"} {
		if code, out := r.under(nil, command, "--pr", "7", "--forge-snapshot", at); code == Yes || !strings.Contains(out, says) {
			t.Errorf("%s: exit %d\n%s", command, code, out)
		}
	}
	r.trunk() // on main already, so this change settles nothing
	if code, out := r.under(nil, "--lint", "--forge-snapshot", at); code != Yes {
		t.Errorf("with a base: exit %d\n%s", code, out)
	}
}

// TestTypingANameSettlesNothing: the change that settles a finding may type her name or find it there
// from before. The command refuses both until she says so on the pull request.
// regression: #2013
func TestTypingANameSettlesNothing(t *testing.T) {
	const file, head, rest = "docs/streams/findings/F-a-leaky-pipe.md", "---\nid: F-a-leaky-pipe\ndate: \"2029-12-30\"\ntitle: Leak\naffects: [alpha/01]\nack: \"2029-12-30 alpha/01\"\n",
		"effectiveness: go test\neffectiveness-date: \"2029-12-31\"\neffectiveness-by: ada\n---\n\nIt leaks.\n"
	for name, before := range map[string]string{"typed by the change": "", "there from before": "authorized-by: \"human:ada\"\n"} {
		r := newRepo(t)
		r.write(file, head+"resolved: false\n"+before+rest)
		r.commit(worker, "a finding")
		r.trunk()
		r.write(file, head+"resolved: true\nauthorized-by: \"human:ada\"\n"+rest)
		r.commit(worker, "settle it")
		jobRoster(t)
		raw, err := os.ReadFile(filepath.Join(r.dir, file))
		if err != nil {
			t.Fatal(err)
		}
		yes := tree.Comment{ID: 5, Author: fact.Actor{Login: "ada", UID: 20, Kind: "human"}, Body: "approve F-a-leaky-pipe entry " + fact.Sum(raw), At: *r.now}
		for want, said := range map[int][]tree.Comment{No: nil, Yes: {yes}} {
			at := r.snapshot(&tree.Forge{At: *r.now, PRs: map[int]*tree.PR{7: {
				Number: 7, State: "open", HeadSHA: r.git("rev-parse", "HEAD"), Comments: tree.Read(said...), Reviews: tree.Read[tree.Review]()}}})
			if code, out := r.under(nil, "--corroborate", "--pr", "7", "--forge-snapshot", at); code != want || strings.Contains(out, "gate-needs-human") != (want == No) {
				t.Errorf("%s, %d comments: exit %d, want %d\n%s", name, len(said), code, want, out)
			}
		}
		t.Setenv("GITHUB_ACTIONS", "")
	}
}
