package deskkit

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func TestVersionUnpinned(t *testing.T) {
	oldS, oldB := SourceSHA, BuiltAt
	t.Cleanup(func() { SourceSHA, BuiltAt = oldS, oldB })

	SourceSHA, BuiltAt = "", ""
	s, b := Version()
	if s != "unpinned" || b != "unpinned" {
		t.Fatalf("Version() = %q,%q, want unpinned,unpinned", s, b)
	}
	if IsPinned() {
		t.Fatalf("IsPinned() = true for empty stamp")
	}
	var buf bytes.Buffer
	WarnIfUnpinned(&buf)
	if !strings.Contains(buf.String(), "UNPINNED") {
		t.Fatalf("WarnIfUnpinned did not warn: %q", buf.String())
	}
}

func TestVersionPinned(t *testing.T) {
	oldS, oldB := SourceSHA, BuiltAt
	t.Cleanup(func() { SourceSHA, BuiltAt = oldS, oldB })

	SourceSHA, BuiltAt = "abc1234", "2026-07-10T00:00:00Z"
	s, b := Version()
	if s != "abc1234" || b != "2026-07-10T00:00:00Z" {
		t.Fatalf("Version() = %q,%q, want the stamped values", s, b)
	}
	if !IsPinned() {
		t.Fatalf("IsPinned() = false for stamped binary")
	}
	var buf bytes.Buffer
	WarnIfUnpinned(&buf)
	if buf.Len() != 0 {
		t.Fatalf("WarnIfUnpinned wrote %q for a pinned binary", buf.String())
	}
}

// TestReleaseTagOrDev pins the pin-checkability contract for desk-tools: a build
// stamped with a release tag reports it, and an UNSTAMPED build answers "dev"
// rather than inventing a release number — mirroring statusgen's default. A
// binary that cannot say which release it is makes a stale install
// indistinguishable from a current one.
func TestReleaseTagOrDev(t *testing.T) {
	old := ReleaseTag
	t.Cleanup(func() { ReleaseTag = old })

	ReleaseTag = ""
	if got := ReleaseTagOrDev(); got != "dev" {
		t.Errorf("unstamped ReleaseTagOrDev() = %q, want dev — an unstamped build must not claim a release", got)
	}
	ReleaseTag = "desk-tools/v9.9.9"
	if got := ReleaseTagOrDev(); got != "desk-tools/v9.9.9" {
		t.Errorf("stamped ReleaseTagOrDev() = %q, want the stamped tag", got)
	}
	// The tag stamp is additive: it must not change which builds are pinned.
	SourceSHA, BuiltAt = "", ""
	if IsPinned() {
		t.Errorf("IsPinned() = true off the ReleaseTag stamp alone — the tag must not change pinned-ness")
	}
	SourceSHA, BuiltAt = "", "" // leave cleared; TestVersion* set their own
}

// releaseWorkflowPath is the release workflow that builds and packages
// desk-tools: .github/workflows/release.yml, the umbrella release. (This guard
// once read a release-desk.yml this repository never carried, so it skipped on
// every run and guarded nothing — see fixture_skip_test.go's class guard.)
var releaseWorkflowPath = filepath.Join("..", "..", "..", "..", ".github", "workflows", "release.yml")

// deskToolsBuildStepName is the release.yml step that cross-compiles and
// packages the desk-tools binaries — the step whose ldflags must carry the
// ReleaseTag stamp.
const deskToolsBuildStepName = "Build and package desk-tools binaries"

// deskkitPkgFromGoMod derives the -X symbol prefix from tools/desk/go.mod, so a
// module rename that leaves the workflow stamping the OLD path (which the Go
// linker silently ignores) reddens the guard instead of passing it.
func deskkitPkgFromGoMod(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("tools/desk/go.mod not readable: %v", err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if mod, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(mod) + "/internal/deskkit"
		}
	}
	t.Fatal("tools/desk/go.mod carries no module line")
	return ""
}

