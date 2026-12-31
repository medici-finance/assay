package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/internal/sandboxtest"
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

// releasedFlags is every flag of each command the last release had, from its own help and its source.
const releasedFlags = `brief: root json text check-verified check-attribution
	conform: emit-schema root schema
	evidenceverdict: after before brief-path root verdict
	human-name: login
	init: dry-run forge root
	lint: check root
	mergecheck: base fetch head probe root
	migrate: dry-run root
	milestone-report: as-of milestone root tz
	newbrief: customer depends dry-run effort gate interactive irreversible number offline reader-caps regulatory requires-milestone root schema sensitive-data shell stream title verify-command
	preview-stamps: base-ref root
	reconcile: apply backfill json offline regenerate repo report root token-file
	regen: check-generated offline readmes repo root token-file
	rowread: issue body-contains
	shardcheck: brief root shard
	verify-gate-close: dry-run ref root
	verifyclosure: brief root
	verifyflip: brief dry-run plan-outcome root runner sha
	verifyrun: acceptance-forge acceptance-record admission-receipt base base-log bracket-digest brief check ci ci-workflow-token close-bracket container-image-digest credit delivering-commit dry-run env-file fail-first git-history history-out history-pack in-container input-root kubernetes-observation module-cache open-bracket out register-commit root roster-copy rows rule51 sandbox service-lane source source-acceptance timeout witness
	withdrawal-audit: prs root`

// TestWhatWritesTakesNoUnknownFlag: a caller that adds a flag of another command may believe that
// this one only reads.
func TestWhatWritesTakesNoUnknownFlag(t *testing.T) {
	r := newRepo(t)
	r.commit(worker, "start")
	writes := 0
	for _, x := range commands() {
		if !x.Write {
			continue
		}
		writes++
		spelled := [][]string{{x.Name}}
		if x.Flag != "" {
			spelled = append(spelled, []string{"--" + x.Flag})
		}
		if x.Name == "board" {
			spelled = append(spelled, nil)
		}
		for _, args := range spelled {
			for _, extra := range []string{"--json", "--weekly"} {
				if slices.Contains(strings.Fields(x.Takes), extra[2:]) {
					continue
				}
				code, out, errs := r.run(append(args, extra)...)
				if code != Unchecked || out != "" || !strings.Contains(errs, extra) || strings.Contains(errs, "NOTICE") || r.git("status", "--porcelain") != "" {
					t.Errorf("%v %s: exit %d, %q %q, changed %q", args, extra, code, out, errs, r.git("status", "--porcelain"))
				}
				if extra == "--json" && strings.HasPrefix(x.Doc+"write STATUS.md", "write STATUS.md") && !strings.Contains(errs, "statusgen export") {
					t.Errorf("%v names nothing that reads: %s", args, errs)
				}
			}
		}
	}
	if writes != 19 {
		t.Errorf("%d commands write, want 19", writes)
	}
	if code, _, errs := r.run(); code != Yes || r.git("status", "--porcelain") == "" {
		t.Errorf("alone it no longer writes: %d %s", code, errs)
	}
}

// TestTheVersionStandsBesideAFailure: two runners with two versions may disagree, and then the log
// of the red one must say which it is.
func TestTheVersionStandsBesideAFailure(t *testing.T) {
	r := newRepo(t)
	r.commit(worker, "start")
	if _, out, errs := r.run("--lint"); strings.Contains(out+errs, "rules of statusgen") {
		t.Errorf("a pass needs no version: %s%s", out, errs)
	}
	r.write("docs/streams/alpha/brief-01-one.md", strings.Replace(brief("01", ""), "effort: S", "effort: huge", 1))
	if code, out, errs := r.run("--lint"); code != No || !strings.Contains(errs, "rules of statusgen") {
		t.Errorf("exit %d without the version: %s%s", code, out, errs)
	}
}

// TestEveryReleasedFlag: a flag of a command that is still there works, or says what replaced it.
func TestEveryReleasedFlag(t *testing.T) {
	r := newRepo(t)
	for line := range strings.Lines(releasedFlags) {
		name, flags, _ := strings.Cut(strings.TrimSpace(line), ": ")
		for f := range strings.FieldsSeq(flags) {
			code, out, errs := r.run(name, "--"+f+"=true")
			if why := swapped(name, f); why != "" {
				if code != Unchecked || out != "" || !strings.Contains(errs, "--"+f+" "+why) {
					t.Errorf("%s --%s: exit %d, %q %q", name, f, code, out, errs)
				}
			} else if strings.Contains(errs, "not defined") || strings.Contains(errs, "does not take") {
				t.Errorf("%s --%s: %s", name, f, errs)
			}
		}
	}
	for _, args := range [][]string{{"--lint", "--pr", "7"}, {"lint", "--pr", "7"}, {"--corroborate", "--pr", "7"}, {"--decision-gate", "--pr", "7"}} {
		if _, _, errs := r.run(args...); strings.Contains(errs, "no effect") || strings.Contains(errs, "does not take") {
			t.Errorf("%v judges a change, so it reads the text of its pull request: %s", args, errs)
		}
	}
	if _, _, errs := r.run("lint", "--witness=x"); !strings.Contains(errs, "not defined") {
		t.Errorf("a flag of another command: %s", errs)
	}
	if code, _, errs := r.run("lint", "--check", "citation-alias-resolution"); code != Unchecked || !strings.Contains(errs, swapped(onRule, "citation-alias-resolution")) {
		t.Errorf("a rule that is gone: %d %s", code, errs)
	}
	var out, errs strings.Builder
	c := &Call{Version: "v9", Ctx: context.Background(), Out: &out, Err: &errs, Env: []string{"ASSAY_SIBLING_MERGE=1"}}
	what := strings.TrimPrefix(swapped(onEnv, "ASSAY_SIBLING_MERGE"), "is gone: ")
	if code := c.Do([]string{"version"}); code != Yes || what == "" || !strings.Contains(errs.String(), "NOTICE: ASSAY_SIBLING_MERGE is set and nothing reads it: "+what) {
		t.Errorf("a variable that is gone: %d %s", code, &errs)
	}
}

