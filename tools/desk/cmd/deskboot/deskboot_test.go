package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// stub is a recording process seam. Every child process deskboot would have started is
// recorded as its real constructed argv, and a table of matchers decides which of them
// succeed. The recording is the point: the assertions that matter here are about WHAT the
// boot ran and IN WHAT ORDER — a boot that reported success without running the preflight
// would pass any assertion made only about its exit code.
type stub struct {
	calls   [][]string
	replies []reply
	// onCall, when set, sees every argv as the child is constructed — while any file the
	// argv names (a --body-file) still exists.
	onCall func(argv []string)
}

type reply struct {
	match  string // matched against the joined argv
	stdout string
	stderr string // emitted on the child's stderr; when set with fail, replaces the default stub-failure line
	fail   bool
	code   int // exit code when fail is set; 0 means 1
}

// install wires the stub and returns (home, root). root is a REAL directory: every child
// process runs with cwd=root, so a fictional path would fail every call with a chdir error
// rather than exercising the step under test.
func (s *stub) install(t *testing.T) (home, root string) {
	t.Helper()
	home = t.TempDir()
	root = t.TempDir()
	t.Setenv("HOME", home)
	plantFixtureRoster(t, home)
	t.Setenv("DESK_TOOLS_DISABLED", "")
	t.Setenv("DESK_SESSION", "deskboot-test")
	t.Setenv("CLAUDE_SESSION_ID", "deskboot-test")
	t.Setenv("DESK_LOOP", "the-desk")

	old := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		joined := name + " " + strings.Join(args, " ")
		s.calls = append(s.calls, append([]string{name}, args...))
		if s.onCall != nil {
			s.onCall(append([]string{name}, args...))
		}
		for _, r := range s.replies {
			if strings.Contains(joined, r.match) {
				if r.fail {
					code := r.code
					if code == 0 {
						code = 1
					}
					if r.stderr != "" {
						return exec.Command("/bin/sh", "-c", fmt.Sprintf("cat >&2 <<'STUBEOF'\n%s\nSTUBEOF\nexit %d", r.stderr, code))
					}
					return exec.Command("/bin/sh", "-c", fmt.Sprintf("echo stub-failure 1>&2; exit %d", code))
				}
				return exec.Command("/bin/sh", "-c", "cat <<'STUBEOF'\n"+r.stdout+"\nSTUBEOF")
			}
		}
		return exec.Command("/bin/sh", "-c", "exit 0")
	}
	t.Cleanup(func() { execCommand = old })
	oldOwn := ownProgram
	ownProgram = func(name string) (string, error) { return name, nil }
	t.Cleanup(func() { ownProgram = oldOwn })
	return home, root
}

func (s *stub) ran(fragment string) bool {
	for _, c := range s.calls {
		if strings.Contains(strings.Join(c, " "), fragment) {
			return true
		}
	}
	return false
}

// indexOf returns the position of the first call containing fragment, or -1.
func (s *stub) indexOf(fragment string) int {
	for i, c := range s.calls {
		if strings.Contains(strings.Join(c, " "), fragment) {
			return i
		}
	}
	return -1
}

// happyStub returns the reply table for a boot where every step succeeds: a linked
// worktree (git-dir != common-dir), a mint that names a real token file, and a board.
func happyStub(t *testing.T, tokenPath string) []reply {
	t.Helper()
	return []reply{
		{match: "rev-parse --absolute-git-dir", stdout: "/linked/.git/worktrees/x"},
		{match: "--git-common-dir", stdout: "/repo/.git"},
		{match: "remote get-url origin", stdout: "git@github.com:medici-finance/assay.git"},
		{match: "desktoken desk", stdout: tokenPath},
		{match: "show FETCH_HEAD:STATUS.md", stdout: "# Board\n\n## Next up\n\n| item | why |\n|---|---|\n| a | x |\n| b | y |\n"},
		// worktree-current: FETCH_HEAD resolves, HEAD contains it (merge-base exits 0 by the
		// stub default), and neither side carries a pin file (an empty `git show` is "no pin").
		{match: "rev-parse FETCH_HEAD", stdout: "0123456789abcdef0123456789abcdef01234567"},
		// first-sweep-prereqs: the source tree's origin/main carries tools/desk, which is
		// desk-tools provenance on its own (#2986). A consumer stub fails this ref instead.
		{match: "refs/remotes/origin/main:tools/desk", stdout: "89abcdef0123456789abcdef0123456789abcdef"},
	}
}