// workflowStep returns the text of the release.yml step named name — from its
// `- name:` line up to the next step at the same indentation — or "" when the
// workflow carries no such step.
func workflowStep(wf, name string) string {
	lines := strings.Split(wf, "\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		if trimmed != "- name: "+name {
			continue
		}
		indent := line[:len(line)-len(trimmed)]
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], indent+"- ") {
				end = j
				break
			}
		}
		return strings.Join(lines[i:end], "\n")
	}
	return ""
}

// releaseTagStampProblems reports every way the desk-tools build step in wf
// fails to stamp deskkit.ReleaseTag from the resolved release tag. It checks
// the STEP, not the whole file: the stamp appears in comments too, and
// RELEASE_TAG feeds other steps, so a whole-file substring match stays green
// with the real stamp deleted or pointed at the wrong value.
func releaseTagStampProblems(wf, deskkitPath string) []string {
	step := workflowStep(wf, deskToolsBuildStepName)
	if step == "" {
		return []string{"release.yml has no \"" + deskToolsBuildStepName + "\" step — nothing builds desk-tools, so nothing stamps it"}
	}
	var problems []string
	// Only a non-comment line counts: a comment naming the stamp stamps nothing.
	var code []string
	for _, line := range strings.Split(step, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code = append(code, line)
		}
	}
	body := strings.Join(code, "\n")
	stamp := "-X " + deskkitPath + ".ReleaseTag=${RELEASE_TAG}"
	// The stamp must sit INSIDE the LDFLAGS assignment: the same text anywhere
	// else in the step (an echo, a log line) stamps nothing.
	assign, after := ldflagsAssignment(code)
	switch {
	case assign == "":
		problems = append(problems, "the desk-tools build step has no `LDFLAGS=\"…\"` assignment — nothing carries `"+stamp+"` to the linker")
	case !strings.Contains(assign, stamp):
		problems = append(problems, "the desk-tools build step's LDFLAGS assignment does not carry `"+stamp+"` — released binaries would report \"dev\" (or a value that is not the release tag) and defeat pin checks")
	}
	// The stamp is fed from the RESOLVED release tag, via env: — never a
	// ${{ }} splice inside run:, and never a literal.
	if !strings.Contains(body, "RELEASE_TAG: ${{ needs.resolve.outputs.tag }}") {
		problems = append(problems, "the desk-tools build step does not set RELEASE_TAG from needs.resolve.outputs.tag in env: — the stamped value would not be the resolved release tag")
	}
	// The stamped LDFLAGS must actually reach the build — after the assignment,
	// and without being reassigned or unset in between.
	build := -1
	for i := after; assign != "" && i < len(code); i++ {
		if strings.Contains(code[i], `-ldflags "$LDFLAGS"`) {
			build = i
			break
		}
	}
	switch {
	case build < 0:
		problems = append(problems, "the desk-tools build step does not pass $LDFLAGS to go build after assigning it — the stamp would be computed and discarded")
	default:
		for _, line := range code[after:build] {
			if ldflagsClobber.MatchString(line) {
				problems = append(problems, "the desk-tools build step reassigns LDFLAGS before go build ("+strings.TrimSpace(line)+") — the stamped value never reaches the linker")
			}
		}
	}
	return problems
}

// ldflagsClobber matches a shell line that reassigns, appends to or unsets
// LDFLAGS — anything that would change the value go build receives.
var ldflagsClobber = regexp.MustCompile(`(^|[\s;&|(])((export|local|declare|readonly)\s+)?LDFLAGS\+?=|\bunset\s+(-v\s+)?LDFLAGS\b`)