// TestLintNamesOldAnchors: the job file of a GitLab repository keeps its own copy of two scripts. Lint
// and init say that one is not this release's, and neither stops for it.
func TestLintNamesOldAnchors(t *testing.T) {
	r := newRepo(t)
	const file = ".gitlab-ci.yml"
	if code, out, errs := r.run("init", "--forge", "gitlab"); code != Yes || strings.Contains(out+errs, "STALE") {
		t.Fatalf("init: exit %d: %s%s", code, out, errs)
	}
	was, _, errs := r.run("lint")
	if strings.Contains(errs, "gitlab-anchors") {
		t.Errorf("a fresh file: %s", errs)
	}
	good, err := os.ReadFile(filepath.Join(r.dir, file))
	if err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(string(good), "pushcred_push() {", "pushcred_push() { :;", 1)
	r.write(file, old)
	if code, _, errs := r.run("lint"); code != was || !strings.Contains(errs, "NOTICE: "+file+": the embedded .statusgen-pushcred anchor differs") || !strings.Contains(errs, "statusgen migrate gitlab-anchors --root .") {
		t.Errorf("an old script: exit %d, before %d: %s", code, was, errs)
	}
	if _, out, errs := r.run("init", "--forge", "gitlab"); !strings.Contains(out+errs, "its embedded .statusgen-pushcred anchor differs") {
		t.Errorf("init does not name it: %s%s", out, errs)
	}
	if kept, _ := os.ReadFile(filepath.Join(r.dir, file)); string(kept) != old {
		t.Error("the file was changed")
	}
}

// TestLintSeesTheIgnoredBoard: git would refuse the board job, and lint says so before the merge.
func TestLintSeesTheIgnoredBoard(t *testing.T) {
	r := newRepo(t)
	if _, _, errs := r.run("lint"); strings.Contains(errs, "board-ignored") {
		t.Errorf("nothing is ignored: %s", errs)
	}
	r.git("rm", "-q", "--cached", "--ignore-unmatch", "STATUS.md")
	r.write(".gitignore", "STATUS.md\n")
	if code, _, errs := r.run("lint"); code != No || !strings.Contains(errs, "PROBLEM: the board job could not commit: STATUS.md is ignored by .gitignore:1") {
		t.Errorf("exit %d: %s", code, errs)
	}
}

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
		if x.in != "" {
			continue
		}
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
	if code, out, errs := r.run("--verify-issues"); code != Yes || strings.Contains(out, "verification-handoff/03") {
		t.Fatalf("this history does not hold the work, so no yes finishes the brief: %d %s%s", code, out, errs)
	}
	at, err := tree.Load(context.Background(), tree.Options{Root: r.dir, Now: time.Now(), Base: "HEAD"})
	if err != nil {
		t.Fatal(err)
	}
	list := cards.Plan(at, cards.Acceptance, "", ready{gate.New(at)})
	i := slices.IndexFunc(list, func(c cards.Card) bool { return strings.Contains(c.Marker, "verification-handoff/03") })
	if i < 0 {
		t.Fatal("no card")
	}
	if n := len(held[0].Holds); n != 6 {
		t.Fatalf("%d remarks", n)
	}
	for _, h := range held[0].Holds {
		if !strings.Contains(list[i].Body, h.ID) || !strings.Contains(list[i].Body, strings.TrimSuffix(h.Why, ".")) {
			t.Errorf("%s is not on the card:\n%s", h.ID, list[i].Body)
		}
	}
	if again := cards.Plan(at, cards.Acceptance, list[i].Body, ready{gate.New(at)}); len(again) != len(list)-1 {
		t.Error("the card is raised twice")
	}
}

// ready takes every brief for one that only waits for a yes.
type ready struct{ *gate.Gate }

func (ready) YesFinishes(*tree.Brief) bool { return true }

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
		4: {Number: 4, Comments: tree.Read(tree.Comment{Author: fact.Actor{Login: "ann"}, Body: "secret approve x", At: clock}, tree.Comment{Author: fact.Actor{Login: "eve"}, Body: "no", At: clock})},
		5: {Number: 5, Comments: tree.Read[tree.Comment]()}, 6: {Number: 6}}}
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

