package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/statusgen/tree"
)

// released is every command and flag the last release had.
const released = `version root lint check forge acceptance-forge dry-run json since allow-empty-root budget base brief delivery pr
	gate-scores next-up span overflow-threshold role-claims require-claims eligibility consumer-receipts consumers graph launch
	launch-target drive-snapshot intake-handoffs intake-exits cynefin verify-issues existing-markers decision-issues decision-markers
	owed-issues owed-markers drive-issues drive-markers watchdog scan-issues judgments scan-target transcribe-scan transcribe-verdict
	pubkey transcribe-scan-delta scan-delta-pubkey register-links close-verify auto-flip-model corroborate ruling-record ruling-brief
	decision-gate decision-gate-base diff-base record-base write-and-record record sibling-root sibling-merge changed changed-only
	scope all roots instrument-audit lint-audit main-health signoff-digest bottleneck bottleneck-out intake-debt net-flow throughput
	leadtime by-size flow-efficiency first-pass-yield review-rework decision-latency assayscore dora dora-json dora-limit dora-timing
	until by series verif-backlog trend weekly daily autonomy gate-telemetry roadmap cadence alarms standing-age-days flood-threshold
	issues stale-issue-days team-logins self-improvement ladder flow ci-hours-per-day history coverage coverage-replay-at
	cluster-pending-queue requirements-rollup export-evidence export-audit-pack release o generated telemetry telemetry-dry-run
	verifyrun __verifyrun-netns __verifyrun-contract-stage verifyclosure evidenceverdict verifyflip reconcile regen readmes
	verify-gate-close ref acceptance-route human-name lifecycle-preflight migrate init newbrief conform mergecheck shardcheck
	withdrawal-audit preview-stamps enforcement-status context milestone-report receipt rowread phantoms backfill outcomes
	witnessdigest delivery-bind patterns instance runtime-resource`

// TestEveryReleasedName: each works, or says what replaced it and exits 2.
func TestEveryReleasedName(t *testing.T) {
	r := newRepo(t)
	table := commands()
	fs := (&Call{Err: os.Stderr}).flags(table)
	for _, name := range strings.Fields(released) {
		if fs.Lookup(name) == nil && !slices.ContainsFunc(table, func(x Command) bool { return x.Name == name }) {
			t.Errorf("%s is neither there nor named as replaced", name)
		}
	}
	for _, x := range replaced {
		calls := [][]string{}
		for name := range strings.FieldsSeq(x.names) {
			calls = append(calls, []string{name}, []string{name, "with", "words", "--json"})
		}
		for name := range strings.FieldsSeq(x.names + " " + x.takes) {
			if name != "backfill" { // still a flag of reconcile
				calls = append(calls, []string{"--" + name}, []string{"--" + name + "=x"}, []string{"--lint", "--" + name})
			}
		}
		for _, args := range calls {
			code, out, errs := r.run(args...)
			if code != Unchecked || out != "" || !strings.Contains(errs, gone(x.instead).String()) {
				t.Errorf("%v: exit %d, %q %q", args, code, out, errs)
			}
		}
	}
	if r.git("status", "--porcelain") != "" {
		t.Error("a replaced command changed the repository")
	}
}

