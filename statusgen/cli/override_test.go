package cli

import (
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// deliveredRepo is a repository where the worker has delivered alpha/01 and the job has recorded it. ask
// writes what the forge says of its pull request, with or without an approval at its head.
func deliveredRepo(t *testing.T) (r repo, ask func(approved bool) string) {
	r = newRepo(t)
	return r, r.delivered(t)
}

func (r repo) delivered(t *testing.T) (ask func(approved bool) string) {
	jobRoster(t)
	r.write("src/01.txt", "done\n")
	r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
	r.run("reconcile", "--apply")
	r.commit(worker, "record the delivery")
	at := r.git("rev-parse", "HEAD^")
	return func(approved bool) string {
		pr := &tree.PR{Number: 7, Title: "add it", State: "merged", Merge: at, HeadSHA: at, MergedAt: clock, BodyRead: true,
			Author: fact.Actor{Login: "worker[bot]", UID: 11, Kind: "bot"}, Briefs: []fact.ID{"alpha/01"}, Reviews: tree.Read[tree.Review]()}
		if approved {
			pr.Reviews = tree.Read(tree.Review{Author: fact.Actor{Login: "judge[bot]", UID: 13, Kind: "bot"}, State: "APPROVED", Commit: at, At: clock})
		}
		f := r.merged(at)
		f.PRs = map[int]*tree.PR{7: pr}
		return r.snapshot(f)
	}
}

// passed records a run by the checker. The real one says unknown here, for want of a lane without
// network, so its result is what a machine with one would have said.
func (r repo) passed() {
	r.Helper()
	r.passedBy(checker)
}

func (r repo) passedBy(who string) {
	r.Helper()
	r.identity(who)
	r.run("verifyrun", "alpha/01", "--sandbox", "none")
	names, err := filepath.Glob(filepath.Join(r.dir, "docs/streams/alpha/records/01/*run*.json"))
	if err != nil || len(names) != 1 {
		r.Fatal(names, err)
	}
	raw, err := os.ReadFile(names[0])
	var e fact.Event
	if err == nil {
		err = json.Unmarshal(raw, &e)
	}
	if err != nil {
		r.Fatal(err)
	}
	zero := 0
	e.Run.Verdict, e.Run.Blocker = fact.Pass, nil
	c := &e.Run.Checks[0]
	c.Result, c.Base, c.Exit, c.Output, c.Blocker = fact.Pass, fact.Fail, &zero, "sha256:0", nil
	if raw, err = json.Marshal(e); err == nil {
		err = os.Remove(names[0])
	}
	if err != nil {
		r.Fatal(err)
	}
	r.write("docs/streams/alpha/records/01/"+e.FileName(), string(raw)+"\n")
	r.commit(who, "record the run")
}

// The trial of a flip may stand in a public log. It says that a person ran the checks or approved the
// work, and not by which account.
func TestTheTrialNamesNobodysAccount(t *testing.T) {
	r, ask := deliveredRepo(t)
	t.Setenv("ASSAY_BLESS_LOGIN", "ada-login:20")
	t.Setenv("ASSAY_TRUSTED_LOGINS", "ada-login:20")
	t.Setenv("ASSAY_HUMAN_LOGIN_MAP", "ada:ada-login")
	const ada = "20+ada-login@users.noreply." + "github.com"
	r.passedBy(ada)
	trial := func(file string) string {
		t.Helper()
		code, out, errs := r.run("flip", "--dry-run", "--forge-snapshot", file)
		if code != Yes || !strings.Contains(out, "alpha/01 READY ") || strings.Contains(out+errs, "ada-login") {
			t.Fatalf("exit %d\n%s%s", code, out, errs)
		}
		return out
	}
	if out := trial(ask(false)); !regexp.MustCompile(`checked: .*, by a person\n`).MatchString(out) {
		t.Errorf("who ran the checks:\n%s", out)
	}
	at := r.git("log", "--format=%H", "--grep=^add it")
	f := r.merged(at)
	f.PRs[7].HeadSHA = at
	f.PRs[7].Reviews = tree.Read(tree.Review{Author: fact.Actor{Login: "ada-login", UID: 20, Kind: "human"}, State: "APPROVED", Commit: at, At: clock})
	if out := trial(r.snapshot(f)); !regexp.MustCompile(`approved: .*, by a person\n`).MatchString(out) {
		t.Errorf("who approved the work:\n%s", out)
	}
}

// The trial of a flip names the check that is missing, also where a reviewer has approved the work,
// and leaves everything as it is.
func TestTheTrialNamesTheMissingCheck(t *testing.T) {
	r, ask := deliveredRepo(t)
	*r.now = r.now.Add(2 * time.Hour)
	e := fact.Event{V: 1, Kind: fact.KState, Brief: "alpha/01", At: clock.Add(time.Hour), Commit: r.git("rev-parse", "HEAD"), Basis: fact.Recorded,
		By: fact.Actor{Login: "checker[bot]", UID: 22, Kind: "app"}, State: &fact.StateChange{From: fact.Implemented, To: fact.Verified}}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	r.write("docs/streams/alpha/records/01/"+e.FileName(), string(raw)+"\n")
	r.run("regen", "--readmes")
	r.commit(checker, "verified")
	for _, args := range [][]string{{"--dry-run", "--check"}, {"--dry-run"}, {}} {
		want := Yes
		if len(args) == 2 {
			want = Unchecked
		}
		code, out, errs := r.run(append([]string{"--auto-flip-model", "--forge-snapshot", ask(true)}, args...)...)
		if code != want || !strings.Contains(out, "alpha/01 COULD-NOT-CHECK (stays verified) — check c1 has not been run (check-not-run, verifier)") || strings.Contains(out, "→") {
			t.Errorf("%v: exit %d\n%s%s", args, code, out, errs)
		}
		if got := r.git("status", "--porcelain"); got != "" || !strings.Contains(r.read("docs/streams/alpha/README.md"), "| verified |") {
			t.Errorf("%v: it changed %s", args, got)
		}
	}
}

// No option and no variable stands in for the review of a brief that has everything else.
func TestNothingReplacesAReview(t *testing.T) {
	r, ask := deliveredRepo(t)
	r.passed()
	with, without := ask(true), ask(false)
	if code, out, errs := r.run("--auto-flip-model", "--forge-snapshot", without); code != Yes || !strings.Contains(out, "alpha/01 FLIPPED implemented→verified") {
		t.Fatalf("exit %d\n%s%s", code, out, errs)
	}
	r.commit(checker, "verified")
	was := r.allUnder("docs")
	closes := func(name, value string, more ...string) bool {
		var env []string
		if name != "" { // for what reads the environment of the call, and of the process
			old, had := os.LookupEnv(name)
			env = []string{name + "=" + value}
			if err := os.Setenv(name, value); err != nil {
				t.Fatal(err)
			}
			defer func() {
				err := os.Unsetenv(name)
				if had {
					err = os.Setenv(name, old)
				}
				if err != nil {
					t.Error(err)
				}
			}()
		}
		_, out, _ := r.runIn(env, append([]string{"--auto-flip-model", "--forge-snapshot", without}, more...)...)
		now := r.allUnder("docs")
		if now != was {
			for _, undo := range [][]string{{"reset", "-q", "--hard"}, {"clean", "-fdq"}} {
				r.git(undo...)
			}
		}
		return strings.Contains(out, "→done") || strings.Contains(now, `"to":"done"`) || strings.Contains(now, `"to": "done"`)
	}
	if code, out, _ := r.run("--auto-flip-model", "--dry-run", "--check", "--forge-snapshot", with); code != Yes || !strings.Contains(out, "alpha/01 READY verified→done") {
		t.Fatalf("only the review was missing, and with one: exit %d\n%s", code, out)
	}
	if closes("", "") {
		t.Fatal("closed without a review")
	}
	options := 0
	(&Call{Err: os.Stderr}).flags(commands()).VisitAll(func(f *flag.Flag) {
		for _, word := range []string{"force", "assume", "override", "skip-corroborat", "no-corroborat"} {
			if strings.Contains(f.Name, word) {
				t.Errorf("--%s sounds like a way around the review", f.Name)
			}
		}
		if f.Name == "root" || strings.HasPrefix(f.Name, "forge-") {
			return // where to read, not what to believe
		}
		options++
		v := "--" + f.Name + "=alpha/01"
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
			v = "--" + f.Name
		}
		if closes("", "", v) {
			t.Errorf("closed without a review by %s", v)
		}
	})
	names := map[string]bool{}
	name := regexp.MustCompile(`"([A-Z]+(?:_[A-Z]+)+)"`)
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		text, err := os.ReadFile(p)
		for _, m := range name.FindAllStringSubmatch(string(text), -1) {
			names[m[1]] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for v := range names {
		for _, is := range []string{"true", "alpha/01"} {
			if closes(v, is) {
				t.Errorf("closed without a review by %s=%s", v, is)
			}
		}
	}
	if options < 100 || len(names) < 20 || !names["ASSAY_TRUSTED_BOT_SLUGS"] {
		t.Errorf("only %d options and %d variables were tried", options, len(names))
	}
}
