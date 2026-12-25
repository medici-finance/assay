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
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "statusgen"), "..").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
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