func writeToken(t *testing.T, home string) string {
	t.Helper()
	p := filepath.Join(home, "token")
	if err := os.WriteFile(p, []byte("not-a-real-token"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBootCompleteRunsEveryStepInOrder(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = happyStub(t, writeToken(t, home))

	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitOK {
		t.Fatalf("boot rc = %d, want 0", rc)
	}
	// The steps that MUST have run. Asserting each one individually is what stops a
	// "successful" boot that silently skipped the envelope check.
	for _, want := range []string{
		"deskwt prune",
		"git worktree lock",
		"deskroster set --role the-desk",
		"deskroster preflight --role desk",
		"desktoken desk --repo medici-finance/assay",
		"fetch --no-tags origin main",
	} {
		if !s.ran(want) {
			t.Errorf("boot exited 0 without running %q — a boot that skips a step is a boot that "+
				"reports an envelope nobody checked", want)
		}
	}
	// Order: the preflight comes BEFORE the board fetch. A desk with no verified envelope
	// has no business reading a queue it might act on.
	if pre, board := s.indexOf("deskroster preflight"), s.indexOf("fetch --no-tags"); pre < 0 || board < 0 || pre > board {
		t.Errorf("preflight at %d, board fetch at %d — the envelope check must precede the board read", pre, board)
	}
}

// TestBootForwardsRepoToPreflight: an explicit --repo reaches the envelope
// preflight as well as the token mint, so the two resolve the same repository;
// without it the preflight argv carries no --repo and derives its own.
//
// FAIL-FIRST: on the pre-fix code the preflight argv never carried --repo.
// regression: #7533
func TestBootForwardsRepoToPreflight(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"explicit", []string{"--repo", "example-org/tracker"}, "--repo example-org/tracker"},
		{"derived", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stub{}
			home, root := s.install(t)
			// The explicit repo is a GitLab-mapped roster entry the origin does not name.
			roster := strings.Replace(fixtureRoster, "ASSAY_REPO_FORGES=medici-finance/assay=github",
				"ASSAY_REPO_FORGES=medici-finance/assay=github,example-org/tracker=gitlab", 1)
			if err := os.WriteFile(filepath.Join(home, ".config", "assay", "roster.env"), []byte(roster), 0o600); err != nil {
				t.Fatal(err)
			}
			deskkit.ReloadConfig()
			s.replies = append([]reply{{match: "desktoken", stdout: writeToken(t, home)}},
				happyStub(t, writeToken(t, home))...)
			argv := append([]string{"the-desk", "--root", root}, tc.args...)
			if rc := run(argv); rc != deskkit.ExitOK {
				t.Fatalf("boot rc = %d, want 0", rc)
			}
			i := s.indexOf("deskroster preflight")
			if i < 0 {
				t.Fatal("the preflight never ran")
			}
			got := strings.Join(s.calls[i], " ")
			if tc.want == "" {
				if strings.Contains(got, "--repo") {
					t.Fatalf("preflight argv %q carries --repo with none given", got)
				}
				return
			}
			if !strings.HasSuffix(got, tc.want) {
				t.Fatalf("preflight argv %q does not forward %q", got, tc.want)
			}
			if !s.ran("desktoken desk " + tc.want) {
				t.Fatalf("the mint did not use %q", tc.want)
			}
		})
	}
}

// A red preflight is could-not-run for the WHOLE pass, and there is deliberately no
// override: this is the assertion that keeps it that way.
func TestRedPreflightStopsTheBootAndReadsNoBoard(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = append(happyStub(t, writeToken(t, home)),
		reply{match: "deskroster preflight", fail: true})

	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("red preflight rc = %d, want %d (unverifiable)", rc, deskkit.ExitUnverifiable)
	}
	if s.ran("desktoken") {
		t.Error("the token mint ran AFTER a red preflight — a red preflight stops the pass")
	}
	if s.ran("fetch --no-tags") {
		t.Error("the board was fetched after a red preflight — nothing proceeds past a red envelope")
	}
}

// countCalls returns how many recorded child processes contain ALL of the given fragments in
// their joined argv — the alarm assertion needs "a deskfile new addressed to:desk", which is
// three fragments at once.
func (s *stub) countCalls(fragments ...string) int {
	n := 0
	for _, c := range s.calls {
		joined := strings.Join(c, " ")
		all := true
		for _, f := range fragments {
			if !strings.Contains(joined, f) {
				all = false
				break
			}
		}
		if all {
			n++
		}
	}
	return n
}

// TestBootRedFilesOneAlarm is Verify row 5. A red preflight is ALARMED, not only printed:
// deskboot files ONE `to:desk` issue quoting the red line, and it is deduped by a marker per
// role per day, so a loop that boots-refuses-reboots on a supervisor interval does not re-file
// the same envelope issue every tick.
//
// FAIL-FIRST: on the pre-brief code deskboot filed NOTHING on a red preflight (its step-5
// comment said so explicitly), so the first assertion — exactly one `deskfile new --to desk`
// after a red preflight — is zero on the unfixed tree. The fix is alarm.go plus the step-5
// wiring; a reviewer removes the fileRedPreflightAlarm call to observe the red.
func TestBootRedFilesOneAlarm(t *testing.T) {
	s := &stub{}
	home, root := s.install(t) // one HOME → one state dir → one marker across both boots
	s.replies = append(happyStub(t, writeToken(t, home)),
		reply{match: "deskroster preflight", fail: true})

	// Boot 1: a red preflight stops the boot AND files exactly one to:desk alarm.
	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("red preflight rc = %d, want %d (unverifiable) — the alarm never changes the verdict", rc, deskkit.ExitUnverifiable)
	}
	if got := s.countCalls("deskfile", "new", "--to desk"); got != 1 {
		t.Fatalf("first red preflight produced %d `deskfile new --to desk` payloads, want exactly 1", got)
	}
	// The alarm is raised BY the desk (its provenance), addressed TO the desk (its inbox).
	if got := s.countCalls("deskfile", "new", "--raised-by desk"); got != 1 {
		t.Fatalf("the alarm was not raised-by desk (got %d such calls, want 1)", got)
	}

	// Boot 2: same role, same day — the marker suppresses a second payload.
	s.calls = nil
	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("second red preflight rc = %d, want %d (unverifiable)", rc, deskkit.ExitUnverifiable)
	}
	if got := s.countCalls("deskfile", "new"); got != 0 {
		t.Fatalf("a SECOND red preflight the same day filed %d more alarms, want 0 — the marker must dedupe per role per day", got)
	}
}

