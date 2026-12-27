package main

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// lintdiff_test.go — unit coverage for lintDiffAt's own staging/diff/restore mechanics and
// for statusgenLintAt's real subprocess plumbing. deskevidence_test.go's TestLintDiff*
// functions exercise cmdEvidence's INTEGRATION with the lintDiffFn seam (stubbed at the top
// level); this file goes one level down, against a real t.TempDir() root — never the source
// tree — with statusgenLintFn stubbed so no test here needs a real statusgen on PATH either.

// stubStatusgenLint installs a sequenced statusgenLintFn: the first call returns before,
// the second returns after, and any further call is a test failure (lintDiffAt calls it
// exactly twice — once before staging, once after).
func stubStatusgenLint(t *testing.T, before, after []string) {
	t.Helper()
	old := statusgenLintFn
	calls := 0
	statusgenLintFn = func(root string, options childOptions) ([]string, error) {
		calls++
		switch calls {
		case 1:
			return before, nil
		case 2:
			return after, nil
		default:
			t.Fatalf("statusgenLintFn called a 3rd time (root=%q) — lintDiffAt must call it exactly twice", root)
			return nil, nil
		}
	}
	t.Cleanup(func() { statusgenLintFn = old })
}

// TestLintDiffAtIntroducedOnly: a problem present in BOTH before and after is pre-existing
// (never counted as introduced); a problem present only in after is diff-introduced.
func TestLintDiffAtIntroducedOnly(t *testing.T) {
	preexisting := "PROBLEM: docs/streams/other/brief.md: unrelated pre-existing red"
	introducedOne := "PROBLEM: docs/streams/x/brief.md: backticked path \"../sibling/x\" does not exist — " +
		"for a sibling-repo file, prefix it ../<repo>/../sibling/x"
	stubStatusgenLint(t, []string{preexisting}, []string{preexisting, introducedOne})

	root := committed(t, t.TempDir())
	introduced, err := lintDiffAt(root, "docs/streams/x/brief.md", []byte("new content\n"), childOptions{})
	if err != nil {
		t.Fatalf("lintDiffAt: %v", err)
	}
	if len(introduced) != 1 || introduced[0] != introducedOne {
		t.Fatalf("introduced = %v, want exactly [%q] (the pre-existing problem must be excluded)", introduced, introducedOne)
	}
}

// TestLintDiffAtCleanTreeIntroducesNothing: identical before/after sets introduce nothing —
// the ordinary "this landing is clean" case, including when statusgen reports problems
// elsewhere in the tree that this landing did not touch.
func TestLintDiffAtCleanTreeIntroducesNothing(t *testing.T) {
	same := []string{"PROBLEM: docs/streams/other/brief.md: unrelated pre-existing red"}
	stubStatusgenLint(t, same, same)

	root := committed(t, t.TempDir())
	introduced, err := lintDiffAt(root, "docs/streams/x/brief.md", []byte("new content\n"), childOptions{})
	if err != nil {
		t.Fatalf("lintDiffAt: %v", err)
	}
	if len(introduced) != 0 {
		t.Fatalf("introduced = %v, want none", introduced)
	}
}