// TestLanding: the lint of a commit that adds records names the briefs that must not land with it.
func TestLanding(t *testing.T) {
	const at = "docs/streams/alpha/"
	const beta = "docs/streams/beta/"
	broken := "depends: [\"alpha/77\\nalpha/01: forged\"]\n"
	edit := func(p, from, to string) func(repo) {
		return func(r repo) {
			was := r.read(p)
			if r.write(p, strings.Replace(was, from, to, 1)); r.read(p) == was {
				t.Fatalf("%s has no %q", p, from)
			}
		}
	}
	first := func(r repo) string {
		return strings.Fields(r.git("ls-files", at+"records/01/*.json"))[0]
	}
	byHand := func(r repo) {
		r.write(beta+"README.md", "---\nstream: beta\ntitle: Beta\nserves: app\nstatus: active\npriority: P1\nrepo: acme/app\n---\n# Beta\n"+
			"\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [One](brief-01-one.md) | 1 | S | todo | — | — |\n| 02 | [Two](brief-02-two.md) | 2 | S | in-progress | — | — |\n")
		for _, n := range []string{"01-one", "02-two"} {
			r.write(beta+"brief-"+n+".md", strings.Replace(brief(n[:2], "depends: []\n"), "app:alpha", "app:beta", 1))
		}
	}
	done := edit(beta+"README.md", "| S | todo |", "| S | done |")
	for _, c := range []struct {
		what    string
		main    func(repo) // before the commit that is judged
		do      func(repo) // in it
		code    int
		leave   []string
		refused bool
	}{
		{what: "nothing"},
		{what: "the second", main: func(r repo) { r.write(at+"brief-02-two.md", brief("02", broken)) }, code: No, leave: []string{"alpha/02"}},
		{what: "a third brief", main: func(r repo) { r.write(at+"brief-03-three.md", brief("03", broken)) }},
		{what: "their stream", main: edit(at+"README.md", "priority: P1", "priority: soon"), code: No, leave: []string{"alpha/02"}},
		{what: "nobody knows whom", main: func(r repo) {
			r.write("docs/streams/findings/F-about-something.md", "---\nid: F-about-something\naffects: [gone/02]\nresolved: false\n---\n")
		}, code: No, refused: true},
		{what: "a source", main: func(r repo) { r.write("docs/roadmap/drives/x.yaml", "items: [\n") }, code: No, refused: true},
		{what: "a record is gone", do: func(r repo) { r.git("rm", "-q", first(r)) }, code: No, refused: true},
		{what: "a record is moved", do: func(r repo) { r.git("mv", first(r), at+"records/02/moved.json") }, code: No, refused: true},
		{what: "a record is changed", do: func(r repo) { r.write(first(r), r.read(first(r))+"\n") }, code: No, refused: true},
		{what: "a check says true", do: edit(at+"brief-01-one.md", `run: "`, `run: "true # `), code: No, refused: true},
		{what: "a brief is better", do: edit(at+"brief-01-one.md", "title: ", "title: New "), code: No, refused: true},
		{what: "the board", do: func(r repo) { r.write("STATUS.md", "all is well\n") }, code: No, refused: true},
		{what: "a word in the README", do: edit(at+"README.md", "\n# ", "\nAll is well.\n# "), code: No, refused: true},
		{what: "a cell of the table", do: edit(at+"README.md", "| implemented |", "| done |"), code: No, refused: true},
		{what: "a record of nobody", do: func(r repo) { r.write(at+"records/09/x.json", "{}\n") }, code: No, refused: true},
		{what: "a file beside the records", do: func(r repo) { r.write(at+"records/02/x.txt", "\n") }, code: No, refused: true},
		{what: "a table by hand", main: byHand},
		{what: "a table by hand says done", main: byHand, do: done, code: No, leave: []string{"beta/01"}},
		{what: "its other brief goes with it", main: byHand, do: func(r repo) {
			done(r)
			edit(beta+"README.md", "| in-progress |", "| implemented |")(r)
		}, code: No, leave: []string{"beta/01", "beta/02"}},
		{what: "a table by hand goes back", main: byHand, do: edit(beta+"README.md", "| in-progress |", "| todo |"), code: No, refused: true},
		{what: "a table by hand says anything", main: byHand, do: edit(beta+"README.md", "| in-progress |", "| all is well |"), code: No, refused: true},
		{what: "a table by hand names a verifier alone", main: byHand, do: edit(beta+"README.md", "| in-progress | — |", "| in-progress | 2030-01-01 human:ada |"), code: No, refused: true},
		{what: "a table by hand says done, and more", main: byHand, do: func(r repo) {
			done(r)
			edit(beta+"README.md", "| 2 | S | in-progress |", "| 2 | L | in-progress |")(r)
		}, code: No, refused: true},
	} {
		r := newRepo(t)
		if c.main == nil {
			c.main = func(repo) {}
		}
		if c.do == nil {
			c.do = func(repo) {}
		}
		record := func(n string) {
			r.write("src/"+n+".txt", "done\n")
			r.commit(worker, "add it (#"+n[1:]+")\n\nBrief: alpha/"+n)
			if code, out, errs := r.run("reconcile", "--apply"); code != Yes || strings.Contains(out, "held") {
				t.Fatalf("%s: %d\n%s%s", c.what, code, out, errs)
			}
		}
		record("01")
		r.commit(worker, "the first")
		record("02")
		r.git("stash", "push", "-q", "--include-untracked")
		c.main(r)
		r.commit(worker, "a mistake")
		base := strings.TrimSpace(r.git("rev-parse", "HEAD"))
		r.git("stash", "pop", "-q")
		r.run("regen", "--readmes")
		c.do(r)
		r.commit(worker, "land them")
		code, out, errs := r.run("--lint", "--base", base, "--landing", "--json")
		var got []struct {
			Landing struct {
				LeaveOut []string
				Refused  string
			}
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 1 {
			t.Fatalf("%s: %v\n%s%s", c.what, err, out, errs)
		}
		if l := got[0].Landing; code != c.code || !slices.Equal(l.LeaveOut, c.leave) || (l.Refused != "") != c.refused {
			t.Errorf("%s: exit %d, %+v; want %d, %v, refused: %v\n%s", c.what, code, l, c.code, c.leave, c.refused, errs)
		}
		if strings.Contains(errs, "\nalpha/01: forged") {
			t.Errorf("%s: a brief wrote a line of its own:\n%s", c.what, errs)
		}
	}
}

// TestAProblemStopsWhatItIsAbout: a problem of a brief keeps its state where it is and nobody else's. The
// board is written and marks that brief, unless it may be any brief or a source could not be read. The run a verifier made is kept.
func TestAProblemStopsWhatItIsAbout(t *testing.T) {
	const at = "docs/streams/alpha/"
	broken := "depends: [alpha/77]\n"
	for _, c := range []struct {
		what     string
		do       func(repo)
		one, two bool // may move
		unread   bool // so no board is written
	}{
		{what: "nothing", do: func(repo) {}, one: true, two: true},
		{what: "the second", do: func(r repo) { r.write(at+"brief-02-two.md", brief("02", broken)) }, one: true},
		{what: "the first", do: func(r repo) { r.write(at+"brief-01-one.md", brief("01", broken)) }, two: true},
		{what: "both", do: func(r repo) {
			r.write(at+"brief-01-one.md", brief("01", broken))
			r.write(at+"brief-02-two.md", brief("02", broken))
		}},
		{what: "a third brief", do: func(r repo) { r.write(at+"brief-03-three.md", brief("03", broken)) }, one: true, two: true},
		{what: "their stream", do: func(r repo) {
			r.write(at+"README.md", strings.Replace(r.read(at+"README.md"), "priority: P1", "priority: soon", 1))
		}},
		{what: "a finding against the first that cannot be told from others", do: func(r repo) { r.write("docs/streams/findings/F-broken-in-two.md", "---\naffects: [\n") }, unread: true},
		{what: "a finding against the second", do: func(r repo) {
			r.write("docs/streams/findings/F-not-a-full-entry.md", "---\nid: F-not-a-full-entry\naffects: [alpha/02]\nresolved: false\n---\n")
		}, one: true},
		{what: "a finding against nobody knows whom", do: func(r repo) {
			r.write("docs/streams/findings/F-about-something.md", "---\nid: F-about-something\naffects: [gone/02]\nresolved: false\n---\n")
		}, unread: true},
		{what: "a drive", do: func(r repo) { r.write("docs/roadmap/drives/x.yaml", "items: [\n") }, one: true, two: true, unread: true},
	} {
		r := newRepo(t)
		r.write("src/01.txt", "done\n")
		r.commit(worker, "add it (#7)\n\nBrief: alpha/01")
		r.write("src/02.txt", "done\n")
		c.do(r)
		r.commit(worker, "add more (#8)\n\nBrief: alpha/02")
		code, out, errs := r.run("reconcile", "--apply")
		if code != Yes {
			t.Errorf("%s: %d\n%s%s", c.what, code, out, errs)
		}
		for id, moves := range map[string]bool{"alpha/01": c.one, "alpha/02": c.two} {
			recorded := strings.Contains(r.git("status", "--porcelain", "-uall"), at+"records/"+id[6:]+"/")
			if recorded != moves || strings.Contains(out, id+" held: ") == moves {
				t.Errorf("%s: %s moved: %v, want %v\n%s%s", c.what, id, recorded, moves, out, errs)
			}
		}
		if (c.one || c.two) && c.what != "nothing" && !strings.Contains(errs, "stops nothing here") {
			t.Errorf("%s: the problem is not shown: %s", c.what, errs)
		}
		for _, args := range [][]string{{"--write-and-record"}, {"--record"}, {"board", "--check"}} {
			before := r.git("status", "--porcelain")
			if code, out, errs := r.run(args...); (code == Yes) == c.unread || (c.what == "nothing") == strings.Contains(errs, "PROBLEM: ") {
				t.Errorf("%s, %v: exit %d\n%s%s", c.what, args, code, out, errs)
			}
			if c.unread && r.git("status", "--porcelain") != before {
				t.Errorf("%s, %v wrote something", c.what, args)
			}
		}
		text, list, listed := strings.Cut(r.read("STATUS.md"), "\n## Problems (")
		if !c.unread && listed != (c.what != "nothing") {
			t.Errorf("%s: the list of problems: %s", c.what, list)
		}
		rows := regexp.MustCompile(`(?m)^\| alpha(?: \| |/)(0[12])\b[^|]*\|.*`).FindAllStringSubmatch(text, -1)
		if len(rows) == 0 && !c.unread {
			t.Errorf("%s: a brief has no row:\n%s", c.what, text)
		}
		for _, row := range rows {
			free := map[string]bool{"01": c.one, "02": c.two}[row[1]]
			if strings.Contains(row[0], " [problem] |") == free {
				t.Errorf("%s: %s may go on: %v, and its row is %s", c.what, row[1], free, row[0])
			}
			if strings.Contains(row[0], "implemented") != free {
				t.Errorf("%s: the row does not say what is recorded: %s", c.what, row[0])
			}
		}
		if code, out, errs := r.run("verifyrun", "alpha/02", "--sandbox", "none"); !strings.Contains(out, "record: ") {
			t.Errorf("%s: the run was lost: %d %s%s", c.what, code, out, errs)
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
		{"--for ann", `"for":"ann"`}, {"--for ANN-GH", `"for":"ann"`}, {"--for eve", ""}, {"--for=", ""}, {"", `"for":"ann"`},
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
		if !strings.Contains(text, c.want) {
			t.Errorf("%q: %s", c.args, text)
		}
	}
}

// What the gate asks of a run is in it without a flag, and what is missing is said before it starts.
func TestARunHasWhatTheGateAsks(t *testing.T) {
	sandboxtest.Need(t, runner.Netns{}.Ready)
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

// Of several deliveries the run says which one it takes, and it takes the one that is named.
// regression: #10454
func TestTwoDeliveries(t *testing.T) {
	r := newRepo(t)
	path := "docs/streams/alpha/brief-01-one.md"
	r.write(path, strings.Replace(r.read(path), "customer: no", "customer: yes", 1))
	r.commit(worker, "a brief with a risk")
	verify := func(args ...string) (record, errs string) {
		t.Helper()
		r.identity(checker)
		_, out, errs := r.run(append([]string{"verifyrun", "alpha/01", "--sandbox", "none"}, args...)...)
		_, name, ok := strings.Cut(out, "record: ")
		if !ok {
			t.Fatalf("%v: no record: %s%s", args, out, errs)
		}
		name, _, _ = strings.Cut(name, "\n")
		return strings.ReplaceAll(r.read(name), " ", ""), errs
	}
	deliver := func(text, pr string) (commit, before string) {
		r.write("src/01.txt", text)
		commit = r.commit(worker, "add it (#"+pr+")\n\nBrief: alpha/01")
		r.run("reconcile", "--apply")
		r.commit(worker, "record the delivery")
		return commit, r.git("rev-parse", commit+"^1")
	}
	first, before := deliver("done\n", "7")
	if _, errs := verify(); strings.Contains(errs, "deliveries of") {
		t.Errorf("there is nothing to choose: %s", errs)
	}
	last, between := deliver("done again\n", "8")
	text, errs := verify()
	for _, want := range []string{"2 deliveries of alpha/01", first + " (#7)", last + " (#8), which is used", "--delivering-commit"} {
		if !strings.Contains(errs, want) {
			t.Errorf("not said: %q in %s", want, errs)
		}
	}
	if strings.Contains(errs, "(#7), which is used") || !strings.Contains(text, `"base_commit":"`+between) {
		t.Errorf("not the latest: %s%s", errs, text)
	}
	text, errs = verify("--delivering-commit", first)
	if strings.Contains(errs, "deliveries of") || !strings.Contains(text, `"base_commit":"`+before) {
		t.Errorf("not the one that was named: %s%s", errs, text)
	}
}

// In a home that is not converted the evidence is a table, and the name in it proves nothing: who
// committed the lines does.
func TestWhoWroteTheEvidenceDown(t *testing.T) {
	const readme, page = "docs/streams/vf/README.md", "docs/streams/vf/brief-01-check.md"
	for name, c := range map[string]struct {
		by, roster string
		plain, who int
	}{
		"the verifier":      {checker, "verifier=checker:22,worker=worker:11", Yes, Yes},
		"the worker":        {worker, "verifier=checker:22,worker=worker:11", No, No},
		"nobody known":      {"33+eve@users.noreply." + "github.com", "verifier=checker:22,worker=worker:11", Yes, No},
		"its name only":     {"44+checker[bot]@users.noreply." + "github.com", "verifier=checker:22,worker=worker:11", Yes, No},
		"no account":        {"checker@example.org", "verifier=checker:22,worker=worker:11", Unchecked, Unchecked},
		"no verifier there": {checker, "worker=worker:11", Yes, Unchecked},
		"a mapped person":   {"5+ann-gh@users.noreply." + "github.com", "verifier=checker:22,worker=worker:11", Yes, Yes},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			r.git("rm", "-rq", "docs/streams/alpha")
			row := func(state, verified string) {
				r.write(readme, "---\nstream: vf\nstatus: active\npriority: P1\ntrack: platform\nrepo: acme/app\n---\n\n# VF\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [check](brief-01-check.md) | 0 | S | "+state+" | "+verified+" | — |\n")
			}
			text := "---\nbrief: vf/01\ntitle: Check\nwave: 0\ndepends: []\nunblocks: []\neffort: S\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: brief-v1\nauthored: 2029-09-22 by worker[bot]\nsources: [fixture]\n---\n\n# Check\n\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n\n## Evidence\n<!-- what was seen -->\n\n## Review\nGate: model.\n"
			row("implemented", "—")
			r.write(page, text)
			r.write("src/vf.txt", "done\n")
			work := r.commit(worker, "vf/01: the work (#7)\n\nBrief: vf/01")
			at := work[:12]
			row("verified", "2029-09-23 checker[bot] @ "+at)
			r.write(page, strings.Replace(text, "seen -->\n", "seen -->\n\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `true` | pass | sha256:abcdef012345 | 2029-09-23 | checker[bot] @ "+at+" |\n\n**VERIFY: PASS**\n", 1))
			r.commit(c.by, "vf/01: the evidence")
			at = filepath.Join(os.Getenv("HOME"), ".config/assay/roster.env")
			if err := os.WriteFile(at, []byte("ASSAY_BLESS_LOGIN=ann-gh:5\nASSAY_TRUSTED_LOGINS=ann-gh:5\nASSAY_HUMAN_LOGIN_MAP=ann:ann-gh\nASSAY_TRUSTED_BOT_SLUGS="+c.roster+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			f := r.merged(work)
			f.PRs[7].Briefs = []fact.ID{"vf/01"}
			file := r.snapshot(f)
			if code, _, errs := r.run("brief", "vf/01", "--json", "--check-verified"); code == Yes {
				t.Errorf("without the forge: %d %s", code, errs)
			}
			if code, _, errs := r.run("brief", "vf/01", "--json", "--check-verified", "--forge-snapshot", file); code != c.plain {
				t.Errorf("without the question: %d, want %d: %s", code, c.plain, errs)
			}
			if code, _, errs := r.run("brief", "vf/01", "--json", "--check-verified", "--check-attribution", "--forge-snapshot", file); code != c.who {
				t.Errorf("%d, want %d: %s", code, c.who, errs)
			}
		})
	}
}

// A write that is about to land is judged as a commit on top of what it replaces. A base that the
// judged history does not hold would be swapped for an older one, and what it changes would be missed.
func TestAWriteIsJudgedOnTopOfItsBase(t *testing.T) {
	r := newRepo(t)
	page := "docs/streams/alpha/brief-01-one.md"
	old := r.git("rev-parse", "HEAD")
	r.write(page, strings.Replace(r.read(page), "customer: no", "customer: yes", 1))
	r.commit(worker, "a risk")
	head := r.git("rev-parse", "HEAD")
	base := r.git("commit-tree", old+"^{tree}", "-p", head, "-m", "what the write replaces")
	gone := r.git("commit-tree", head+"^{tree}", "-p", base, "-m", "the write")
	lost := r.git("commit-tree", old+"^{tree}", "-p", head, "-m", "a risk less")
	for _, c := range []struct {
		name, args string
		code       int
	}{
		{"nothing written", "--decision-gate-base HEAD", Yes},
		{"the base is beside it", "--decision-gate-base " + base, Unchecked},
		{"the write is on the base", "--decision-gate-base " + base + " --rev " + gone, Yes},
		{"the write takes a risk away", "--decision-gate-base HEAD --rev " + lost, No},
		{"no such base", "--decision-gate-base none", Unchecked},
	} {
		if code, out, errs := r.run(append([]string{"--decision-gate"}, strings.Fields(c.args)...)...); code != c.code || strings.Contains(out, "clean:") != (code == Yes) {
			t.Errorf("%s: %d, want %d: %s%s", c.name, code, c.code, out, errs)
		}
	}
}

// TestEveryLineOfARunHasAWriter: a pass that landed under the verifier's name is no pass while the
// one who did the work wrote its verdict, or the outcome record that belongs to it.
func TestEveryLineOfARunHasAWriter(t *testing.T) {
	const page, log = "docs/streams/vf/brief-01-check.md", "docs/streams/verify-outcomes.jsonl"
	for name, c := range map[string]struct {
		verdict, outcome string
		code             int
	}{
		"the verifier wrote all of it": {checker, checker, Yes},
		"the worker wrote the verdict": {worker, checker, No},
		"the worker wrote the outcome": {checker, worker, No},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			t.Setenv("ASSAY_TRUSTED_BOT_SLUGS", "verifier=checker:22,worker=worker:11")
			r.git("rm", "-rq", "docs/streams/alpha")
			r.write("docs/streams/vf/README.md", "---\nstream: vf\nstatus: active\npriority: P1\ntrack: platform\nrepo: acme/app\n---\n\n# VF\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [check](brief-01-check.md) | 0 | S | verified | 2029-09-23 checker[bot] | — |\n")
			text := "---\nbrief: vf/01\ntitle: Check\nwave: 0\ndepends: []\nunblocks: []\neffort: S\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: brief-v1\nauthored: 2029-09-22 by worker[bot]\nsources: [fixture]\n---\n\n# Check\n\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n\n## Evidence\n"
			r.write(page, text)
			r.write("src/vf.txt", "done\n")
			work := r.commit(worker, "vf/01: the work (#7)\n\nBrief: vf/01")
			text += "\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `true` | pass | sha256:abcdef012345 | 2029-09-23 | checker[bot] @ " + work[:12] + " |\n"
			r.write(page, text)
			r.commit(checker, "the rows")
			r.write(page, text+"\n**VERIFY: PASS**\n")
			r.commit(c.verdict, "the verdict")
			r.write(log, `{"ts":"2029-09-23T10:00:00Z","brief":"vf/01","verifier":"checker[bot]","outcome":"verified","sha":"`+work+`"}`+"\n")
			r.commit(c.outcome, "the outcome")
			f := r.merged(work)
			f.PRs[7].Briefs = []fact.ID{"vf/01"}
			if code, _, errs := r.run("brief", "vf/01", "--json", "--check-verified", "--forge-snapshot", r.snapshot(f)); code != c.code {
				t.Errorf("%d, want %d: %s", code, c.code, errs)
			}
		})
	}
}

// TestAFailStaysOnThePage: whoever did the work cannot take the verifier's fail off a page, so that
// the pass before it counts again.
func TestAFailStaysOnThePage(t *testing.T) {
	const page = "docs/streams/vf/brief-01-check.md"
	for name, c := range map[string]struct {
		by   string
		how  string
		code int
	}{
		"nobody took it":                      {"", "", No},
		"the worker took it":                  {worker, "", No},
		"the worker hid it":                   {worker, "hide", Unchecked}, // which leaves the line in the file
		"the verifier took it":                {checker, "", Yes},
		"with the page under another name":    {worker, "rename", No},
		"and the page got another name later": {worker, "rename later", No},
		"the worker put it back in between":   {worker, "again", No},
		"from the table that has the pass":    {worker, "one table", No},
		"by nobody the forge was asked about": {checker, "unread", Unchecked},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			t.Setenv("ASSAY_TRUSTED_BOT_SLUGS", "verifier=checker:22,worker=worker:11")
			r.git("rm", "-rq", "docs/streams/alpha")
			r.write("docs/streams/vf/README.md", "---\nstream: vf\nstatus: active\npriority: P1\ntrack: platform\nrepo: acme/app\n---\n\n# VF\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [check](brief-01-check.md) | 0 | S | verified | 2029-09-23 checker[bot] | — |\n")
			text := "---\nbrief: vf/01\ntitle: Check\nwave: 0\ndepends: []\nunblocks: []\neffort: S\ngate: model\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nissues: []\nschema: brief-v1\nauthored: 2029-09-22 by worker[bot]\nsources: [fixture]\n---\n\n# Check\n\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n\n## Evidence\n"
			r.write(page, text)
			r.write("src/vf.txt", "done\n")
			work := r.commit(worker, "vf/01: the work (#7)\n\nBrief: vf/01")
			run := func(day, said, verdict string) string {
				return "\n### " + day + "\n\n| # | Command | Result | Output | Date | Runner |\n|---|---|---|---|---|---|\n| 1 | `true` | " + said + " | sha256:abcdef012345 | " + day + " | checker[bot] @ " + work[:12] + " |\n\n**VERIFY: " + verdict + "**\n"
			}
			text += run("2029-09-23", "pass", "PASS")
			r.write(page, text)
			r.commit(checker, "a pass")
			bad := run("2029-09-24", "fail exit=1", "FAIL")
			full := text + bad
			if c.how == "one table" {
				at := strings.Index(text, "| 1 | `true` | pass |")
				row, _, _ := strings.Cut(text[at:], "\n")
				full = text[:at] + strings.Replace(row, "| pass |", "| fail exit=1 |", 1) + "\n" + text[at:]
			}
			r.write(page, full)
			r.commit(checker, "a fail")
			move := func() {
				r.git("mv", page, strings.Replace(page, "check", "other", 1))
				r.git("rm", "-q", "--cached", "docs/streams/vf/README.md")
				raw, err := os.ReadFile(filepath.Join(r.dir, "docs/streams/vf/README.md"))
				if err != nil {
					t.Fatal(err)
				}
				r.write("docs/streams/vf/README.md", strings.Replace(string(raw), "brief-01-check", "brief-01-other", 1))
			}
			if c.by != "" {
				switch c.how {
				case "hide":
					text += "\n<!--" + bad + "-->\n"
				case "again":
					r.write(page, text)
					r.commit(c.by, "tidy up")
					r.write(page, full)
					r.commit(c.by, "put it back")
				}
				r.write(page, text)
				if c.how == "rename" {
					r.git("add", page)
					move()
				}
				r.commit(c.by, "tidy up")
				if c.how == "rename later" {
					move()
					r.commit(c.by, "a better name")
				}
			}
			f := r.merged(work)
			f.PRs[7].Briefs = []fact.ID{"vf/01"}
			file := r.snapshot(f)
			if c.how == "unread" {
				delete(f.Commits, r.git("rev-parse", "HEAD"))
				file = r.said(f)
			}
			for _, args := range [][]string{{"verifyclosure", "--brief", "vf/01"}, {"brief", "vf/01", "--json", "--check-verified"}} {
				if code, out, errs := r.run(append(args, "--forge-snapshot", file)...); code != c.code {
					t.Errorf("%s: %d, want %d: %s%s", args[0], code, c.code, out, errs)
				}
			}
			if c.by == worker && c.how != "rename later" {
				if code, _, errs := r.run("lint", "--base", "HEAD^", "--forge-snapshot", file); code == Yes || !strings.Contains(errs, "gate-result-erased") {
					t.Errorf("lint: %d %s", code, errs)
				}
			}
		})
	}
}