// alarmRedStderr is a red roster run whose details carry local specifics — an ambient login,
// an absolute path, a credential-helper command — that the alarm must NOT publish.
const alarmRedStderr = "assay-config: class=write source=config file /x/roster.env configured=true\n" +
	"preflight role=desk RED 4/6 checked-clean · ambient-identity=checked-failed: the ambient gh login is " +
	"mallory, a non-blessing login → fix: switch the interactive gh identity [#1527] · write-transport=" +
	"could-not-check: credential helper !cat /home/someone/.config/app-token → fix: run it by hand"

// redAlarmBoot boots the-desk against a red preflight with the given deskfile reply and
// returns the captured stderr, the boot's rc, the alarm marker path and the boot root.
func redAlarmBoot(t *testing.T, s *stub, deskfile reply) (stderr string, rc int, marker, root string) {
	t.Helper()
	home, root := s.install(t)
	s.replies = append([]reply{deskfile}, append(happyStub(t, writeToken(t, home)),
		reply{match: "deskroster preflight", fail: true, stderr: alarmRedStderr})...)
	stderr = captureStderr(t, func() int {
		rc = run([]string{"the-desk", "--root", root})
		return rc
	})
	m, err := alarmMarkerPath("desk")
	if err != nil {
		t.Fatal(err)
	}
	return stderr, rc, m, root
}

// TestBootAlarmRefusedFilingIsNotReportedAsFiled is the F1 regression. deskfile refuses an
// alarm with exit 5 for reasons OTHER than its title dedupe — the blocker-evidence gate, the
// filing budget, an unbound role. Such a refusal filed nothing, so it must NOT write the
// per-day marker (which would silence every retry until tomorrow), must NOT be reported as
// "filed", and must surface as a warning. The next red boot must try again.
//
// FAIL-FIRST: the pre-fix alarm read ANY exit 5 as a dedupe hit — it wrote the marker,
// returned filed=true, and the boot printed "filed a to:desk alarm"; every assertion below
// is red against it.
func TestBootAlarmRefusedFilingIsNotReportedAsFiled(t *testing.T) {
	s := &stub{}
	gate := reply{match: "deskfile new", fail: true, code: deskkit.ExitRefused,
		stderr: "assay-config: class=write configured=true\ndeskfile: refused: a filing labelled \"help wanted\" " +
			"is a blocker claim and must carry a `### Evidence` section"}
	stderr, rc, marker, root := redAlarmBoot(t, s, gate)

	if rc != deskkit.ExitUnverifiable {
		t.Fatalf("red preflight rc = %d, want %d — the alarm never changes the verdict", rc, deskkit.ExitUnverifiable)
	}
	if s.countCalls("deskfile", "new") != 1 {
		t.Fatalf("expected one alarm attempt, got %d", s.countCalls("deskfile", "new"))
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a REFUSED alarm wrote the per-day marker — every retry today is now silenced with nothing filed")
	}
	if strings.Contains(stderr, "filed a to:desk alarm") || strings.Contains(stderr, "filed ONE") {
		t.Fatalf("the boot claims an alarm was filed after deskfile REFUSED it:\n%s", stderr)
	}
	if !strings.Contains(stderr, "WARNING: could not file the red-preflight alarm") ||
		!strings.Contains(stderr, "### Evidence") {
		t.Fatalf("the refused filing was not surfaced as a warning quoting deskfile's refusal:\n%s", stderr)
	}
	if !strings.Contains(stderr, "could NOT file the to:desk alarm") {
		t.Fatalf("the refusal text does not say the alarm was not filed:\n%s", stderr)
	}

	// No marker ⇒ the next red boot tries again.
	s.calls = nil
	if rc2 := run([]string{"the-desk", "--root", root}); rc2 != deskkit.ExitUnverifiable {
		t.Fatalf("second red boot rc = %d", rc2)
	}
	if s.countCalls("deskfile", "new") != 1 {
		t.Fatalf("after a refused alarm the next red boot made %d attempts, want 1 (retry)", s.countCalls("deskfile", "new"))
	}
}