// Both runs read commits, HEAD and then the write on top of it, and the worktree stays as it was
// even when it holds an edit of the same file.
func TestLintDiffAtJudgesCommits(t *testing.T) {
	const rel = "docs/streams/x/brief.md"
	root := committed(t, rootWithFile(t, rel, "original\n"))
	if err := os.WriteFile(filepath.Join(root, rel), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := statusgenLintFn
	t.Cleanup(func() { statusgenLintFn = old })
	var seen []string
	statusgenLintFn = func(r string, o childOptions) ([]string, error) {
		seen = append(seen, at(r, o.rev, rel))
		return nil, nil
	}
	if _, err := lintDiffAt(root, rel, []byte("edited\n"), childOptions{}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, "") != "original\nedited\n" {
		t.Errorf("the runs read %q", seen)
	}
	if b, _ := os.ReadFile(filepath.Join(root, rel)); string(b) != "edited\n" {
		t.Errorf("the worktree holds %q", b)
	}
}

// TestLintDiffAtBeforeLintErrorPropagatesWithoutStaging: if the FIRST (pre-landing)
// statusgenLintFn call errors, lintDiffAt must return that error without ever touching the
// filesystem — there is nothing to stage if the baseline itself could not be established.
func TestLintDiffAtBeforeLintErrorPropagatesWithoutStaging(t *testing.T) {
	old := statusgenLintFn
	wantErr := deskkit.Unverifiable("statusgen is not on PATH", nil)
	statusgenLintFn = func(string, childOptions) ([]string, error) { return nil, wantErr }
	t.Cleanup(func() { statusgenLintFn = old })

	root := committed(t, t.TempDir())
	rel := "docs/streams/x/brief.md"
	_, err := lintDiffAt(root, rel, []byte("content\n"), childOptions{})
	if err != wantErr {
		t.Fatalf("lintDiffAt error = %v, want the before-lint error propagated unchanged", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(statErr) {
		t.Fatal("lintDiffAt staged a file despite the before-lint failing")
	}
}

// --- statusgenLintAt: the one real subprocess call ---

// fakeStatusgenOnPath writes an executable shell script named "statusgen" into a fresh
// directory and prepends it to PATH for the duration of the test — a real subprocess,
// without needing the actual statusgen binary present. Skipped on Windows: the shell-script
// shape does not apply there, and this package's other tests already run cross-platform.
func fakeStatusgenOnPath(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake statusgen does not apply on windows")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "statusgen")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatalf("write fake statusgen: %v", err)
	}
	oldPath := os.Getenv("PATH")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+oldPath)
}

// TestStatusgenLintAtNotOnPathIsUnverifiable: statusgen absent from PATH is could-not-check
// (Unverifiable), never a silent "no problems" pass — C-4 of the three-state instrument
// rule.
func TestStatusgenLintAtNotOnPathIsUnverifiable(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // a PATH with nothing on it
	_, err := statusgenLintAt(t.TempDir(), childOptions{})
	if err == nil {
		t.Fatal("statusgenLintAt with no statusgen on PATH returned nil error — want could-not-check")
	}
	var de *deskkit.DeskError
	if !asDeskError(err, &de) || de.Code != deskkit.ExitUnverifiable {
		t.Fatalf("error = %v, want an Unverifiable DeskError (exit %d)", err, deskkit.ExitUnverifiable)
	}
}

// TestStatusgenLintAtParsesProblemLines: a real subprocess exiting nonzero with PROBLEM:
// lines on stdout is the normal "problems found" outcome, not a runner failure — its
// PROBLEM lines come back verbatim and non-PROBLEM output is dropped.
func TestStatusgenLintAtParsesProblemLines(t *testing.T) {
	fakeStatusgenOnPath(t, `echo "statusgen: config echoed here"
echo "PROBLEM: docs/streams/x/brief.md: first problem"
echo "NOTICE: some notice, not a problem"
echo "PROBLEM: docs/streams/y/brief.md: second problem"
exit 1`)

	got, err := statusgenLintAt(t.TempDir(), childOptions{})
	if err != nil {
		t.Fatalf("statusgenLintAt: %v", err)
	}
	want := []string{
		"PROBLEM: docs/streams/x/brief.md: first problem",
		"PROBLEM: docs/streams/y/brief.md: second problem",
	}
	if len(got) != len(want) {
		t.Fatalf("problems = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("problems[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestStatusgenLintAtCleanExitNoProblems: exit 0 with no PROBLEM: lines reports clean.
func TestStatusgenLintAtCleanExitNoProblems(t *testing.T) {
	fakeStatusgenOnPath(t, `echo "LINT: PASS"
exit 0`)

	got, err := statusgenLintAt(t.TempDir(), childOptions{})
	if err != nil {
		t.Fatalf("statusgenLintAt: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("problems = %v, want none", got)
	}
}

// TestStatusgenLintAtStructuralFailureIsUnverifiable: the case the correctness review of
// #1083 caught. When the root is NOT a full, current checkout of the target repo (the
// scratchpad / bare-cwd invocation verify-desk's own skill documents), `statusgen --lint`
// exits nonzero on a STRUCTURAL failure — it cannot even read docs/streams, or a stream dir
// has no README.md — printing a `statusgen: …` diagnostic and `LINT: FAIL N problem(s)` but
// NO `PROBLEM:` line. The old parser folded that into "0 problems / clean", so the whole
// PROBLEM-diff guard silently no-opped on exactly the roots production hands it. It must be
// could-not-check (Unverifiable), never a silent pass.
//
// The scripts below reproduce the REAL statusgen v-on-this-branch output VERBATIM (captured
// by building the binary from this tree and running it against a root with no docs/streams
// and against a stream dir with no README) — not a hand-shaped stub that already prints in
// the wanted form, which is the stub-validation trap the review named: proving the parser
// accepts well-formed PROBLEM input never proves the real tool's structural-failure path.
func TestStatusgenLintAtStructuralFailureIsUnverifiable(t *testing.T) {
	cases := []struct {
		name   string
		script string
	}{
		{
			name: "no docs/streams tree",
			// Real output shape: `statusgen: reading <root>/docs/streams: open <root>/docs/streams: no such file or directory`
			script: `echo "assay-config: class=write source=config file /some/roster.env configured=true"
echo "statusgen: reading /scratch/root/docs/streams: open /scratch/root/docs/streams: no such file or directory" 1>&2
echo "LINT: FAIL 1 problem(s)" 1>&2
exit 1`,
		},
		{
			name: "stream dir has no README",
			// Real output shape: `statusgen: stream directory x has no README.md`
			script: `echo "assay-config: class=write source=config file /some/roster.env configured=true"
echo "statusgen: stream directory x has no README.md" 1>&2
echo "LINT: FAIL 1 problem(s)" 1>&2
exit 1`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeStatusgenOnPath(t, tc.script)
			got, err := statusgenLintAt(t.TempDir(), childOptions{})
			if err == nil {
				t.Fatalf("statusgenLintAt on a structural failure returned (problems=%v, nil err) — "+
					"want could-not-check; a nonzero exit with no PROBLEM lines must not fold into a clean report", got)
			}
			var de *deskkit.DeskError
			if !asDeskError(err, &de) || de.Code != deskkit.ExitUnverifiable {
				t.Fatalf("error = %v, want an Unverifiable DeskError (exit %d)", err, deskkit.ExitUnverifiable)
			}
			// The structural diagnostic must be carried through so the operator sees WHY
			// the landing could not be verified, not just that it could not.
			if !strings.Contains(de.Msg, "statusgen:") {
				t.Fatalf("Unverifiable message %q does not carry the statusgen structural diagnostic", de.Msg)
			}
		})
	}
}

// plantedRoot is a committed root of two streams with one brief each, after change was made to
// it. A nil change leaves it whole, "" as the text of a file takes the file away.
func plantedRoot(t *testing.T, change map[string]string) string {
	t.Helper()
	files := map[string]string{}
	for _, s := range []string{"alpha", "beta"} {
		files["docs/streams/"+s+"/README.md"] = "---\nstream: " + s + "\nstatus: active\npriority: P1\n---\n\n# S\n\n" +
			"| # | Brief | Wave | Status | PR | Reviewed | Verified |\n|---|---|---|---|---|---|---|\n| 01 | [One](brief-01-one.md) | 1 | todo | | | |\n"
		files["docs/streams/"+s+"/brief-01-one.md"] = "---\nschema: brief-v1\nbrief: " + s + "/01\ntitle: One\nwave: 1\ndepends: []\nunblocks: []\n" +
			"authored: 2026-09-22\neffort: S\ngate: model\nissues: []\nrisk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nsources: [fixture]\n---\n" +
			"# One\n\n## Verify\n| # | Check | Command | Expect |\n|---|---|---|---|\n| 1 | x | `true` | exit 0 |\n"
	}
	maps.Copy(files, change)
	root := t.TempDir()
	for rel, text := range files {
		if text != "" {
			writeFixtureFile(t, filepath.Join(root, filepath.FromSlash(rel)), text)
		}
	}
	return committed(t, root)
}

// TestStatusgenLintAtRealBinaryStructuralFailure asks this checkout's own statusgen, built here,
// so a change of what it says about a root that it cannot judge shows up in this test. One
// unreadable file that the rest of the board does not hang on is an ordinary PROBLEM.
func TestStatusgenLintAtRealBinaryStructuralFailure(t *testing.T) {
	landedStatusgenOnPath(t)
	const bad = "---\nid: [x\n---\n"
	gone := map[string]string{}
	for _, s := range []string{"alpha", "beta"} {
		gone["docs/streams/"+s+"/README.md"], gone["docs/streams/"+s+"/brief-01-one.md"] = "", ""
	}
	noStreams, noTree := maps.Clone(gone), maps.Clone(gone)
	noStreams["docs/streams/.keep"], noTree["other.txt"] = "x", "x"
	archived := func(readme, brief string) map[string]string {
		return map[string]string{"docs/archive/gamma/README.md": readme, "docs/archive/gamma/brief-01-one.md": brief}
	}
	// More notices of the same rule than the lint lists unasked, all before the one that counts.
	behind := archived("---\nstream: [x\n---\n", "---\nbrief: gamma/01\n---\n# One\n")
	for _, s := range []string{"a", "b", "c", "d", "e", "f"} {
		behind["docs/archive/"+s+"/README.md"] = "# x\n"
	}
	for name, tc := range map[string]struct {
		change map[string]string
		judged bool
	}{
		"no docs/streams":                  {change: noTree},
		"no stream in docs/streams":        {change: noStreams},
		"a stream without a README":        {change: map[string]string{"docs/streams/beta/README.md": ""}},
		"a dotted one without a README":    {change: map[string]string{"docs/streams/x.y/brief-01-one.md": "# x\n"}},
		"a README that does not parse":     {change: map[string]string{"docs/streams/beta/README.md": "---\nstream: [x\n---\n"}},
		"a README without frontmatter":     {change: map[string]string{"docs/streams/beta/README.md": "# x\n"}},
		"a brief that does not parse":      {change: map[string]string{"docs/streams/beta/brief-01-one.md": "---\nbrief: [x\n---\n"}},
		"a brief that never closes":        {change: map[string]string{"docs/streams/beta/brief-01-one.md": "---\nbrief: beta/01\n# x\n"}},
		"a finding":                        {change: map[string]string{"docs/streams/findings/F-1.md": bad}},
		"an archived README behind others": {change: behind},
		"an archived README":               {change: archived("---\nstream: [x\n---\n", "---\nbrief: gamma/01\n---\n# One\n")},
		"an archived brief":                {change: archived("---\nstream: gamma\nstatus: archived\n---\n# S\n", "---\nbrief: gamma/01\n# x\n")},
		"a whole board":                    {judged: true},
		"a record":                         {change: map[string]string{"docs/streams/beta/records/01/import.jsonl": "{x\n"}, judged: true},
		"a decision":                       {change: map[string]string{"docs/streams/decisions/DR-1.md": bad}, judged: true},
		"a requirement":                    {change: map[string]string{"docs/streams/requirements/R-1.md": bad}, judged: true},
	} {
		t.Run(name, func(t *testing.T) {
			root := plantedRoot(t, tc.change)
			rev, err := landingHead(root)
			if err != nil {
				t.Fatal(err)
			}
			got, err := statusgenLintAt(root, childOptions{rev: rev})
			if tc.judged {
				if err != nil {
					t.Fatalf("a root that statusgen can judge: %v", err)
				}
				if unreadable := slices.ContainsFunc(got, func(l string) bool { return strings.HasSuffix(l, " [unreadable]") }); unreadable != (tc.change != nil) {
					t.Fatalf("problems = %q", got)
				}
				return
			}
			var de *deskkit.DeskError
			if !asDeskError(err, &de) || de.Code != deskkit.ExitUnverifiable {
				t.Fatalf("problems = %q, error = %v, want could-not-check", got, err)
			}
		})
	}
}

// TestStatusgenLintAtUnjudgedRoot: a run that did not judge the root is could-not-check whatever
// PROBLEM lines it printed. The rule's id and the path count only in their own place in the line.
func TestStatusgenLintAtUnjudgedRoot(t *testing.T) {
	const ordinary = "PROBLEM: alpha/01 (unblocks): unblocks is missing: want a list of text. [brief-schema]"
	for _, tc := range []struct {
		name, line string
		exit       int
		judged     bool
	}{
		{"no stream", "PROBLEM: docs/streams (streams): no stream was found here: check the root, or pass allow-empty-root. [empty-root]", 1, false},
		{"the board's conversion", "PROBLEM: docs/streams (the conversion of the board in 012345678: x): it could not be read: the conversion of the board in 012345678: x. [unreadable]", 1, false},
		{"configuration refused", ordinary, 5, false},
		{"could not check", ordinary, 2, false},
		{"stopped", ordinary, 6, false},
		{"an archived README beside a pass", "NOTICE: docs/archive/gamma/README.md (yaml: x): could-not-check: it was not checked: yaml: x. [not-checked]", 0, false},
		{"an ordinary problem", ordinary, 1, true},
		{"text that names the rule", "PROBLEM: alpha/01 (title): title says docs/streams (x): no stream [empty-root] [brief-schema]", 1, true},
		{"text that names a stream", "PROBLEM: docs/streams/beta/records/01 (docs/streams/alpha): it could not be read: docs/streams/alpha/README.md. [unreadable]", 1, true},
		{"another rule about a README", "PROBLEM: docs/streams/beta/README.md (stream): it could not be read: x. [unreadable] [stream-schema]", 1, true},
		{"one intake entry", "PROBLEM: docs/streams/intake/IN-1.md (yaml: x): it could not be read: yaml: x. [unreadable]", 1, true},
		{"the checks of one brief", "PROBLEM: docs/streams/beta/brief-01-one.md (checks: x): it could not be read: checks: x. [unreadable]", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeStatusgenOnPath(t, "cat <<'E'\n"+ordinary+"\n"+tc.line+"\nLINT: FAIL 2 problem(s)\nE\nexit "+strconv.Itoa(tc.exit))
			got, err := statusgenLintAt(t.TempDir(), childOptions{})
			if tc.judged {
				if err != nil || !slices.Equal(got, []string{ordinary, tc.line}) {
					t.Fatalf("problems = %q, error = %v, want both lines", got, err)
				}
				return
			}
			if !deskkit.IsUnverifiable(err) || got != nil {
				t.Fatalf("problems = %q, error = %v, want could-not-check", got, err)
			}
		})
	}
}

// TestStatusgenLintAtPassesRootAndNeutralCwd: statusgen is invoked with --root <the exact
// dir given> and from a NEUTRAL cwd (os.TempDir()) — never the calling process's own cwd —
// mirroring deskpreflight's runStatusgenLint (cmd/deskpreflight/main.go).
func TestStatusgenLintAtPassesRootAndNeutralCwd(t *testing.T) {
	target := t.TempDir()

	// pwd -P inside the script resolves through any symlink (macOS's /tmp -> /private/tmp),
	// so compare against the same resolution rather than os.TempDir()'s raw string.
	wantCwd, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks(os.TempDir()): %v", err)
	}

	// statusgenLintAt only returns PROBLEM: lines, so capture the script's own report through
	// a temp file instead of trying to read it back from the return value.
	report := filepath.Join(t.TempDir(), "report.txt")
	fakeStatusgenOnPath(t, `echo "ARGS: $@" > `+report+`
echo "CWD: $(pwd -P)" >> `+report+`
exit 0`)

	if _, err := statusgenLintAt(target, childOptions{}); err != nil {
		t.Fatalf("statusgenLintAt: %v", err)
	}
	out, rerr := os.ReadFile(report)
	if rerr != nil {
		t.Fatalf("read report: %v", rerr)
	}
	gotWantRoot, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatalf("EvalSymlinks(target): %v", err)
	}
	if !strings.Contains(string(out), "ARGS: --root "+gotWantRoot+" --lint") &&
		!strings.Contains(string(out), "ARGS: --root "+target+" --lint") {
		t.Fatalf("report missing the expected --root/--lint args: %s", out)
	}
	if !strings.Contains(string(out), "CWD: "+wantCwd) {
		t.Fatalf("report shows the wrong cwd, want the neutral os.TempDir(): %s", out)
	}
}

// asDeskError is errors.As without importing "errors" twice across this file's tests —
// small local helper matching how the rest of this package checks typed exit codes.
func asDeskError(err error, target **deskkit.DeskError) bool {
	de, ok := err.(*deskkit.DeskError)
	if !ok {
		return false
	}
	*target = de
	return true
}

// captureLintDiffNotices points lintDiffStderr at a buffer for one test.
func captureLintDiffNotices(t *testing.T) *bytes.Buffer {
	t.Helper()
	old := lintDiffStderr
	var buf bytes.Buffer
	lintDiffStderr = &buf
	t.Cleanup(func() { lintDiffStderr = old })
	return &buf
}

const (
	otherInclude = "PROBLEM: example-other/54: protected table: acceptance transition: could-not-check repository authority: repository origin authority is unavailable: an include may affect authority"
	otherForge   = "PROBLEM: example-other/54: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	thirdForge   = "PROBLEM: example-third/37: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	// The chained Acceptance-Transition form: statusgen returns it without the
	// "protected table: " wrapper, numbered by link.
	chainForge = "PROBLEM: example-other/54: acceptance transition: link 1: could-not-check human authority: --acceptance-forge is required"
	chainRepo  = "PROBLEM: example-third/37: acceptance transition: link 2: could-not-check repository authority: repository origin authority is unavailable: an include may affect authority"
	chainHuman = "PROBLEM: example-third/37: acceptance transition: link 12: could-not-check human authority: example detail"
	// The Evidence-repair approval read, inside either form, named by its repair
	// commit's first 12 hex digits.
	repairChain  = "PROBLEM: example-other/54: acceptance transition: link 2: evidence repair 0123456789ab: could-not-check human authority: example detail"
	repairLegacy = "PROBLEM: example-third/37: protected table: acceptance transition: evidence repair 0123456789ab: could-not-check human authority: example detail"
)

// An unchanged brief's could-not-check that only the after run printed is not this
// landing's: it is reported on stderr and does not refuse. Both #6581 shapes: an Evidence
// landing on another brief, and an outcome record for another brief; and the chained
// acceptance-transition form of the same reads.
//
// regression: #6581
func TestUntouchedCouldNotCheck(t *testing.T) {
	for _, tc := range []struct {
		target string
		before []string
		after  []string
	}{
		{"docs/streams/example-stream/brief-12-example.md", nil, []string{otherInclude}},
		{"docs/streams/verify-outcomes/example-outcome/24-20261116T013825Z-bbe7ddc7f052.json",
			[]string{otherInclude}, []string{otherForge, thirdForge}},
		{"docs/streams/example-stream/brief-12-example.md", nil, []string{chainForge, chainRepo, chainHuman}},
		{"docs/streams/example-stream/brief-12-example.md", nil, []string{repairChain, repairLegacy}},
	} {
		stubStatusgenLint(t, tc.before, tc.after)
		notices := captureLintDiffNotices(t)
		introduced, err := lintDiffAt(committed(t, t.TempDir()), tc.target, []byte("x\n"), childOptions{})
		if err != nil {
			t.Fatalf("%s: lintDiffAt: %v", tc.target, err)
		}
		if len(introduced) != 0 {
			t.Fatalf("%s: introduced = %v, want none (could-not-check on an untouched brief)", tc.target, introduced)
		}
		for _, p := range tc.after {
			if !strings.Contains(notices.String(), p) {
				t.Fatalf("%s: stderr does not report %q:\n%s", tc.target, p, notices.String())
			}
		}
	}
}

// A real finding still refuses beside an excused could-not-check, and so does a
// could-not-check on the brief the landing writes, or on any brief when the landing's
// path names no brief or stream. A finding that is not a could-not-check refuses on a
// brief the landing does not write too — on an outcome record as well, which the
// closure gate's foreign split (splitClosureProblems) hands to this diff — and so does
// one that only quotes the marker out of brief text. Only the known could-not-check
// producers are excused; other protected-table findings refuse, including the numbered
// protected-acceptance-row shape.
//
// regression: #6581
func TestIntroducedStillRefused(t *testing.T) {
	real := "PROBLEM: example-stream/12: Evidence row #3: backticked path \"../x\" does not exist"
	own := "PROBLEM: example-stream/12: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	ownChain := "PROBLEM: example-stream/12: acceptance transition: link 1: could-not-check human authority: --acceptance-forge is required"
	foreignReal := "PROBLEM: example-other/54: Evidence row #3: backticked path \"../x\" does not exist"
	quoted := "PROBLEM: example-other/54: Evidence row #2: cell reads \"x: could-not-check y\""
	rowDrift := "PROBLEM: example-other/54: protected table: original row x: could-not-check y differs from its delivered definition; a changed original row needs an Acceptance-Transition record and its approval"
	rowState := "PROBLEM: example-other/54: protected acceptance row x: could-not-check y: fail"
	rowNumbered := "PROBLEM: example-other/54: protected acceptance row 2: could-not-check y: fail"
	ownRepair := "PROBLEM: example-stream/12: acceptance transition: link 1: evidence repair 0123456789ab: could-not-check human authority: example detail"
	outcome := "docs/streams/verify-outcomes/example-outcome/24-20261116T013825Z-bbe7ddc7f052.json"
	for _, tc := range []struct {
		target string
		after  []string
		want   []string
	}{
		{"docs/streams/example-stream/brief-12-example.md", []string{otherInclude, real}, []string{real}},
		{"docs/streams/example-stream/brief-12-example.md", []string{own}, []string{own}},
		{"docs/streams/verify-outcomes/example-stream/12-20261116T013825Z-bbe7ddc7f052.json", []string{own}, []string{own}},
		{"docs/streams/example-stream/brief-12-example.md", []string{otherInclude, foreignReal}, []string{foreignReal}},
		{outcome, []string{otherForge, foreignReal}, []string{foreignReal}},
		{"docs/streams/example-stream/brief-12-example.md", []string{quoted}, []string{quoted}},
		{"docs/streams/example-stream/brief-12-example.md", []string{ownChain}, []string{ownChain}},
		{"docs/streams/example-stream/brief-12-example.md", []string{rowDrift}, []string{rowDrift}},
		{"docs/streams/example-stream/brief-12-example.md", []string{rowState}, []string{rowState}},
		{"docs/streams/example-stream/brief-12-example.md", []string{rowNumbered}, []string{rowNumbered}},
		{"docs/streams/example-stream/notes.md", []string{otherInclude}, []string{otherInclude}},
		{"docs/README.md", []string{otherInclude}, []string{otherInclude}},
		{"docs/streams/example-stream/brief-12-example.md", []string{ownRepair}, []string{ownRepair}},
	} {
		stubStatusgenLint(t, nil, tc.after)
		captureLintDiffNotices(t)
		introduced, err := lintDiffAt(committed(t, t.TempDir()), tc.target, []byte("x\n"), childOptions{})
		if err != nil {
			t.Fatalf("%s: lintDiffAt: %v", tc.target, err)
		}
		if strings.Join(introduced, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s: introduced = %v, want %v", tc.target, introduced, tc.want)
		}
	}
}

// Each tightening of the known-producer allow-list refuses a near miss on a brief the
// write does not touch: the start anchor (a producer prefix quoted mid-line, or as a
// protected acceptance row's id), the authority tail (an unlisted could-not-check
// reason), the link number (non-numeric, zero, zero-padded), and the repair commit id
// (too short, too long, upper case, missing).
//
// regression: #6581
func TestCouldNotCheckAllowListExact(t *testing.T) {
	target := "docs/streams/example-stream/brief-12-example.md"
	for _, p := range []string{
		// anchor
		"PROBLEM: example-other/54: Evidence row #2: cell reads \"acceptance transition: link 1: could-not-check human authority: x\"",
		"PROBLEM: example-other/54: Evidence row #2: cell reads \"protected table: acceptance transition: evidence repair 0123456789ab: could-not-check human authority: x\"",
		"PROBLEM: example-other/54: protected acceptance row acceptance transition: link 1: could-not-check human authority: x: fail",
		// authority tail
		"PROBLEM: example-other/54: acceptance transition: link 1: could-not-check history: x",
		"PROBLEM: example-other/54: protected table: acceptance transition: evidence repair 0123456789ab: could-not-check approval text: x",
		// link number
		"PROBLEM: example-other/54: acceptance transition: link x: could-not-check human authority: x",
		"PROBLEM: example-other/54: acceptance transition: link 0: could-not-check human authority: x",
		"PROBLEM: example-other/54: acceptance transition: link 01: could-not-check human authority: x",
		// repair commit id
		"PROBLEM: example-other/54: acceptance transition: link 1: evidence repair 0123456789a: could-not-check human authority: x",
		"PROBLEM: example-other/54: acceptance transition: link 1: evidence repair 0123456789abc: could-not-check human authority: x",
		"PROBLEM: example-other/54: acceptance transition: link 1: evidence repair 0123456789AB: could-not-check human authority: x",
		"PROBLEM: example-other/54: acceptance transition: link 1: evidence repair: could-not-check human authority: x",
	} {
		stubStatusgenLint(t, nil, []string{p})
		captureLintDiffNotices(t)
		introduced, err := lintDiffAt(committed(t, t.TempDir()), target, []byte("x\n"), childOptions{})
		if err != nil {
			t.Fatalf("lintDiffAt: %v", err)
		}
		if len(introduced) != 1 || introduced[0] != p {
			t.Errorf("not refused: %s (introduced = %v)", p, introduced)
		}
	}
}

// A refusal prints the before-landing set beside the introduced lines, so a changed line
// on a brief shows as a change, not only as an addition.
//
// regression: #6581
func TestRefusalPrintsBeforeSet(t *testing.T) {
	target := "docs/streams/example-stream/brief-12-example.md"
	before := "PROBLEM: example-stream/12: protected table: acceptance transition: could-not-check repository authority: repository origin authority is unavailable: an include may affect authority"
	after := "PROBLEM: example-stream/12: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	stubStatusgenLint(t, []string{before}, []string{after})
	notices := captureLintDiffNotices(t)
	introduced, err := lintDiffAt(committed(t, t.TempDir()), target, []byte("x\n"), childOptions{})
	if err != nil {
		t.Fatalf("lintDiffAt: %v", err)
	}
	if len(introduced) != 1 || introduced[0] != after {
		t.Fatalf("introduced = %v, want [%s]", introduced, after)
	}
	for _, want := range []string{
		"deskevidence: lint delta for " + target + ": 1 PROBLEM line(s) before this landing, 1 introduced",
		"  before: " + before,
		"  introduced: " + after,
	} {
		if !strings.Contains(notices.String(), want+"\n") {
			t.Fatalf("stderr lacks %q:\n%s", want, notices.String())
		}
	}
}

// Pins TODAY's behaviour when one brief's could-not-check changes class (different
// wording) between the before and after runs. The diff is on exact lines, so the after
// line is new. On a brief the landing does not write it is excused with a NOTICE; on the
// landing's own brief it is counted as introduced and refuses. This test records that
// behaviour; it is not a ruling that it is right.
//
// regression: #6581
func TestCouldNotCheckClassChange(t *testing.T) {
	const (
		ownTarget   = "docs/streams/example-stream/brief-12-example.md"
		otherTarget = "docs/streams/example-third/brief-37-example.md"
	)
	ownBefore := "PROBLEM: example-stream/12: protected table: acceptance transition: could-not-check repository authority: repository origin authority is unavailable: an include may affect authority"
	ownAfter := "PROBLEM: example-stream/12: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	for _, tc := range []struct {
		name   string
		target string
		want   []string
	}{
		{"untouched brief: excused", otherTarget, nil},
		{"own brief: refused", ownTarget, []string{ownAfter}},
	} {
		stubStatusgenLint(t, []string{ownBefore}, []string{ownAfter})
		notices := captureLintDiffNotices(t)
		introduced, err := lintDiffAt(committed(t, t.TempDir()), tc.target, []byte("x\n"), childOptions{})
		if err != nil {
			t.Fatalf("%s: lintDiffAt: %v", tc.name, err)
		}
		if strings.Join(introduced, "\n") != strings.Join(tc.want, "\n") {
			t.Fatalf("%s: introduced = %v, want %v", tc.name, introduced, tc.want)
		}
		if tc.want == nil && !strings.Contains(notices.String(), "NOTICE: not counted as introduced") {
			t.Fatalf("%s: no NOTICE on stderr:\n%s", tc.name, notices.String())
		}
	}
}

// Attribution is by statusgen's brief key, normalised as the closure gate's
// splitClosureProblems normalises it: a board README write owns its whole stream and
// excuses only other streams; a letter-suffixed brief and a zero-padded key are named;
// and nothing is excused while either run reports a stream whose frontmatter name
// differs from its directory, since the scope (directory) and the line (frontmatter)
// could not then be matched.
//
// regression: #6581
func TestAttributionScopes(t *testing.T) {
	sibling := "PROBLEM: example-stream/30: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	suffixOwn := "PROBLEM: example-stream/12a: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	paddedOwn := "PROBLEM: example-stream/012: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	renamed := "PROBLEM: example-renamed/12: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required"
	mismatch := "PROBLEM: docs/streams/example-stream: frontmatter stream \"example-renamed\" != directory name \"example-stream\""
	brief12 := "docs/streams/example-stream/brief-12-example.md"
	for _, tc := range []struct {
		name, target  string
		before, after []string
		want          []string
	}{
		{"readme: other stream excused", "docs/streams/example-stream/README.md", nil, []string{otherInclude}, nil},
		{"readme: own stream refused", "docs/streams/example-stream/README.md", nil, []string{sibling}, []string{sibling}},
		{"suffixed: foreign excused", "docs/streams/example-stream/brief-12a-example.md", nil, []string{otherForge}, nil},
		{"suffixed: own refused", "docs/streams/example-stream/brief-12a-example.md", nil, []string{suffixOwn}, []string{suffixOwn}},
		{"padded key: own refused", brief12, nil, []string{paddedOwn}, []string{paddedOwn}},
		{"mismatch before: refused", brief12, []string{mismatch}, []string{mismatch, renamed}, []string{renamed}},
		{"mismatch after: refused", brief12, nil, []string{mismatch, otherInclude}, []string{mismatch, otherInclude}},
	} {
		stubStatusgenLint(t, tc.before, tc.after)
		captureLintDiffNotices(t)
		introduced, err := lintDiffAt(committed(t, t.TempDir()), tc.target, []byte("x\n"), childOptions{})
		if err != nil {
			t.Fatalf("%s: lintDiffAt: %v", tc.name, err)
		}
		if strings.Join(introduced, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s: introduced = %v, want %v", tc.name, introduced, tc.want)
		}
	}
}