// TestEveryRemarkIsOnTheCard takes the one brief that has open review remarks through the
// conversion. Closing its card rules on them, so the card must show every one.
func TestEveryRemarkIsOnTheCard(t *testing.T) {
	r := newRepo(t)
	if err := os.CopyFS(r.dir, os.DirFS("testdata/remarks")); err != nil {
		t.Fatal(err)
	}
	r.commit(worker, "the brief")
	held, err := convert.ReadHolds("testdata/remarks/holds.json")
	if err != nil {
		t.Fatal(err)
	}
	if code, out, errs := r.run("migrate", "records-v1", "--holds", filepath.Join(r.dir, "holds.json")); code != Yes {
		t.Fatalf("%d %s%s", code, out, errs)
	}
	code, out, errs := r.run("--verify-issues")
	var list []cards.Card
	if err := json.Unmarshal([]byte(out), &list); code != Yes || err != nil {
		t.Fatalf("%d %v %s%s", code, err, out, errs)
	}
	i := slices.IndexFunc(list, func(c cards.Card) bool { return strings.Contains(c.Marker, "verification-handoff/03") })
	if i < 0 {
		t.Fatalf("no card: %s%s", out, errs)
	}
	if n := len(held[0].Holds); n != 6 {
		t.Fatalf("%d remarks", n)
	}
	for _, h := range held[0].Holds {
		if !strings.Contains(list[i].Body, h.ID) || !strings.Contains(list[i].Body, strings.TrimSuffix(h.Why, ".")) {
			t.Errorf("%s is not on the card:\n%s", h.ID, list[i].Body)
		}
	}
	open := filepath.Join(t.TempDir(), "open.json")
	if err := os.WriteFile(open, []byte(list[i].Body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := r.run("--verify-issues", "--existing-markers", open); strings.Contains(out, "verification-handoff/03") {
		t.Error("the card is raised twice")
	}
}

// TestMove: the change that carries the work and says so is its delivery, before and after it lands.
func TestMove(t *testing.T) {
	r := newRepo(t)
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "-b", "work")
	for _, args := range [][]string{{"alpha/01", "done"}, {"alpha/01", "verified"}, {"alpha/01", "better"}, {"alpha/09", "blocked"}, {"alpha/01"}, {"alpha/01", "implemented", "--pr", "x"}} {
		if code, out, errs := r.run(append([]string{"move"}, args...)...); code != Unchecked || r.git("status", "--porcelain") != "" {
			t.Errorf("%v: %d %s%s", args, code, out, errs)
		}
	}
	if code, out, errs := r.run("move", "alpha/01", "in-progress", "--why", "started"); code != Yes || !strings.Contains(out, "todo → in-progress") {
		t.Fatalf("%d %s%s", code, out, errs)
	}
	r.commit(worker, "start on it")

	if code, out, errs := r.run("move", "alpha/01", "implemented"); code != Yes || strings.Count(out, ".json") != 2 {
		t.Fatalf("%d %s%s", code, out, errs)
	}
	r.commit(worker, "say that it is done")
	if code, _, errs := r.run("--lint", "--base", "origin/main"); code != No || !strings.Contains(errs, "no-work") {
		t.Errorf("nothing was built: %d %s", code, errs)
	}
	r.write("src/01.txt", "done\n")
	r.commit(worker, "build it")
	if code, _, errs := r.run("--lint", "--base", "origin/main"); code != Yes {
		t.Errorf("the work came with it: %d %s", code, errs)
	}

	r.git("checkout", "-q", "main")
	r.identity(checker)
	r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #7 from acme/work", "work")
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	if code, out, errs := r.run("reconcile", "--apply", "--json"); code != Yes || strings.Contains(out, "alpha/01") || r.git("status", "--porcelain", "docs/streams/alpha/records") != "" {
		t.Errorf("a second delivery: %d %s%s", code, out, errs)
	}
	if code, out, _ := r.run("move", "alpha/01", "implemented"); code != Yes || !strings.Contains(out, "already") {
		t.Errorf("%d %s", code, out)
	}
}

// TestRowRead: half an answer must not look like one to a check that tests for any output.
func TestRowRead(t *testing.T) {
	r := newRepo(t)
	f := &tree.Forge{At: clock, Issues: map[int]*tree.Issue{
		4: {Number: 4, Comments: []tree.Comment{{Author: fact.Actor{Login: "ann"}, Body: "secret approve x", At: clock}, {Author: fact.Actor{Login: "eve"}, Body: "no", At: clock}}},
		5: {Number: 5, Comments: []tree.Comment{}}, 6: {Number: 6}}}
	raw, err := forge.Encode("o/r", f)
	if err != nil {
		t.Fatal(err)
	}
	r.write("forge.json", string(raw))
	ann := `{"repo":"o/r","number":4,"authorLogin":"ann","createdAt":"2030-01-02T03:04:05Z"}` + "\n"
	for args, want := range map[string]string{
		"comments --issue o/r#4 --body-contains approve": ann, "comments --issue o/r#5": "", "comments --issue o/r#5 --issue o/r#4 --body-contains approve": ann,
		"comments --issue o/r#4 --issue o/r#6": "!", "comments --issue o/r#4 --issue o/r#7": "!", "comments --issue x/y#4": "!", "comments --issue --help#4": "!",
		"comments": "!", "post --issue o/r#4": "!", "comments --issue o/r#0": "!",
	} {
		code, out, errs := r.run(append([]string{"rowread", "--forge-snapshot", filepath.Join(r.dir, "forge.json")}, strings.Fields(args)...)...)
		if want == "!" && (code != Unchecked || out != "") || want != "!" && (code != Yes || out != want) {
			t.Errorf("%s: %d %q %s", args, code, out, errs)
		}
	}
}

type broken struct{ err error }

func (b broken) Write([]byte) (int, error) { return 0, b.err }

// TestACutOffAnswerIsNoAnswer: a full disk must not turn into exit 0.
func TestACutOffAnswerIsNoAnswer(t *testing.T) {
	r := newRepo(t)
	for _, args := range [][]string{{"help"}, {"rules"}, {"decisions"}, {"export"}, {"--next-up", "--json"}} {
		var errs strings.Builder
		c := &Call{Version: "v9", Ctx: t.Context(), In: strings.NewReader(""), Out: broken{errors.New("no space")}, Err: &errs, Env: os.Environ(), Now: clock}
		if code := c.Do(append(args, "--root", r.dir)); code != Unchecked || !strings.Contains(errs.String(), "no space") {
			t.Errorf("%v: exit %d, %s", args, code, errs.String())
		}
	}
}

const riskAnswers = "--regulatory no --customer no --irreversible no --sensitive-data "

func TestNewBrief(t *testing.T) {
	r := newRepo(t)
	r.run("regen", "--readmes")
	r.commit(worker, "the first table")
	ask := func(more string) []string {
		return append([]string{"newbrief", "--stream", "alpha", "--title", "The third part", "--effort", "S", "--offline"}, strings.Fields(more)...)
	}
	if code, out, errs := r.run(ask(riskAnswers + "yes --depends alpha/02 --dry-run")...); code != Yes || !strings.Contains(out, "gate: human") || r.git("status", "--porcelain") != "" {
		t.Fatalf("dry run: %d %s%s", code, out, errs)
	}
	for _, bad := range []string{"", riskAnswers, riskAnswers + "no --gate model", riskAnswers + "no --depends alpha/77", riskAnswers + "no --number 02"} {
		if code, _, errs := r.run(ask(bad)...); code != Unchecked || errs == "" || r.git("status", "--porcelain") != "" {
			t.Errorf("%q: exit %d, %s", bad, code, errs)
		}
	}
	if code, out, errs := r.run(ask(riskAnswers + "no --depends alpha/02")...); code != Yes {
		t.Fatalf("%d %s%s", code, out, errs)
	}
	if code, out, errs := r.run("lint"); code != Yes {
		t.Errorf("lint refuses the new brief: %d %s%s", code, out, errs)
	}
	if _, out, _ := r.run("--eligibility"); !strings.Contains(out, "alpha/03  held  held by alpha/02") {
		t.Errorf("the board does not have it: %s", out)
	}
	if !strings.Contains(r.read("docs/streams/alpha/brief-02-two.md"), "alpha/03") {
		t.Error("the brief it depends on does not point back")
	}
}

// TestPutIsAllOrNothing: the second file cannot be written, so the first goes back.
func TestPutIsAllOrNothing(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "z"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := put(dir, tree.Files{"a": []byte("new"), "b": []byte("new"), "z": []byte("a directory is here")}); err == nil {
		t.Fatal("a directory was replaced")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a")); string(got) != "old" {
		t.Errorf("a is %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "b")); err == nil {
		t.Error("b was left behind")
	}
}

// TestNoStateChangesWhileLintHasAProblem: neither the board nor a state is written, and the run a
// verifier made is kept.
func TestNoStateChangesWhileLintHasAProblem(t *testing.T) {
	for _, broken := range []bool{false, true} {
		r := newRepo(t)
		r.write("src/01.txt", "done\n")
		if broken {
			r.write("docs/streams/alpha/brief-02-two.md", brief("02", "depends: [alpha/77]\n"))
		}
		r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
		for _, args := range [][]string{{"reconcile", "--apply"}, {"--write-and-record"}, {"--record"}} {
			before := r.git("status", "--porcelain")
			code, out, errs := r.run(args...)
			if (code == Yes) == broken {
				t.Errorf("broken %v, %v: exit %d\n%s%s", broken, args, code, out, errs)
			}
			if broken && r.git("status", "--porcelain") != before {
				t.Errorf("%v wrote something", args)
			}
		}
		if code, out, errs := r.run("verifyrun", "alpha/02", "--sandbox", "none"); !strings.Contains(out, "record: ") {
			t.Errorf("broken %v: the run was lost: %d %s%s", broken, code, out, errs)
		}
	}
}

func TestWhoARunIsFor(t *testing.T) {
	r := newRepo(t)
	t.Setenv("ASSAY_HUMAN_LOGIN_MAP", "")
	r2 := func(args ...string) (int, string, string) {
		return r.run(append([]string{"verifyrun", "alpha/01", "--sandbox", "none"}, args...)...)
	}
	if code, out, errs := r2("--for", "ann"); code != Unchecked || strings.Contains(out, "record:") || !strings.Contains(errs, "nobody in the roster") {
		t.Errorf("without a roster: %d %s%s", code, out, errs)
	}
	home, _ := os.UserHomeDir()
	at := filepath.Join(home, ".config/assay/roster.env")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("ASSAY_BLESS_LOGIN=ann-gh:5\nASSAY_TRUSTED_LOGINS=ann-gh:5\nASSAY_HUMAN_LOGIN_MAP=ann:ann-gh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ args, want string }{
		{"--for ann", `"for":"ann"`}, {"--for ANN-GH", `"for":"ann-gh"`}, {"--for eve", ""}, {"--for=", ""}, {"", "none"},
	} {
		_, out, errs := r2(strings.Fields(c.args)...)
		_, name, ok := strings.Cut(out, "record: ")
		name, _, _ = strings.Cut(name, "\n")
		if ok != (c.want != "") {
			t.Fatalf("%q: %s%s", c.args, out, errs)
		}
		if !ok {
			continue
		}
		text := strings.ReplaceAll(r.read(name), " ", "")
		if c.want == "none" && strings.Contains(text, `"for"`) || c.want != "none" && !strings.Contains(text, c.want) {
			t.Errorf("%q: %s", c.args, text)
		}
	}
}

// What the gate asks of a run is in it without a flag, and what is missing is said before it starts.
func TestARunHasWhatTheGateAsks(t *testing.T) {
	if err := (runner.Netns{}).Ready(context.Background()); err != nil {
		t.Skip("no sandbox here:", err)
	}
	r := newRepo(t)
	path := "docs/streams/alpha/brief-01-one.md"
	r.write(path, strings.Replace(r.read(path), "customer: no", "customer: yes", 1))
	r.commit(worker, "a brief with a risk")
	r.identity(checker)
	if _, out, errs := r.run("verifyrun", "alpha/01"); !strings.Contains(out, "record: ") || !strings.Contains(errs, "--delivering-commit") {
		t.Errorf("nothing delivered it: %s%s", out, errs)
	}
	if code, out, _ := r.run("verifyrun", "alpha/01", "--fail-first"); code != Unchecked || strings.Contains(out, "record: ") {
		t.Errorf("--fail-first without a delivery: %d %s", code, out)
	}
	r.git("checkout", "-q", "--", "docs")
	r.git("clean", "-fdq", "docs")
	r.write("src/01.txt", "done\n")
	r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
	r.run("reconcile", "--apply")
	r.commit(worker, "record the delivery")
	r.identity(checker)
	code, out, errs := r.run("verifyrun", "alpha/01")
	_, name, _ := strings.Cut(out, "record: ")
	name, _, _ = strings.Cut(name, "\n")
	if text := strings.ReplaceAll(r.read(name), " ", ""); code != Yes || !strings.Contains(text, `"base":"fail"`) {
		t.Errorf("%d %s%s%s", code, out, errs, text)
	}
	if !strings.Contains(errs, "ASSAY_TIER") || strings.Contains(errs, "user.email") {
		t.Errorf("said beforehand: %s", errs)
	}
	for mail, want := range map[string]string{worker: "would commit as", "somebody@example.org": "names no forge account"} {
		r.git("config", "user.email", mail)
		if _, _, errs := r.run("verifyrun", "alpha/01", "--dry-run"); !strings.Contains(errs, want) || !strings.Contains(errs, "user.email '"+checker[:2]) {
			t.Errorf("%s: %s", mail, errs)
		}
	}
}