// ldflagsAssignment returns the text of the first `LDFLAGS="…"` assignment in
// code (joined with its backslash-continued lines) and the index of the first
// line after it, or "" when there is none.
func ldflagsAssignment(code []string) (string, int) {
	for i, line := range code {
		if !strings.HasPrefix(strings.TrimSpace(line), `LDFLAGS="`) {
			continue
		}
		j := i
		for j < len(code)-1 && strings.HasSuffix(strings.TrimRight(code[j], " "), `\`) {
			j++
		}
		return strings.Join(code[i:j+1], "\n"), j + 1
	}
	return "", len(code)
}

// TestVersionStampedFromReleaseWorkflow is the workflow assertion for the
// desk-tools release stamp (mirrors statusgen/wiring/releasestamp_test.go's "release
// workflow stamps the tag" subtest). The `-X …deskkit.ReleaseTag=$RELEASE_TAG`
// stamp is the whole mechanism that maps a running desk-tools binary back to
// its release; a release built without it ships binaries that answer "dev" and
// silently defeat every pin check. This test goes RED if the stamp is removed
// from release.yml's desk-tools build step, moved out of the LDFLAGS
// assignment (an echo of the stamp stamps nothing), fed a value other than the
// resolved release tag, or kept from the go build (LDFLAGS not passed, or
// reassigned or unset before the build).
//
// It is DELIBERATELY a distinct, named test: internal/deskkit already carries
// TestVersionUnpinned / TestVersionPinned, so a Verify row matching `-run
// Version` would pass today without this stamp ever being wired.
func TestVersionStampedFromReleaseWorkflow(t *testing.T) {
	skipIfFixtureAbsent(t, releaseWorkflowPath,
		".github/ is not part of this repository's published file set")
	raw, err := os.ReadFile(releaseWorkflowPath)
	if err != nil {
		t.Fatalf("release workflow not readable at %s: %v", releaseWorkflowPath, err)
	}
	for _, p := range releaseTagStampProblems(string(raw), deskkitPkgFromGoMod(t)) {
		t.Errorf("release.yml: %s", p)
	}
}

// TestReleaseTagStampMissingIsCaught is the mutation control for the guard
// above, in TestReleaseAuthorizerStampMissingIsCaught's shape: each guarded
// piece of the stamp is broken in a copy of release.yml, and EVERY break must
// make releaseTagStampProblems report a problem. A guard that still passes with
// its guarded text removed guards nothing; this proves it can fail on every
// suite execution, not only inside a mutation harness.
func TestReleaseTagStampMissingIsCaught(t *testing.T) {
	skipIfFixtureAbsent(t, releaseWorkflowPath,
		".github/ is not part of this repository's published file set")
	raw, err := os.ReadFile(releaseWorkflowPath)
	if err != nil {
		t.Fatalf("release workflow not readable at %s: %v", releaseWorkflowPath, err)
	}
	wf := string(raw)
	pkg := deskkitPkgFromGoMod(t)

	// Positive control on the intact tree first, or the mutations prove nothing.
	if problems := releaseTagStampProblems(wf, pkg); len(problems) != 0 {
		t.Fatalf("the intact release.yml already reports problems (%v) — fix the stamp before proving the check can catch its absence", problems)
	}

	// Every mutation but the rename is applied INSIDE the desk-tools build step:
	// RELEASE_TAG and -ldflags "$LDFLAGS" also appear in other steps, so a
	// whole-file replace could hit a sibling step and leave this one intact.
	step := workflowStep(wf, deskToolsBuildStepName)
	stamp := "-X " + pkg + ".ReleaseTag=${RELEASE_TAG}"
	for _, m := range []struct {
		name, from, to string
		wholeFile      bool
		also           [2]string // an optional second in-step edit, applied after the first
	}{
		{name: "stamp removed", from: stamp, to: ""},
		{name: "stamp fed the commit, not the tag", from: stamp, to: "-X " + pkg + ".ReleaseTag=${SHA_SHORT}"},
		{name: "stamp fed a literal", from: stamp, to: "-X " + pkg + ".ReleaseTag=dev"},
		{name: "stamp on the wrong package", from: stamp, to: "-X " + pkg + "x.ReleaseTag=${RELEASE_TAG}"},
		{name: "stamp commented out", from: "                   " + stamp, to: "#                  " + stamp},
		{name: "RELEASE_TAG not from the resolved tag", from: "RELEASE_TAG: ${{ needs.resolve.outputs.tag }}", to: "RELEASE_TAG: v0.0.0"},
		{name: "LDFLAGS not passed to go build", from: `go build -ldflags "$LDFLAGS" \`, to: `go build \`},
		{name: "stamp moved out of LDFLAGS into an echo", from: stamp, to: "", also: [2]string{`root="$PWD"`, "echo \"" + stamp + "\"\n          root=\"$PWD\""}},
		{name: "LDFLAGS reassigned before go build", from: `root="$PWD"`, to: "LDFLAGS=\"\"\n          root=\"$PWD\""},
		{name: "LDFLAGS unset before go build", from: `root="$PWD"`, to: "unset LDFLAGS\n          root=\"$PWD\""},
		{name: "desk-tools build step renamed away", from: "- name: " + deskToolsBuildStepName, to: "- name: Build something else", wholeFile: true},
	} {
		src := step
		if m.wholeFile {
			src = wf
		}
		if !strings.Contains(src, m.from) {
			t.Errorf("%s: guarded text %q is not in the desk-tools build step — the mutation control and the workflow have drifted apart", m.name, m.from)
			continue
		}
		mutated := strings.Replace(src, m.from, m.to, 1)
		if m.also[0] != "" {
			if !strings.Contains(mutated, m.also[0]) {
				t.Errorf("%s: second guarded text %q is not in the desk-tools build step — the mutation control and the workflow have drifted apart", m.name, m.also[0])
				continue
			}
			mutated = strings.Replace(mutated, m.also[0], m.also[1], 1)
		}
		if !m.wholeFile {
			mutated = strings.Replace(wf, step, mutated, 1)
		}
		if problems := releaseTagStampProblems(mutated, pkg); len(problems) == 0 {
			t.Errorf("%s was NOT caught — the release-stamp guard passes with the stamp broken, so it guards nothing", m.name)
		}
	}
}

// TestCellctlPackagedInReleaseWorkflow guards #850: cellctl must ship inside
// desk-tools-<platform>.tar.gz, stamped with the release tag.
//
// The CLAIM is unchanged; the MECHANISM changed when cellctl was ported to Go. It used to be a
// hand-maintained shell script the workflow `sed`-stamped and copied in as a packaging
// EXCEPTION. It is now tools/desk/cmd/cellctl, so the generic batched `go build ./cmd/...` builds
// and stages it like every other verb, and `-X main.cellctlVersion` in the shared LDFLAGS stamps
// it the way -ldflags stamps the rest. This test goes RED if either half regresses: the package
// disappearing (nothing to build, nothing in the tarball) or the stamp being dropped (a released
// copy reporting "dev", which defeats `cellctl --version`).
// regression: #138
func TestCellctlPackagedInReleaseWorkflow(t *testing.T) {
	// internal/deskkit sits at tools/desk/internal/deskkit; the repo root is four
	// levels up.
	root := filepath.Join("..", "..", "..", "..")
	path := filepath.Join(root, ".github", "workflows", "release.yml")
	skipIfFixtureAbsent(t, path,
		".github/ is not part of this repository's published file set")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("release workflow not readable at %s: %v", path, err)
	}
	wf := string(raw)
	// The package is what makes cellctl one of the cmd/*/ builds. Without it the batch has
	// nothing to build and the tarball carries no cellctl at all.
	if _, serr := os.Stat(filepath.Join(root, "tools", "desk", "cmd", "cellctl")); serr != nil {
		t.Errorf("tools/desk/cmd/cellctl is missing (%v) — cellctl would ship nowhere (#850)", serr)
	}
	step := workflowStep(wf, deskToolsBuildStepName)
	batch := regexp.MustCompile(`(?m)^\s*GOOS="\$os" GOARCH="\$arch" go build -ldflags "\$LDFLAGS" \\\n\s*-o "\$stage/" \./cmd/\.\.\.\s*$`)
	if batch.MatchString(strings.Replace(step, "./cmd/...", "./cmd/deskpr", 1)) {
		t.Error("batch guard accepted a planted single-command build")
	}
	if !batch.MatchString(step) {
		t.Error("release.yml no longer builds every tools/desk/cmd/*/ — cellctl ships only because it is one of them (#850)")
	}
	if !strings.Contains(wf, "-X main.cellctlVersion=${RELEASE_TAG}") {
		t.Error("release.yml does not stamp main.cellctlVersion with the release tag — a released cellctl would report \"dev\" and defeat `cellctl --version` (#850)")
	}
	// The packaging EXCEPTION is gone and must not come back: a sed-stamped script copied in
	// beside the binaries is exactly the drift the Go port retired.
	if strings.Contains(wf, "CELLCTL_VERSION") {
		t.Error("release.yml still sed-stamps CELLCTL_VERSION — the shell-script packaging exception was removed when cellctl was ported to Go; it is stamped by -ldflags like every other verb")
	}
}

// TestVersionBuildInfoFallback: a binary whose link-time stamp is empty reports the
// toolchain-embedded vcs.revision / vcs.time instead of "unpinned"; a set stamp wins; a binary
// with no VCS information stays explicitly "unpinned". IsPinned keys on the link-time stamp
// alone, so the fallback never turns an unstamped build into a pinned one.
// regression: F-release-binary-unpinned
func TestVersionBuildInfoFallback(t *testing.T) {
	oldS, oldB, oldR := SourceSHA, BuiltAt, readBuildInfo
	t.Cleanup(func() { SourceSHA, BuiltAt, readBuildInfo = oldS, oldB, oldR })

	rev := strings.Repeat("0123456789abcdef", 3)[:40]
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: rev},
			{Key: "vcs.time", Value: "2026-10-20T01:32:51Z"},
		}}, true
	}
	SourceSHA, BuiltAt = "", ""
	if s, b := Version(); s != rev[:12] || b != "2026-10-20T01:32:51Z" {
		t.Errorf("empty stamp: Version() = %q,%q, want the build-info revision and time", s, b)
	}
	if IsPinned() {
		t.Errorf("IsPinned() = true for an unstamped build — the fallback must not pin it")
	}

	SourceSHA, BuiltAt = "abc1234", "2026-07-10T00:00:00Z"
	if s, b := Version(); s != "abc1234" || b != "2026-07-10T00:00:00Z" {
		t.Errorf("stamped: Version() = %q,%q, want the link-time stamp to win", s, b)
	}

	readBuildInfo = func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{}, true }
	SourceSHA, BuiltAt = "", ""
	if s, b := Version(); s != "unpinned" || b != "unpinned" {
		t.Errorf("no vcs info: Version() = %q,%q, want unpinned,unpinned", s, b)
	}
}

// TestPerfRecordsBuildRevision: both desk perf writers — PerfRun's perf-v2 record and
// PerfStep's perf-v1 step record — take sourceSHA from Version(), so an unstamped binary with
// VCS information records its commit, not "unpinned", on every record it writes.
// regression: F-release-binary-unpinned
func TestPerfRecordsBuildRevision(t *testing.T) {
	state := perfFixture(t)
	oldS, oldB, oldR := SourceSHA, BuiltAt, readBuildInfo
	t.Cleanup(func() { SourceSHA, BuiltAt, readBuildInfo = oldS, oldB, oldR })

	rev := strings.Repeat("fedcba9876543210", 3)[:40]
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: rev}}}, true
	}
	SourceSHA, BuiltAt = "", ""
	PerfRun("deskpr", []string{"create"}, []string{"create"}, func([]string) int { return 0 })
	PerfStep("deskboot", "token-mint", time.Millisecond, 0)
	recs, _ := perfLines(t, state)
	if len(recs) != 2 {
		t.Fatalf("want 2 records, got %d", len(recs))
	}
	for i, rec := range recs {
		if rec["sourceSHA"] != rev[:12] {
			t.Errorf("record %d (%v) sourceSHA = %v, want the build revision %s", i, rec["schema"], rec["sourceSHA"], rev[:12])
		}
	}
}