// TestBootAlarmDedupeRefusalWritesMarker: deskfile's TITLE-dedupe refusal — the one exit 5
// that means an equivalent issue is already open — is the idempotent no-op. It writes the
// marker and is reported as already open, never as a fresh filing and never as a failure.
func TestBootAlarmDedupeRefusalWritesMarker(t *testing.T) {
	s := &stub{}
	dup := reply{match: "deskfile new", fail: true, code: deskkit.ExitRefused,
		stderr: "deskfile: " + deskkit.DedupeRefusalPrefix + "42 \"deskboot: red operating-envelope preflight\" (score 0.97)"}
	stderr, rc, marker, _ := redAlarmBoot(t, s, dup)
	if rc != deskkit.ExitUnverifiable {
		t.Fatalf("rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("a dedupe hit did not write the marker: %v\n%s", err, stderr)
	}
	if strings.Contains(stderr, "WARNING: could not file") {
		t.Fatalf("a dedupe hit was reported as a filing failure:\n%s", stderr)
	}
	if !strings.Contains(stderr, "already open") {
		t.Fatalf("the refusal text does not say an equivalent alarm is already open:\n%s", stderr)
	}
}

// TestBootAlarmBodyWithholdsDetails is the S2 regression: the alarm may be filed into a
// PUBLIC repository, so its body carries each failing check's NAME and STATE only — never
// the detail or remediation the roster printed (ambient login, local paths, helper command
// lines). It also carries the `### Evidence` fence deskfile's gate requires.
//
// FAIL-FIRST: the pre-fix body quoted the roster's output verbatim, so "mallory" and the
// absolute helper path were in the filed body.
func TestBootAlarmBodyWithholdsDetails(t *testing.T) {
	s := &stub{}
	var body string
	s.onCall = func(argv []string) {
		for i, a := range argv {
			if a == "--body-file" && i+1 < len(argv) {
				b, err := os.ReadFile(argv[i+1])
				if err != nil {
					t.Errorf("cannot read the alarm body file: %v", err)
				}
				body = string(b)
			}
		}
	}
	_, _, _, root := redAlarmBoot(t, s, reply{match: "deskfile new", stdout: "https://example.invalid/issues/1"})
	if body == "" {
		t.Fatal("no alarm body was captured")
	}
	for _, want := range []string{"### Evidence", "```", "ambient-identity=checked-failed", "write-transport=could-not-check", "RED 4/6"} {
		if !strings.Contains(body, want) {
			t.Errorf("alarm body lacks %q:\n%s", want, body)
		}
	}
	for _, banned := range []string{"mallory", "/home/someone", "app-token", "fix:", "/x/roster.env", root} {
		if strings.Contains(body, banned) {
			t.Errorf("alarm body publishes local detail %q:\n%s", banned, body)
		}
	}
	// Raised BY the booting role; for the-desk that is the desk.
	if s.countCalls("deskfile", "new", "--raised-by desk", "--label help wanted") != 1 {
		t.Errorf("the alarm argv is not raised-by the booting role with the escalation label: %v", s.calls)
	}
}

// A red preflight must log the roster's OWN verdict — the `preflight role=… RED n/5`
// summary and each `<check>=checked-failed: … → fix: …` remediation — NOT the
// effective-config banner (`assay-config: … configured=true`) that every desk tool prints
// on stderr before its real message. deskboot step 5 used to firstLine the captured
// streams, so the banner (always line one) was all the pod log ever saw: three exit-6 boot
// ticks logged nothing but the banner and the real failing check stayed unknown (#660).
func TestRedPreflightSurfacesSummaryNotBanner(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	// The real shape of a red preflight's stderr: the config banner FIRST (what firstLine
	// used to quote), then the RED summary carrying every checked-failed remediation.
	preflightStderr := "assay-config: class=write source=config file /x/roster.env configured=true\n" +
		"assay-config: ASSAY_ALLOWED_REPOS=example-org/tracker:ci:private\n" +
		"preflight role=desk RED 4/5 checked-clean · sibling-checkouts=checked-failed: " +
		"declared checkout ../sibling-repo is absent → fix: clone the sibling checkouts the queued briefs declare [#679]"
	s.replies = append(happyStub(t, writeToken(t, home)),
		reply{match: "deskroster preflight", fail: true, stderr: preflightStderr})

	stderr := captureStderr(t, func() int { return run([]string{"the-desk", "--root", root}) })

	if !strings.Contains(stderr, "preflight role=desk RED 4/5") {
		t.Errorf("the boot log did not carry the RED summary line — the failing check stays unknown.\nGot:\n%s", stderr)
	}
	if !strings.Contains(stderr, "sibling-checkouts=checked-failed") {
		t.Errorf("the boot log did not carry the per-check checked-failed remediation.\nGot:\n%s", stderr)
	}
	// The banner is preamble, not the message: it must be stripped, not surfaced as the
	// verdict. (deskboot's own main echoes the banner, but run() — exercised here — does not.)
	if strings.Contains(stderr, "configured=true") {
		t.Errorf("the boot log surfaced the assay-config banner instead of the preflight verdict.\nGot:\n%s", stderr)
	}
}

// regression: #2713
// The default echo is now ONE digest line rather than the full block. The summary must strip
// that form as preamble too, and must still keep a REFUSED line, which is the message when the
// roster itself refused.
func TestPreflightSummaryDigestLine(t *testing.T) {
	digest := "assay-config: class=write source=config file /x/roster.env configured=true " +
		"digest=sha256:0123456789ab humans=2 bots=6 roles=6 repos=1 (full: ASSAY_CONFIG_ECHO=full)"
	got := preflightSummary(digest+"\npreflight role=desk RED 4/5 checked-clean", "")
	if got != "preflight role=desk RED 4/5 checked-clean" {
		t.Errorf("the digest echo line was not stripped as preamble; got:\n%s", got)
	}
	refused := "assay-config: REFUSED — no roster configured"
	if got := preflightSummary(digest+"\n"+refused, ""); got != refused {
		t.Errorf("the REFUSED line must survive the preamble strip; got:\n%s", got)
	}
}

// captureStderr redirects os.Stderr for the duration of fn and returns what was written.
func captureStderr(t *testing.T, fn func() int) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	done := make(chan string, 1)
	go func() {
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, rerr := r.Read(buf)
			if n > 0 {
				b.Write(buf[:n])
			}
			if rerr != nil {
				break
			}
		}
		done <- b.String()
	}()
	fn()
	os.Stderr = old
	_ = w.Close()
	out := <-done
	_ = r.Close()
	return out
}

