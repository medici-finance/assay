package cli

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The board job adds one line for each newly merged pull request to a log that is there. A failed
// read adds none, and the job goes on.
func TestTheBoardJobRecordsLeadTimes(t *testing.T) {
	bin := t.TempDir()
	buildInto(t, bin)
	stub := `#!/bin/sh
echo "$*" >> "$READS"
[ "$1" != "$FAILS" ] || { echo "deskread: could-not-check: no answer" >&2; exit 6; }
say() { echo '{"schema":1,"items":[{"repo":"acme/app","number":7,'"$1"'}]}'; }
pr() { echo '{"number":'"$1"',"state":"merged","baseRef":"'"$2"'","mergedAt":"'"$3"'","updatedAt":"'"$3"'"}'; }
case "$1" in
changes) echo '{"schema":1,"repos":[{"repo":"acme/app","incomplete":true,"changes":['"$(pr 7 main 2030-01-01T10:00:00Z),$(pr 6 release 2030-01-01T09:00:00Z),$(pr 5 main 2029-12-31T09:00:00Z),$(pr 3 main 2029-12-05T09:00:00Z),$(pr 4 main 2029-11-01T09:00:00Z)"']}]}' ;;
change) say '"change":{"number":7,"state":"closed","createdAt":"2030-01-01T08:00:00Z","mergedAt":"2030-01-01T10:00:00Z","mergeCommitSha":"c7"}' ;;
change-commits) if [ -n "$GONE" ]; then echo '{"schema":1,"items":[],"partial":[{"repo":"acme/app","number":7,"reason":"gone"}]}'; exit; fi
	say '"changeCommits":{"complete":'"${WHOLE:-true}"',"commits":[{"sha":"b","authoredAt":"'"${BEGAN:-2030-01-01T07:00:00Z}"'","verified":true},{"sha":"a","authoredAt":"'"${BEGAN:-2030-01-01T06:00:00Z}"'","verified":true}]}' ;;
issue-list) echo '{"schema":1,"repos":[{"repo":"acme/app","incomplete":false,"issues":[]}]}' ;;
*) echo "deskread: refused: $1" >&2; exit 5 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "deskread"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	r := newRepo(t)
	jobRoster(t)
	t.Setenv("ASSAY_HOME_REPO", "acme/app")
	reads := filepath.Join(bin, "reads")
	const now, late = "2030-01-02T03:04:05Z", "2030-01-13T03:04:05Z"
	job := func(command, at string, env ...string) (said, asked string) {
		t.Helper()
		_ = os.Remove(reads)
		cmd := exec.Command(filepath.Join(bin, "statusgen"), "--root", r.dir, command, "--forge", "--ci-workflow-token", "--now", at)
		cmd.Env = append(append(os.Environ(), "READS="+reads), env...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("%s %v: %v\n%s", command, env, err, out)
		}
		raw, _ := os.ReadFile(reads)
		return string(out), string(raw)
	}
	if said, asked := job("--write-and-record", now); strings.Contains(asked, "change --change") || strings.Contains(said, "lead time") {
		t.Errorf("without a log: %s%s", asked, said)
	}
	if _, err := os.Stat(filepath.Join(r.dir, timingLog)); err == nil {
		t.Error("a log was made that nobody keeps")
	}

	const old = `{"type":"restore_episode","restored_at":"2029-12-01T00:00:00Z","restore_seconds":60}` + "\n" +
		`{"type":"pr_lead_time", "repo":"Acme/App", "pr":5, "merged_at":"2029-12-31T09:00:00Z", "lead_seconds":3600}`
	const start = `{"type":"pr_lead_time","ts":"` + now + `","repo":"acme/app","pr":7,"merged_sha":"c7",`
	const first = "\n" + start + `"first_commit_at":"2030-01-01T06:00:00Z","opened_at":"2030-01-01T08:00:00Z","merged_at":"2030-01-01T10:00:00Z","anchor":"first_commit","lead_seconds":14400}` + "\n"
	const opened = "\n" + start + `"opened_at":"2030-01-01T08:00:00Z","merged_at":"2030-01-01T10:00:00Z","anchor":"opened","lead_seconds":7200}` + "\n"
	const long = `{"type":"pr_lead_time","repo":"acme/app","pr":2,"merged_at":"2029-12-01T09:00:00Z"}`
	for _, c := range []struct{ what, log, at, env, adds, says string }{
		{"the pull request is not read", old, "", "FAILS=change", "", "could-not-check"},
		{"no commits are read", old, "", "FAILS=change-commits", "", "could-not-check"},
		{"its commits are not read", old, "", "GONE=1", "", "could-not-check: the commits of #7: gone"},
		{"they are not read for long", old, late, "GONE=1", strings.Replace(opened, now, late, 1), "the lead time of 1 pull"},
		{"not all its commits are listed", old, "", "WHOLE=false", opened, "the lead time of 1 pull"},
		{"its commits are dated after it", old, "", "BEGAN=2030-01-01T10:00:01Z", opened, "the lead time of 1 pull"},
		{"another repository has one of that number", old + "\n" + strings.Replace(long, `acme/app","pr":2`, `acme/other","pr":7`, 1), "", "", first, "the lead time of 1 pull"},
		{"a line is broken", old + "\n{", "", "", "", "line 3 of " + timingLog},
		{"nothing was recorded for a month", long, "", "", first, "could-not-check: #3: "},
		{"nothing was recorded ever", "", "", "", first[1:], "could-not-check: #3: "},
		{"all is read", old, "", "", first, "the lead time of 1 pull"},
	} {
		r.write(timingLog, c.log)
		said, asked := job("--write-and-record", cmp.Or(c.at, now), c.env)
		if got := r.read(timingLog); got != c.log+c.adds || !strings.Contains(said, c.says) {
			t.Errorf("%s: the log is\n%s\nwant\n%s\n%s", c.what, got, c.log+c.adds, said)
		}
		if strings.Contains(asked, "app#4") || strings.Contains(asked, "app#5") == strings.Contains(c.log, `"pr":5`) || strings.Contains(asked, "app#6") || strings.Contains(asked, "app#3") != strings.Contains(c.says, "#3") {
			t.Errorf("%s: not what is needed was asked: %s", c.what, asked)
		}
	}
	for _, again := range []string{"--write-and-record", "--record"} {
		if said, _ := job(again, now); r.read(timingLog) != old+first || !strings.Contains(said, "the lead time of 0 pull") {
			t.Errorf("%s once more: %s\n%s", again, said, r.read(timingLog))
		}
	}

	// A log that cannot be written does not keep the board back.
	log := filepath.Join(r.dir, timingLog)
	r.write("log", old)
	r.write("STATUS.md", "old\n")
	if err := errors.Join(os.Remove(log), os.Symlink(filepath.Join(r.dir, "log"), log)); err != nil {
		t.Fatal(err)
	}
	if said, _ := job("--write-and-record", now); r.read("log") != old || r.read("STATUS.md") == "old\n" || !strings.Contains(said, "could-not-check: "+timingLog) {
		t.Errorf("a log that is a link: %s", said)
	}
}