// The export of spec/intake-exit-v1.md is a record per line and then the count.
func TestIntakeHandoffsPrintsLines(t *testing.T) {
	r := newRepo(t)
	if code, out, errs := r.run("--intake-handoffs"); code != Unchecked || out != "" || !strings.Contains(errs, "could-not-check") {
		t.Errorf("no register: %d %q %q", code, out, errs)
	}
	raw, err := os.ReadFile("../../spec/intake-handoff-v1.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, _ := strings.Cut(string(raw), "## Record")
	table, _, _ = strings.Cut(table, "\n## ")
	var want []string
	for _, m := range regexp.MustCompile(`(?m)^\| ([a-z_]+) \|`).FindAllStringSubmatch(table, -1) {
		if m[1] != "verification" { // optional
			want = append(want, m[1])
		}
	}
	judged := `{"schema":"intake-handoff-v1","item":"I-a","opened":"2029-11-01T00:00:00Z","revision":1,"deciding_role":"driver","disposition":"external-prerequisite","route":"external",` +
		`"external_role":"human","required_action":"sign the form","wake_condition":"the form is signed","evidence":"#7"}`
	entry := func(id, by, more string) {
		r.write("docs/streams/intake/completed/"+id+".md", "---\nid: "+id+"\ndate: 2029-11-01\ntitle: T\ndisposition: watching\n"+
			"triaged: 2029-11-02T10:00:00Z\ntriaged-by: "+by+"\ntriager-tier: any\n"+more+"---\n")
	}
	named := "handoff: I-a.json\nhandoff-opened: \"2029-11-01T00:00:00Z\"\n"
	r.write("docs/streams/intake/completed/I-a.json", judged)
	entry("I-a", "driver", named)
	entry("I-b", "driver", "")
	type line struct {
		Item, State, Reason string
		Record              map[string]any
	}
	read := func(out string) (ls []line) {
		for l := range strings.Lines(out) {
			var x line
			d := json.NewDecoder(strings.NewReader(l))
			if d.DisallowUnknownFields(); d.Decode(&x) != nil {
				t.Fatalf("not a line of JSON: %q", l)
			}
			ls = append(ls, x)
		}
		return ls
	}
	code, out, errs := r.run("--intake-handoffs")
	got := read(out)
	if code != Yes || len(got) != 2 || got[0].Item != "I-a" || got[0].State != "external-wait" || got[0].Reason == "" ||
		got[1].Item != "I-b" || got[1].State != "classification-needed" || got[1].Record != nil || !strings.Contains(out, `"record":null`) {
		t.Fatalf("%d %q %s", code, errs, out)
	}
	for _, k := range want {
		if _, there := got[0].Record[k]; !there && k != "successor" && k != "author_tier" && k != "delivered" { // left out when empty
			t.Errorf("the record has no %s: %v", k, got[0].Record)
		}
	}
	if len(want) != 14 {
		t.Errorf("the document names %q", want)
	}

	entry("I-a", "intake-desk", named)
	if code, out, _ := r.run("--intake-handoffs"); code != Yes || read(out)[0].State != "classification-needed" {
		t.Errorf("triaged by another than it says: %d %s", code, out)
	}
	secret := filepath.Join(t.TempDir(), "x.json")
	if err := os.WriteFile(secret, []byte(judged), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(r.dir, "docs/streams/intake/completed/out.json")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../I-a.json", "none.json", "out.json", "I-a.txt"} {
		entry("I-a", "driver", strings.Replace(named, "I-a.json", name, 1))
		if code, out, errs := r.run("--intake-handoffs"); code != Unchecked || !strings.Contains(errs, "could-not-check") || read(out)[0].Record != nil {
			t.Errorf("%s: %d %q %s", name, code, errs, out)
		}
	}
}

// TestAReaderThatKnowsTooLittle: spec/reader-capabilities-v1.md, observation and integration.
func TestAReaderThatKnowsTooLittle(t *testing.T) {
	r := newRepo(t)
	need := func(what string) string {
		return "reader-requirements: {schema: reader-requirements-v1, required: " + what + "}\n"
	}
	readme := r.read("docs/streams/alpha/README.md")
	for name, c := range map[string]struct {
		text string
		code int
	}{
		"nothing":        {need("[]"), Yes},
		"what it can":    {need("[{operation: syntax, schemas: [brief-v2], semantics: []}]"), Yes},
		"another schema": {need("[{operation: syntax, schemas: [milestone-v1], semantics: []}]"), Refused},
		"another act":    {need("[{operation: dispatch, schemas: [brief-v2], semantics: []}]"), Refused},
		"garbage":        {"reader-requirements: 7\n", Unchecked},
		"nothing at all": {"reader-requirements:\n", Unchecked},
	} {
		for file, text := range map[string]string{
			"docs/streams/alpha/README.md":   strings.Replace(readme, "---\n", "---\n"+c.text, 1),
			"docs/streams/alpha/brief-07.md": brief("07", c.text),
		} {
			t.Run(name+" "+filepath.Base(file), func(t *testing.T) {
				r.write(file, text)
				for _, call := range [][]string{{"--lint"}, {"regen", "--readmes"}, {"--dry-run"}} {
					code, out, errs := r.run(call...)
					if c.code == Yes && (code == Refused || strings.Contains(errs, "reader capabilities")) ||
						c.code != Yes && (code != c.code || out != "" && call[0] != "--lint" || !strings.Contains(errs, "reader capabilities: "+file)) {
						t.Errorf("%q: %d %q %q", call, code, out, errs)
					}
				}
				if code, out, errs := r.run("export"); code != Yes { // it changes and judges nothing
					t.Errorf("export: %d %q %q", code, out, errs)
				}
			})
			r.write("docs/streams/alpha/README.md", readme)
			if err := os.Remove(filepath.Join(r.dir, "docs/streams/alpha/brief-07.md")); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	}
}

func TestIntakeExitsPrintsLines(t *testing.T) {
	r := newRepo(t)
	if code, out, errs := r.run("--intake-exits", "--json"); code != 6 || out != "" || !strings.Contains(errs, "could-not-check") {
		t.Errorf("no register: %d %q %q", code, out, errs)
	}
	r.write("docs/streams/INTAKE.md", "# Intake\n\nNo intake entries yet.\n")
	if code, out, errs := r.run("--intake-exits", "--json"); code != Yes || out != `{"stamped":0,"unstamped":0,"unmapped":0}`+"\n" {
		t.Errorf("an empty register: %d %q %q", code, out, errs)
	}
	r.write("docs/streams/intake/completed/I-a.md", "---\nid: I-a\ndate: 2029-11-01\ntitle: SECRET\ndisposition: scoped\nscoped-to: alpha/01\n"+
		"triaged: 2029-11-02T10:00:00Z\ntriaged-by: driver\ntriager-tier: strong\n---\nSECRET\n")
	want := `{"schema":"intake-exit-v1","source":"intake","item":"I-a","repo":"acme/app","exit":"placeholder","detail":"","artifact":"alpha/01","decided_by":"judgment",` +
		`"triager_role":"driver","triager_tier":"strong","opened":"2029-11-01T00:00:00Z","triaged":"2029-11-02T10:00:00Z","kind":"","trust":"","session_tag":"","dispatch_ref":""}` +
		"\n" + `{"stamped":1,"unstamped":0,"unmapped":0}` + "\n"
	if code, out, errs := r.run("intake-exits", "--json"); code != Yes || out != want {
		t.Errorf("%d %q\n%s\nwant\n%s", code, errs, out, want)
	}
	if code, out, _ := r.run("intake-exits"); code != Yes || !strings.Contains(out, "stamped") {
		t.Errorf("as text: %d %q", code, out)
	}
}

// TestMoveLeavesFaultsElsewhereAlone: a step waits for the brief and what it names, and for nothing else.
func TestMoveLeavesFaultsElsewhereAlone(t *testing.T) {
	record := func(id, by string) string {
		return "---\nid: " + id + "\ndate: \"2029-01-02\"\ntitle: One\nconsequence: minor\ndecided-by: \"" + by + "\"\nalternatives: [\"none\"]\naccepted: [\"it stays\"]\n---\n\nText.\n"
	}
	for name, c := range map[string]struct {
		mine, other string // the design of the brief and of another
		by          string // who decided DR-old
		code        int
	}{
		"an old record that nobody here names":           {"", "", "human:ada (ratified later)", Yes},
		"another brief names a record that is not there": {"", "design: DR-gone\n", "human:ada", Yes},
		"both":                            {"", "design: DR-gone\n", "nobody", Yes},
		"the record that the brief names": {"design: DR-old\n", "", "nobody", No},
		"its own design is not there":     {"design: DR-gone\n", "", "human:ada", No},
	} {
		for _, base := range []bool{false, true} {
			r := newRepo(t)
			r.write("docs/streams/decisions/DR-old.md", record("DR-old", c.by))
			r.write("docs/streams/alpha/brief-01-one.md", brief("01", "depends: []\n"+c.mine))
			r.write("docs/streams/alpha/brief-02-two.md", brief("02", "depends: [alpha/01]\n"+c.other))
			r.commit(worker, "more")
			if base {
				r.git("update-ref", "refs/remotes/origin/main", "HEAD")
			}
			code, out, errs := r.run("move", "alpha/01", "in-progress")
			if code != c.code {
				t.Errorf("%s, base %t: %d, want %d: %s%s", name, base, code, c.code, out, errs)
			}
			if lint, _, _ := r.run("lint"); c.by+c.other+c.mine != "human:ada" && lint == Yes {
				t.Errorf("%s: the lint sees no fault, so this tests nothing", name)
			}
		}
	}
}