// $DESK_LOOP unset means every STOP.<name> flag a human is holding would silently fail to
// match. Refusing (5) rather than warning is the whole point.
func TestUnsetLoopIdentityRefusesBeforeTouchingAnything(t *testing.T) {
	s := &stub{}
	s.install(t)
	t.Setenv("DESK_LOOP", "")

	if rc := run([]string{"the-desk"}); rc != deskkit.ExitRefused {
		t.Fatalf("unset DESK_LOOP rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if len(s.calls) != 0 {
		t.Errorf("the identity check ran %d child processes before refusing: %v — it must refuse first",
			len(s.calls), s.calls)
	}
}

// A DESK_LOOP naming ANOTHER role points every stop flag at the wrong window.
func TestLoopIdentityMismatchRefuses(t *testing.T) {
	s := &stub{}
	s.install(t)
	t.Setenv("DESK_LOOP", "verify-desk")

	if rc := run([]string{"the-desk"}); rc != deskkit.ExitRefused {
		t.Fatalf("mismatched DESK_LOOP rc = %d, want %d", rc, deskkit.ExitRefused)
	}
}

// A RETIRED loop name still resolves: a rename must not orphan a session, in either
// direction. worker-desk's retired spelling is the live example.
func TestRetiredLoopNameStillBoots(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = happyStub(t, writeToken(t, home))
	s.replies = append(s.replies, reply{match: "desktoken worker", stdout: writeToken(t, home)})
	t.Setenv("DESK_LOOP", "batch-fanout")

	if rc := run([]string{"worker-desk", "--root", root}); rc != deskkit.ExitOK {
		t.Fatalf("retired loop name rc = %d, want 0 — a rename must not orphan a live session", rc)
	}
}

// An unrecognised DESK_LOOP is could-not-check (6), NOT "no stop held" (which would be the
// conflation the loop roster exists to close) and NOT a plain refusal.
func TestUnknownLoopIdentityIsUnverifiable(t *testing.T) {
	s := &stub{}
	s.install(t)
	t.Setenv("DESK_LOOP", "the-dsek")

	if rc := run([]string{"the-desk"}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("unknown DESK_LOOP rc = %d, want %d (unverifiable)", rc, deskkit.ExitUnverifiable)
	}
}

// Booting in the SHARED checkout is refused: git will not lock a main worktree, so a
// "lock" step there could only ever be a no-op reported as done.
func TestSharedCheckoutRefusesTheBoot(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = append([]reply{
		{match: "rev-parse --absolute-git-dir", stdout: "/repo/.git"},
		{match: "--git-common-dir", stdout: "/repo/.git"},
	}, happyStub(t, writeToken(t, home))[2:]...)

	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitRefused {
		t.Fatalf("shared-checkout boot rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if s.ran("worktree lock") {
		t.Error("deskboot tried to lock the shared checkout — it must refuse before attempting it")
	}
}

// An ALREADY-locked worktree is the idempotent success case: the desired end state holds.
func TestAlreadyLockedWorktreeIsIdempotent(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = happyStub(t, writeToken(t, home))
	old := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		joined := name + " " + strings.Join(args, " ")
		s.calls = append(s.calls, append([]string{name}, args...))
		if s.onCall != nil {
			s.onCall(append([]string{name}, args...))
		}
		if strings.Contains(joined, "worktree lock") {
			return exec.Command("/bin/sh", "-c", `echo "fatal: already locked" 1>&2; exit 128`)
		}
		for _, r := range s.replies {
			if strings.Contains(joined, r.match) {
				return exec.Command("/bin/sh", "-c", "cat <<'STUBEOF'\n"+r.stdout+"\nSTUBEOF")
			}
		}
		return exec.Command("/bin/sh", "-c", "exit 0")
	}
	t.Cleanup(func() { execCommand = old })

	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitOK {
		t.Fatalf("already-locked rc = %d, want 0 (idempotent)", rc)
	}
}

// An EMPTY token cache authenticates as nobody while every local call still "succeeds".
// The mint proof must reject it rather than boot on it.
func TestEmptyTokenCacheFailsTheMintProof(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	empty := filepath.Join(home, "empty-token")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.replies = happyStub(t, empty)

	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitUnverifiable {
		t.Fatalf("empty token rc = %d, want %d (unverifiable)", rc, deskkit.ExitUnverifiable)
	}
	if s.ran("fetch --no-tags") {
		t.Error("the board was fetched after an unproven mint")
	}
}

// The mint must never echo a token VALUE. This asserts the argv, which is where a value
// would have to appear for it to reach a log.
func TestMintArgvNeverCarriesATokenValue(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = happyStub(t, writeToken(t, home))
	_ = run([]string{"the-desk", "--root", root})

	for _, c := range s.calls {
		if strings.Contains(strings.Join(c, " "), "not-a-real-token") {
			t.Fatalf("a token VALUE appeared in an argv: %v — deskboot records the PATH, never the value", c)
		}
	}
}

// A repo outside the desk set has no rostered installation to mint against.
func TestForeignRepoRefusesTheMint(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = happyStub(t, writeToken(t, home))

	if rc := run([]string{"the-desk", "--root", root, "--repo", "someone-else/private-thing"}); rc != deskkit.ExitRefused {
		t.Fatalf("foreign repo rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if s.ran("desktoken") {
		t.Error("deskboot minted against a repo outside the desk set")
	}
}

// desktokenArgv returns the argv of the first recorded `desktoken` child process, or nil
// if none ran. The mint's forge routing lives IN this argv (`--forge gitlab` or its
// absence), so asserting against the recorded argv is asserting against exactly what the
// boot would have executed.
func (s *stub) desktokenArgv() []string {
	for _, c := range s.calls {
		if len(c) > 0 && c[0] == "desktoken" {
			return c
		}
	}
	return nil
}

// bindRepoForge re-plants the fixture roster with an ASSAY_REPO_FORGES line so a test can
// pin which forge a repo resolves to. deskboot is a WRITE-class tool, so it reads the
// roster ONLY from the config file (never the environment) — the binding must live in the
// file the tool actually reads, not an exported variable it deliberately ignores.
func bindRepoForge(t *testing.T, home, binding string) {
	t.Helper()
	path := filepath.Join(home, ".config", "assay", "roster.env")
	if err := os.WriteFile(path, []byte(fixtureRoster+"ASSAY_REPO_FORGES="+binding+"\n"), 0o600); err != nil {
		t.Fatalf("re-planting roster with %q: %v", binding, err)
	}
	deskkit.ReloadConfig()
	t.Cleanup(deskkit.ReloadConfig)
}

// A GitLab-bound roster must route the boot's token mint down desktoken's GitLab custody
// path (`--forge gitlab`), NOT the GitHub App default. This is the #676 fix: pre-fix,
// stepMint shelled `desktoken <role> --repo <slug>` with no forge, so a GitLab adopter's
// mint fell to the GitHub App PEM/apps.env path and the boot could not finish even though
// #671 made its preflight envelope green. The forge is resolved through the SAME #659 seam
// the preflight cold-mint check reads (deskkit.ForgeKindForRepo), so the two never disagree.
func TestGitLabRosterMintsWithGitLabForge(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	bindRepoForge(t, home, "medici-finance/assay=gitlab")
	s.replies = happyStub(t, writeToken(t, home))

	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitOK {
		t.Fatalf("GitLab-bound boot rc = %d, want 0", rc)
	}
	argv := s.desktokenArgv()
	if argv == nil {
		t.Fatal("no desktoken mint ran on a GitLab-bound boot")
	}
	joined := strings.Join(argv, " ")
	// PRE-FIX this fails: the argv is `desktoken desk --repo medici-finance/assay` with no
	// --forge, so desktoken defaults to the GitHub App mint and the GitLab boot dies on a
	// missing App ID. POST-FIX the GitLab custody flag is present.
	if !strings.Contains(joined, "--forge gitlab") {
		t.Errorf("GitLab-bound mint argv = %q; want it to carry `--forge gitlab` so desktoken takes the "+
			"GitLab PAT custody path rather than the GitHub App PEM/apps.env default (#676)", joined)
	}
}

// The GitHub path is unchanged: a GitHub-bound (or unset) roster mints with NO --forge, so
// desktoken takes its historical GitHub App mint path byte-for-byte. This is the positive
// regression that proves the #676 fix did not widen the default.
func TestGitHubRosterMintsWithoutForgeFlag(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	bindRepoForge(t, home, "medici-finance/assay=github")
	s.replies = happyStub(t, writeToken(t, home))

	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitOK {
		t.Fatalf("GitHub-bound boot rc = %d, want 0", rc)
	}
	argv := s.desktokenArgv()
	if argv == nil {
		t.Fatal("no desktoken mint ran on a GitHub-bound boot")
	}
	if joined := strings.Join(argv, " "); strings.Contains(joined, "--forge") {
		t.Errorf("GitHub-bound mint argv = %q; want NO --forge flag — a GitHub adopter mints exactly as "+
			"before the #676 fix", joined)
	}
}

// --dry-run touches NOTHING. A plan that ran a prune would not be a plan.
func TestDryRunTouchesNothing(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	if rc := run([]string{"the-desk", "--root", root, "--dry-run"}); rc != deskkit.ExitOK {
		t.Fatalf("dry-run rc = %d, want 0", rc)
	}
	if len(s.calls) != 0 {
		t.Fatalf("--dry-run ran %d child processes: %v", len(s.calls), s.calls)
	}
}

func TestUnknownRoleRefused(t *testing.T) {
	s := &stub{}
	s.install(t)
	if rc := run([]string{"not-a-desk"}); rc != deskkit.ExitRefused {
		t.Fatalf("unknown role rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	if len(s.calls) != 0 {
		t.Error("an unknown role ran a child process before refusing")
	}
}

// Every role deskboot advertises must map to a token role AND be a name the kill switch
// knows. A role in one list and not the other is a session whose stop flag never matches,
// or a boot with no envelope to check.
func TestEveryKnownRoleIsBothMappedAndStoppable(t *testing.T) {
	roles := knownRoles()
	if len(roles) < 5 {
		t.Fatalf("knownRoles() returned %d roles (%v) — the desk role set is not being derived", len(roles), roles)
	}
	for _, r := range roles {
		if tokenRoleFor(r) == "" {
			t.Errorf("role %q has no App role: there would be no envelope to check", r)
		}
		if !deskkit.IsKnownLoopName(r) {
			t.Errorf("role %q is not a loop name the kill switch knows: a STOP.%s flag would never match", r, r)
		}
	}
	// And the reverse: a mapping entry the kill switch does not know must not be
	// advertised at all.
	for loop := range loopToTokenRole {
		if !deskkit.IsKnownLoopName(loop) {
			t.Errorf("loopToTokenRole carries %q, which the kill switch does not recognise — booting it "+
				"would produce a session no human could halt", loop)
		}
	}
}

// The step list is the verb's published contract; a silent reorder or drop breaks every
// consumer that keys on a step name.
func TestStepListIsTheDocumentedContract(t *testing.T) {
	want := []string{"loop-identity", "worktree-prune", "worktree-lock", "roster-set",
		"roster-preflight", "token-mint", "board-fetch", "worktree-current", "first-sweep-prereqs", "binary-pin"}
	if len(bootSteps) != len(want) {
		t.Fatalf("bootSteps has %d entries, want %d", len(bootSteps), len(want))
	}
	for i := range want {
		if bootSteps[i] != want[i] {
			t.Errorf("bootSteps[%d] = %q, want %q", i, bootSteps[i], want[i])
		}
	}
	// Every step name must appear in the usage text, or --help documents a contract the
	// binary does not have.
	for _, s := range bootSteps {
		if !strings.Contains(usage, s) {
			t.Errorf("step %q is not documented in --help", s)
		}
	}
}

// --help must name the engine seam. That is how a reader of the CLI learns where the verb
// sits in the loop without reading the loop's source.
func TestHelpNamesTheEngineSeam(t *testing.T) {
	if !strings.Contains(usage, "engine seam: BOOT") {
		t.Error("deskboot --help does not name its engine seam")
	}
}

func TestVersionAndHelpAreUnguardedReads(t *testing.T) {
	s := &stub{}
	s.install(t)
	if rc := run([]string{"--version"}); rc != deskkit.ExitOK {
		t.Fatalf("--version rc = %d, want 0", rc)
	}
	if rc := run([]string{"help"}); rc != deskkit.ExitOK {
		t.Fatalf("help rc = %d, want 0", rc)
	}
	if rc := run(nil); rc != deskkit.ExitRefused {
		t.Fatalf("no-args rc = %d, want %d", rc, deskkit.ExitRefused)
	}
}

func TestKillSwitchIsHonoured(t *testing.T) {
	s := &stub{}
	s.install(t)
	t.Setenv("DESK_TOOLS_DISABLED", "1")
	if rc := run([]string{"the-desk"}); rc != deskkit.ExitDisabled {
		t.Fatalf("disabled rc = %d, want %d", rc, deskkit.ExitDisabled)
	}
	if len(s.calls) != 0 {
		t.Error("a disabled deskboot still ran a child process")
	}
}

func TestBoardSummaryCountsNextUpRows(t *testing.T) {
	// The heading spelling is the whole point: statusgen emits `## Next up`
	// (a SPACE), so that spelling MUST be counted, not just the hyphenated form. Both are
	// asserted so the two tools stay locked together whichever way the heading is written.
	for _, heading := range []string{"## Next up", "## Next-up"} {
		t.Run(heading, func(t *testing.T) {
			board := "# Status\n\n" + heading + "\n\n| item | why |\n|---|---|\n| a | x |\n| b | y |\n\n## Other\n\n| c | z |\n"
			rows, section := summariseBoard(board)
			if rows != 2 {
				t.Errorf("rows = %d, want 2 (the header and separator are not rows, and the next heading ends "+
					"the section)", rows)
			}
			if !strings.Contains(strings.ToLower(section), "next") {
				t.Errorf("section = %q, want the Next-up heading", section)
			}
		})
	}
}

func TestRepoSlugFromURL(t *testing.T) {
	cases := map[string]string{
		"git@github.com:medici-finance/assay.git":       "medici-finance/assay",
		"https://github.com/medici-finance/assay.git":   "medici-finance/assay",
		"https://user@github.com/medici-finance/assay":  "medici-finance/assay",
		"ssh://git@github.com:443/medici-finance/assay": "medici-finance/assay",
		"not-a-url": "",
	}
	for in, want := range cases {
		if got := repoSlugFromURL(in); got != want {
			t.Errorf("repoSlugFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// The shared-checkout refusal must name a fix the operator can run VERBATIM: the loop name
// deskboot was given (which `deskwt role-init` accepts as-is) with the shared checkout's
// absolute path as --repo-root, the cd-into-its-output form, and — only when `cellctl` is
// on PATH — the cell launcher. A refusal that names a command the tool then refuses (the
// old `--role <loop-name>` spelling) is a boot with no clean path out of the shared tree.
func TestSharedCheckoutRefusalNamesTheFix(t *testing.T) {
	for _, tc := range []struct {
		name        string
		cellctl     bool
		wantCellctl bool
	}{
		{"cellctl absent", false, false},
		{"cellctl on PATH", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stub{}
			home, root := s.install(t)
			s.replies = append([]reply{
				{match: "rev-parse --absolute-git-dir", stdout: "/repo/.git"},
				{match: "--git-common-dir", stdout: "/repo/.git"},
			}, happyStub(t, writeToken(t, home))[2:]...)
			old := lookPath
			lookPath = func(file string) (string, error) {
				if tc.cellctl && file == "cellctl" {
					return "/usr/local/bin/cellctl", nil
				}
				return "", exec.ErrNotFound
			}
			t.Cleanup(func() { lookPath = old })

			var rc int
			out := captureStderr(t, func() int {
				rc = run([]string{"the-desk", "--root", root})
				return rc
			})
			if rc != deskkit.ExitRefused {
				t.Fatalf("shared-checkout boot rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
			}
			absRoot, _ := filepath.Abs(root)
			want := "`deskwt role-init the-desk --repo-root " + absRoot + "`"
			if !strings.Contains(out, want) {
				t.Fatalf("refusal does not name the verbatim fix %s:\n%s", want, out)
			}
			if strings.Contains(out, "role-init --role") {
				t.Fatalf("refusal still spells the fix as `role-init --role <loop>`, which the tool refuses:\n%s", out)
			}
			if !strings.Contains(out, `cd "$(deskwt role-init the-desk --repo-root `+absRoot+`)"`) {
				t.Fatalf("refusal does not show the cd-into-output launcher form:\n%s", out)
			}
			if got := strings.Contains(out, "cellctl desk <cell> the-desk"); got != tc.wantCellctl {
				t.Fatalf("cellctl named = %v, want %v (cellctl on PATH = %v):\n%s", got, tc.wantCellctl, tc.cellctl, out)
			}
			if s.ran("worktree lock") {
				t.Error("deskboot tried to lock the shared checkout — it must refuse before attempting it")
			}
		})
	}
}

// ---------------------------------------------------------------- worktree-current (#1157)
//
// The defect: seven green steps on a tree three days behind origin/main. The board fetch
// updated FETCH_HEAD and nothing compared the worktree against it, so a desk booted
// "7/7" on a stale pin and discovered the drift an hour later, in a read verb, with a
// remediation that pointed at the wrong side. These tests pin the eighth step.

// A worktree whose HEAD does not contain FETCH_HEAD is BEHIND main: the boot refuses at
// `worktree-current` (exit 6), after the board fetch, and names the one-line self-heal —
// a merge, never a rebase.
func TestBehindMainWorktreeRefusesAtWorktreeCurrent(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	s.replies = append(happyStub(t, writeToken(t, home)),
		reply{match: "merge-base --is-ancestor FETCH_HEAD HEAD", fail: true})

	stderr := captureStderr(t, func() int {
		if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitUnverifiable {
			t.Errorf("behind-main boot rc = %d, want %d (unverifiable) — a stale desk must be loud at boot, "+
				"not blind an hour later", rc, deskkit.ExitUnverifiable)
		}
		return 0
	})
	if !strings.Contains(stderr, "step worktree-current") {
		t.Errorf("the refusal does not name step worktree-current:\n%s", stderr)
	}
	if !strings.Contains(stderr, "merge refs/remotes/origin/main") {
		t.Errorf("the refusal does not carry the one-line self-heal (a merge of origin/main):\n%s", stderr)
	}
	if strings.Contains(strings.ToLower(stderr), "rebase") && !strings.Contains(strings.ToLower(stderr), "never rebase") {
		t.Errorf("the self-heal must be a merge, never a rebase:\n%s", stderr)
	}
	if !s.ran("fetch --no-tags origin main") {
		t.Error("worktree-current ran without the board fetch that produces FETCH_HEAD")
	}
	if fetch, cur := s.indexOf("fetch --no-tags"), s.indexOf("merge-base --is-ancestor"); fetch < 0 || cur < 0 || fetch > cur {
		t.Errorf("board fetch at %d, worktree-current at %d — the currency check reads the FETCH_HEAD the fetch wrote", fetch, cur)
	}
}

// A worktree whose `.assay-versions` differs from FETCH_HEAD's is refused even when the
// commit graph looks current: the pin is what every desk verb keys its drift check on,
// so the pin is the thing the boot must prove equal. The refusal names BOTH pins.
func TestPinDiffersFromFetchHeadRefusesAtWorktreeCurrent(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	if err := os.WriteFile(filepath.Join(root, ".assay-versions"),
		[]byte("desk-tools v1.0.6 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.replies = append(happyStub(t, writeToken(t, home)),
		reply{match: "show FETCH_HEAD:.assay-versions",
			stdout: "desk-tools v1.0.9 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"})

	stderr := captureStderr(t, func() int {
		if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitUnverifiable {
			t.Errorf("pin-mismatch boot rc = %d, want %d (unverifiable)", rc, deskkit.ExitUnverifiable)
		}
		return 0
	})
	if !strings.Contains(stderr, "step worktree-current") {
		t.Errorf("the refusal does not name step worktree-current:\n%s", stderr)
	}
	for _, want := range []string{"v1.0.6", "v1.0.9"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the refusal does not name pin %s — an operator must see WHICH side is stale:\n%s", want, stderr)
		}
	}
}

// The happy path: HEAD contains FETCH_HEAD and the pins agree — the boot completes with
// the eighth step counted, so a green boot is a boot on a CURRENT tree by construction.
func TestCurrentWorktreeWithEqualPinsBoots(t *testing.T) {
	s := &stub{}
	home, root := s.install(t)
	pin := "desk-tools v1.0.9 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := os.WriteFile(filepath.Join(root, ".assay-versions"), []byte(pin+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.replies = append(happyStub(t, writeToken(t, home)),
		reply{match: "show FETCH_HEAD:.assay-versions", stdout: pin})

	if rc := run([]string{"the-desk", "--root", root}); rc != deskkit.ExitOK {
		t.Fatalf("current worktree with equal pins rc = %d, want 0", rc)
	}
	if !s.ran("merge-base --is-ancestor FETCH_HEAD HEAD") {
		t.Error("a green boot never checked that HEAD contains FETCH_HEAD — 'BOOT COMPLETE' on an unchecked tree is the #1157 defect")
	}
	if !s.ran("show FETCH_HEAD:.assay-versions") {
		t.Error("a green boot never read FETCH_HEAD's pin — the pin comparison did not run")
	}
}

// A boot step's stderr is captured and its echo stripped, so the child gets the stateless full
// echo and records no config digest nobody saw.
// regression: #2713
func TestRunCmdChildEchoStateless(t *testing.T) {
	t.Setenv(deskkit.EnvConfigEcho, "compact")
	old := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		return exec.Command("/bin/sh", "-c", `printf %s "$ASSAY_CONFIG_ECHO"`)
	}
	t.Cleanup(func() { execCommand = old })
	if r := runCmd("", "deskroster", "preflight"); r.err != nil || r.stdout != "full" {
		t.Fatalf("child saw ASSAY_CONFIG_ECHO=%q (err %v), want full", r.stdout, r.err)
	}
}
