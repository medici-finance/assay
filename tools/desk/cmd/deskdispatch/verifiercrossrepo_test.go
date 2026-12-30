package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func crossDispatchConfig(t *testing.T, visibility string) {
	t.Helper()
	for _, line := range strings.Split(fixtureRoster, "\n") {
		if key, value, ok := strings.Cut(line, "="); ok && strings.HasPrefix(key, "ASSAY_") {
			t.Setenv(key, value)
		}
	}
	t.Setenv(deskkit.EnvAllowedRepos, "example-org/source:ci:"+visibility+",example-org/tracking:ci:private")
	t.Setenv(deskkit.EnvRepoForges, "example-org/source=github,example-org/tracking=github")
	keepsRecordsFn = func(dispatchOpts) bool { return true }
	t.Cleanup(func() { keepsRecordsFn = keepsRecords })
	// Existing CI-class transport, only inside this test process. No HOME or
	// machine trust file is replaced; production main remains ClassWrite.
	deskkit.SetToolClass(deskkit.ClassCI)
	t.Cleanup(func() { deskkit.SetToolClass(deskkit.ClassWrite) })
}
func crossDispatchGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
func crossDispatchRepo(t *testing.T, repo string, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	crossDispatchGit(t, root, "init")
	crossDispatchGit(t, root, "config", "user.name", "fixture")
	crossDispatchGit(t, root, "config", "user.email", "fixture@example.invalid")
	crossDispatchGit(t, root, "remote", "add", "origin", "https://github.com/"+repo+".git")
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		crossDispatchGit(t, root, "add", name)
	}
	crossDispatchGit(t, root, "commit", "-m", "fixture")
	crossDispatchGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	crossDispatchGit(t, root, "checkout", "--detach")
	return root
}

// TestCrossRepoChecker is the actual shared admission reader in a separate
// process. It replaces only local roster transport and forge custody; the
// statusgen executor receives no caller-invented JSON receipt.
func TestCrossRepoChecker(t *testing.T) {
	if os.Getenv("ASSAY_CROSS_CHECKER") != "1" {
		return
	}
	deskkit.SetToolClass(deskkit.ClassCI)
	deskkit.SetGitHubCustodyMinter(func(string, deskkit.ForgeRepo) (string, string, error) {
		return ghStampToken, os.Getenv("ASSAY_CROSS_API"), nil
	})
	r, err := deskkit.CheckVerifierAttestation(os.Getenv("ASSAY_CROSS_ROOT"), os.Getenv("ASSAY_CROSS_BRIEF"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(5)
	}
	if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
		os.Exit(6)
	}
	os.Exit(0)
}

// regression: #2485
// regression: #6274 — the verifier runs against the deliverable and publishes its outcome in the tracking repo.
func TestCrossRepoDispatchExecution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX row executor; core association checks are portable")
	}
	bin := filepath.Join(t.TempDir(), "statusgen")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = "../../../../statusgen"
	if out, err := goquiet.Cmd(build).CombinedOutput(); err != nil {
		t.Fatalf("build statusgen: %v %s", err, out)
	}
	for _, visibility := range []string{"public", "private"} {
		t.Run(visibility, func(t *testing.T) {
			crossDispatchConfig(t, visibility)
			source := crossDispatchRepo(t, "example-org/source", map[string]string{"source.txt": "deliverable\n"})
			output := t.TempDir()
			// An admitted row's environment is an allow-list (#6792), so a
			// fixture-only variable never reaches it: the row names its output
			// directory by absolute path instead.
			rowOut := func(name string) string { return "'" + filepath.Join(output, name) + "'" }
			// A desk machine carries a global git identity, so every tree can name
			// a runner; without one a wrong-tree run would stop at attribution and
			// hide which tree the rows were about to run in.
			global := filepath.Join(t.TempDir(), "gitconfig")
			if err := os.WriteFile(global, []byte("[user]\n\tname = fixture-global\n\temail = global@example.invalid\n"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_CONFIG_GLOBAL", global)
			const brief = "docs/streams/sample/brief-01-check.md"
			files := recordedStream(brief, "deliverable_repo: source\n", `repos: [source], run: "if test -f ../source/source.txt; then touch `+rowOut("row")+`; else touch `+rowOut("elsewhere")+`; false; fi", expect: [{kind: exit, value: "0"}]`)
			files[brief] += "\n## Evidence\n\nPrior-evidence-canary.\n"
			body := files[brief]
			files["docs/streams/graph-repos.yaml"] = "schema: graph-repos-v1\ncell: track\nself: track\nrepos:\n  track:\n    repo: example-org/tracking\n  source:\n    repo: example-org/source\n"
			tracking := crossDispatchRepo(t, "example-org/tracking", files)
			gh := installGHStamp(t)
			verifierGHFixture(t, gh)
			o := dispatchOpts{root: source, claimRoot: tracking, repo: "example-org/source", brief: filepath.Join(tracking, brief), model: "gpt-6-astra", tier: "any", kit: "verifier", item: "sample/01", promptFile: filepath.Join(t.TempDir(), "prompt.md")}
			// Exercise the full dispatch pipeline. Only allocation/claim child
			// commands and the local append sink are fixtures; association,
			// attestation, stamp readback, prompt and packet building are real.
			isolateClaimTool(t, t.TempDir())
			buildPacketFn = buildDispatchPacket
			plantScripts(t, tracking)
			t.Setenv("DESK_LOOP", "verify-desk")
			t.Setenv("DESK_SESSION", "cross-repo-fixture")
			oldExec := execCommand
			var childCalls []string
			execCommand = func(name string, args ...string) *exec.Cmd {
				joined := name + " " + strings.Join(args, " ")
				childCalls = append(childCalls, joined)
				if name == "git" {
					return exec.Command(name, args...)
				}
				if strings.Contains(joined, "deskwt add") {
					return exec.Command("/bin/sh", "-c", "printf '%s\n' "+"'"+strings.ReplaceAll(source, "'", "'\\''")+"'")
				}
				if strings.Contains(joined, "dispatch-claim.sh") {
					return exec.Command("/bin/sh", "-c", "exit 0")
				}
				t.Errorf("unexpected dispatch child: %s", joined)
				return exec.Command("/bin/sh", "-c", "exit 99")
			}
			t.Cleanup(func() { execCommand = oldExec })
			oldAppend := appendDispatchRecord
			var records []deskkit.DispatchRecord
			appendDispatchRecord = func(r *deskkit.DispatchRecord) error { records = append(records, *r); return nil }
			t.Cleanup(func() { appendDispatchRecord = oldAppend })
			o.run = &dispatchRun{}
			if err := dispatch(o); err != nil {
				t.Fatalf("cross-repository dispatch: %v", err)
			}
			if len(records) != 1 || len(childCalls) == 0 {
				t.Fatal("dispatch did not acquire and record its run")
			}
			// regression: #5999 — the claim is acquired in the TRACKING repo, where the
			// brief's Evidence and outcome record land, never the deliverable's namespace.
			acquired := false
			for _, call := range childCalls {
				if strings.Contains(call, "dispatch-claim.sh acquire ") {
					acquired = true
					if !strings.Contains(call, "--repo example-org/tracking") {
						t.Fatalf("cross-repository verifier claim not taken in the tracking repo: %s", call)
					}
				}
			}
			if !acquired {
				t.Fatalf("no claim acquire among the dispatch children: %v", childCalls)
			}
			prompt, err := os.ReadFile(emittedPathFor(o.promptFile))
			if err != nil || !strings.Contains(string(prompt), "Packet:") || strings.Contains(string(prompt), "stamp PENDING") {
				t.Fatalf("dispatch did not emit admitted packet prompt: %v", err)
			}
			if !strings.Contains(string(prompt), "deskevidence example-org/tracking main --run-record ") ||
				strings.Contains(string(prompt), "deskevidence example-org/source main --run-record ") {
				t.Fatal("emitted landing command must address the tracking repository")
			}
			if _, _, _, err := deskkit.VerifierBriefLocation(source, o.repo); !deskkit.IsRefused(err) ||
				!strings.Contains(err.Error(), `planned "example-org/source", admitted "example-org/tracking"`) {
				t.Fatalf("expected the planned and admitted repository on mismatch: %v", err)
			}
			const malformed = "redaction-fixture@invalid.example"
			if _, _, _, err := deskkit.VerifierBriefLocation(source, malformed); !deskkit.IsRefused(err) || strings.Contains(err.Error(), malformed) {
				t.Fatalf("malformed destination should receive a generic refusal: %v", err)
			}
			br, rel, rev, err := deskkit.VerifierBriefLocation(source, "example-org/tracking")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(filepath.Dir(br)) })
			o.brief, o.briefShown = filepath.Join(br, rel), filepath.Join(br, rel)
			plan := dispatchPlan{claimKey: "sample--01", verifierBriefRoot: br, verifierBriefRevision: rev}
			packetPath := buildDispatchPacket(o, plan, o.repo, source)
			if packetPath == "" {
				t.Fatal("no cross-repository packet")
			}
			packet, err := os.ReadFile(packetPath)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{crossDispatchGit(t, source, "rev-parse", "HEAD"), rev, "Restricted fixture canary"} {
				if !strings.Contains(string(packet), want) {
					t.Fatalf("packet missing %q", want)
				}
			}
			if strings.Contains(string(packet), "Prior-evidence-canary") {
				t.Fatal("packet copied earlier Evidence")
			}
			// A plan naming any tracking revision other than the checkout's own
			// is refused by that reason, never quoted from a different commit.
			stale := plan
			stale.verifierBriefRevision = strings.Repeat("a", 40)
			if _, err := verifierPacket(packetInput{o: o, plan: stale, repo: o.repo, home: source}); err == nil || !strings.Contains(err.Error(), "tracking revision differs from its attestation") {
				t.Fatalf("packet built against an unattested tracking revision: %v", err)
			}
			receipt, err := deskkit.CheckVerifierAttestation(source, brief)
			if err != nil {
				t.Fatal(err)
			}
			if receipt.Binding.Repo != "example-org/tracking" || receipt.Binding.SourceRepo != "example-org/source" {
				t.Fatal("wrong repository binding")
			}
			for _, call := range gh.minted {
				if call.repo != "example-org/tracking" {
					t.Fatalf("attestation custody reached deliverable: %+v", call)
				}
			}
			helperDir := filepath.Dir(bin) // statusgen starts the one of its own folder
			helper := filepath.Join(helperDir, "deskdispatch")
			script := "#!/bin/sh\nexec '" + strings.ReplaceAll(os.Args[0], "'", "'\\''") + "' -test.run='^TestCrossRepoChecker$'\n"
			if err := os.WriteFile(helper, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", helperDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("GITHUB_ACTIONS", "true") // statusgen takes the roster of this test from the environment only there
			t.Setenv("ASSAY_CROSS_CHECKER", "1")
			t.Setenv("ASSAY_CROSS_API", gh.srv.URL)
			t.Setenv("ASSAY_CROSS_ROOT", source)
			t.Setenv("ASSAY_CROSS_BRIEF", brief)
			t.Setenv("DESK_LOOP", "verify-desk")
			t.Setenv(deskkit.RootsEnv, "example-org/source="+source)
			execute := func(args ...string) ([]byte, error) {
				c := exec.Command(bin, append([]string{"verifyrun", "--sandbox", "none"}, args...)...)
				c.Dir = source
				return c.CombinedOutput()
			}
			ranElsewhere := func() bool {
				_, err := os.Stat(filepath.Join(output, "elsewhere"))
				return err == nil
			}
			gh.mu.Lock()
			labels := gh.labels
			gh.labels = nil
			gh.mu.Unlock()
			if out, err := execute("--root", source, "--brief", brief); err == nil {
				t.Fatalf("missing stamp ran rows: %s", out)
			}
			if _, err := os.Stat(filepath.Join(output, "row")); !os.IsNotExist(err) {
				t.Fatal("unadmitted row executed")
			}
			gh.mu.Lock()
			gh.labels = labels
			gh.mu.Unlock()
			// F-verifyrun-default-root-tracking-tree: a version-2 run executes its
			// rows only in the admitted deliverable home. Any other row root, on the
			// host or in a container, is refused before a row runs, so no result from another tree carries the attestation.
			container := []string{"--sandbox", "container", "--image", "example.com/runner@sha256:" + strings.Repeat("a", 64)}
			for name, args := range map[string][]string{
				"tracking checkout":                 {"--root", tracking, "--brief", brief},
				"isolated tracking clone":           {"--root", br, "--brief", brief},
				"tracking checkout in a container":  append(container, "--root", tracking, "--brief", brief),
				"isolated clone in a container":     append(container, "--root", br, "--brief", brief),
				"isolated clone, brief by its path": {"--root", br, "--brief", filepath.Join(br, brief)},
			} {
				out, err := execute(args...)
				if err == nil || !strings.Contains(string(out), "admitted deliverable home") {
					t.Fatalf("%s: a row root other than the admitted deliverable home was not refused: %v %s", name, err, out)
				}
				if ranElsewhere() {
					t.Fatalf("%s: a row ran outside the deliverable home under the attestation", name)
				}
				if _, err := os.Stat(filepath.Join(output, "row")); !os.IsNotExist(err) {
					t.Fatalf("%s: a refused run executed its row", name)
				}
			}
			// In the home the run also has to read the admitted work, and not another state of it.
			for name, c := range map[string]struct{ roots, pin string }{
				"no checkout of the work named": {"", ""},
				"another checkout of the work":  {"example-org/source=" + tracking, ""},
				"another commit of the work":    {"example-org/source=" + source, strings.Repeat("b", 40)},
			} {
				t.Setenv(deskkit.RootsEnv, c.roots)
				args := []string{"--root", source, "--brief", brief}
				if c.pin != "" {
					args = append(args, "--beside", "source@"+c.pin)
				}
				if out, err := execute(args...); err == nil || !strings.Contains(string(out), "example-org/source") {
					t.Fatalf("%s: %v %s", name, err, out)
				}
				if _, err := os.Stat(filepath.Join(output, "row")); !os.IsNotExist(err) || ranElsewhere() {
					t.Fatalf("%s: a refused run executed its row", name)
				}
			}
			t.Setenv(deskkit.RootsEnv, "example-org/source="+source)
			// A pod reads no other repository, so its answer could never be taken over.
			order := filepath.Join(t.TempDir(), "order.json")
			if out, err := execute("--root", source, "--brief", brief, "--image", container[3], "--order", order); err == nil || !strings.Contains(string(out), "example-org/source") {
				t.Fatalf("a pod was ordered for work in another repository: %v %s", err, out)
			}
			if _, err := os.Stat(order); !os.IsNotExist(err) {
				t.Fatal("a refused order was written")
			}
			// An explicit --root naming the home is the same run as the default.
			if out, err := execute("--root", source, "--brief", brief, "--dry-run"); err != nil {
				t.Fatalf("admitted Verify with --root at the home: %v %s", err, out)
			}
			if err := os.Remove(filepath.Join(output, "row")); err != nil {
				t.Fatal("explicit home --root did not execute in deliverable home")
			}
			// The documented default omits --root; the rows still run in the home.
			if out, err := execute("--brief", brief); err != nil {
				t.Fatalf("admitted Verify: %v %s", err, out)
			}
			if _, err := os.Stat(filepath.Join(output, "row")); err != nil || ranElsewhere() {
				t.Fatal("admitted row did not execute in deliverable home")
			}
			deliverableHead := crossDispatchGit(t, source, "rev-parse", "HEAD")
			ran, record := takeRunRecord(t, br, brief)
			work := fact.Beside{Repo: "source", Commit: deliverableHead} // the tracking repository is private, so it may name it
			if ran.Commit != rev || ran.Run.Verdict != fact.Pass || !slices.Equal(ran.Run.Checks[0].Repos, []fact.Beside{work}) {
				t.Fatalf("the record does not bind %s and %s: %+v", rev, deliverableHead, ran.Run)
			}
			if _, err := deskkit.CheckVerifierEvidence(source, "example-org/tracking", record); err != nil {
				t.Fatal(err)
			}
			if _, err := deskkit.CheckVerifierEvidence(source, "example-org/source", record); err == nil {
				t.Fatal("private Evidence admitted to deliverable")
			}
			if _, err := os.Stat(filepath.Join(source, brief)); !os.IsNotExist(err) {
				t.Fatal("tracking brief copied into deliverable")
			}
			original, _ := os.ReadFile(filepath.Join(tracking, brief))
			if string(original) != body {
				t.Fatal("shared tracking checkout edited")
			}
			if diff := crossDispatchGit(t, source, "status", "--porcelain"); diff != "" {
				t.Fatalf("deliverable changed: %s", diff)
			}
		})
	}
}

// regression: #2485. The dispatcher binds a cross-repository verifier only
// when --claim-root's own origin IS the tracking repository its registry
// resolves. A checkout of another repository carrying the same registry and
// brief is refused at dispatch, by that reason, before any preparation.
func TestCrossRepoClaimRootOrigin(t *testing.T) {
	crossDispatchConfig(t, "public")
	t.Setenv(deskkit.EnvAllowedRepos, "example-org/source:ci:public,example-org/tracking:ci:private,example-org/other:ci:private")
	t.Setenv(deskkit.EnvRepoForges, "example-org/source=github,example-org/tracking=github,example-org/other=github")
	source := crossDispatchRepo(t, "example-org/source", map[string]string{"source.txt": "deliverable\n"})
	const brief = "docs/streams/sample/brief-01-check.md"
	body := "---\nbrief: sample/01\ndeliverable_repo: source\n---\n# Fixture\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | `true` | exit 0 |\n"
	registry := "schema: graph-repos-v1\nself: track\nrepos:\n  track:\n    repo: example-org/tracking\n  source:\n    repo: example-org/source\n"
	tracking := crossDispatchRepo(t, "example-org/tracking", map[string]string{brief: body, "docs/streams/graph-repos.yaml": registry})
	o := dispatchOpts{root: source, claimRoot: tracking, repo: "example-org/source", brief: filepath.Join(tracking, brief), model: "gpt-6-astra", tier: "any", kit: "verifier", item: "sample/01"}
	// The preview uses the tracking checkout for both the repository and the
	// forge-specific recipe, even when delivery uses another forge.
	t.Setenv("DESK_LOOP", "verify-desk")
	isolateClaimTool(t, t.TempDir())
	plantScripts(t, tracking)
	for _, tc := range []struct {
		host, slug string
		paired     bool // the recipe that only GitHub has
		refused    bool
	}{
		{"gitlab.com", "example-org/tracking", false, false},
		{"github.com", "example-org/tracking", true, false},
		{"github.com", "example-org/other", false, true},
	} {
		t.Run(tc.host+"/"+tc.slug, func(t *testing.T) {
			// Only the delivery repo has a roster mapping. The tracker's forge
			// must resolve from its own origin, independently of delivery.
			t.Setenv(deskkit.EnvRepoForges, "example-org/source=github")
			crossDispatchGit(t, tracking, "remote", "set-url", "origin", "https://"+tc.host+"/"+tc.slug+".git")
			preview := o
			preview.dryRun = true
			preview.promptFile = filepath.Join(t.TempDir(), "preview.md")
			err := dispatch(preview)
			prompt, readErr := os.ReadFile(emittedPathFor(preview.promptFile))
			if tc.refused {
				if !deskkit.IsRefused(err) || !os.IsNotExist(readErr) {
					t.Fatalf("mismatched tracking origin: dispatch error=%v, prompt read=%v", err, readErr)
				}
				return
			}
			if err != nil || readErr != nil {
				t.Fatalf("preview: dispatch error=%v, prompt read=%v", err, readErr)
			}
			for _, line := range strings.Split(string(prompt), "\n") {
				if strings.HasPrefix(line, "deskevidence example-org/tracking main --outcome-record ") {
					if !strings.Contains(line, " --acceptance-forge") || strings.Contains(string(prompt), "--flip-verified") != tc.paired {
						t.Fatalf("not the recipe of the tracking forge: %s", line)
					}
					return
				}
			}
			t.Fatal("preview did not address the tracking repository")
		})
	}
	t.Run("nested checkout of the same repository", func(t *testing.T) {
		// A linked worktree shares the origin and object database, but its HEAD
		// and the brief it supplies are independent of the named claim root.
		nested := filepath.Join(tracking, "nested-checkout")
		crossDispatchGit(t, tracking, "worktree", "add", "--detach", nested, "HEAD")
		crossDispatchGit(t, nested, "commit", "--allow-empty", "-m", "independent brief revision")
		preview := o
		preview.brief = filepath.Join(nested, brief)
		preview.dryRun = true
		preview.promptFile = filepath.Join(t.TempDir(), "assignment.md")
		err := dispatch(preview)
		if !deskkit.IsRefused(err) || !strings.Contains(err.Error(), "tracking checkout") {
			t.Fatalf("nested brief passed pre-claim planning: %v", err)
		}
		if _, err := os.Stat(emittedPathFor(preview.promptFile)); !os.IsNotExist(err) {
			t.Fatalf("unexpected nested-brief prompt: %v", err)
		}
		if _, err := attestVerifierDispatch(preview, o.repo, source); !deskkit.IsRefused(err) || !strings.Contains(err.Error(), "tracking checkout") {
			t.Fatalf("fresh attestation accepted a different checkout: %v", err)
		}
		if err := deskkit.PrepareVerifierAttestationAt(source, o.repo, preview.brief, o.model, o.tier, tracking); !deskkit.IsRefused(err) || !strings.Contains(err.Error(), "tracking checkout") {
			t.Fatalf("independent admission accepted a different checkout: %v", err)
		}
		// Naming the linked checkout itself is valid; its shared .git directory
		// must not be mistaken for the root of the primary checkout.
		if _, err := deskkit.VerifierTrackingForge(nested, preview.brief); err != nil {
			t.Fatalf("named linked checkout: %v", err)
		}
	})
	t.Run("ambient transport rewrite", func(t *testing.T) {
		t.Setenv(deskkit.EnvRepoForges, "example-org/source=github")
		t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
		crossDispatchGit(t, tracking, "remote", "set-url", "origin", "https://gitlab.com/example-org/tracking.git")
		crossDispatchGit(t, tracking, "config", "--global", "url.https://github.com/.insteadOf", "https://gitlab.com/")
		preview := o
		preview.dryRun = true
		preview.promptFile = filepath.Join(t.TempDir(), "preview.md")
		if err := dispatch(preview); err != nil {
			t.Fatal(err)
		}
		prompt, err := os.ReadFile(emittedPathFor(preview.promptFile))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(prompt), "\n") {
			if strings.HasPrefix(line, "deskevidence example-org/tracking main --outcome-record ") {
				if strings.Contains(string(prompt), "--flip-verified") {
					t.Fatal("global rewrite changed the tracking forge recipe")
				}
				return
			}
		}
		t.Fatal("no tracking outcome command in preview")
	})
	t.Run("local identity rewrite", func(t *testing.T) {
		const declared = "https://github.com/example-org/other.git"
		crossDispatchGit(t, tracking, "remote", "set-url", "origin", declared)
		key := "url.https://github.com/example-org/tracking.git.insteadOf"
		crossDispatchGit(t, tracking, "config", key, declared)
		t.Cleanup(func() { crossDispatchGit(t, tracking, "config", "--unset", key) })
		preview := o
		preview.dryRun = true
		preview.promptFile = filepath.Join(t.TempDir(), "preview.md")
		if err := dispatch(preview); !deskkit.IsRefused(err) || !strings.Contains(err.Error(), "declared repository") {
			t.Fatalf("contradictory tracking identities in preview: %v", err)
		}
		if _, err := os.Stat(emittedPathFor(preview.promptFile)); !os.IsNotExist(err) {
			t.Fatal("preview emitted a prompt for conflicting identities")
		}
		if err := deskkit.PrepareVerifierAttestation(source, o.repo, o.brief, o.model, o.tier); !deskkit.IsRefused(err) || !strings.Contains(err.Error(), "declared repository") {
			t.Fatalf("independent attestation of conflicting identities: %v", err)
		}
	})
	crossDispatchGit(t, tracking, "remote", "set-url", "origin", "https://github.com/example-org/other.git")
	_, err := attestVerifierDispatch(o, "example-org/source", source)
	if err == nil || !strings.Contains(err.Error(), "requires the resolved tracking repository") {
		t.Fatalf("--claim-root of another repository not refused by its origin: %v", err)
	}
	record := crossDispatchGit(t, source, "rev-parse", "--path-format=absolute", "--git-path", "assay-verifier-attestation.json")
	if _, serr := os.Stat(record); !os.IsNotExist(serr) {
		t.Fatal("refused dispatch prepared a verifier run")
	}
}

// regression: #2485
func TestCrossRepoPromptDestination(t *testing.T) {
	root := crossDispatchRepo(t, "example-org/source", map[string]string{"source.txt": "source\n"})
	outside := t.TempDir()
	link := filepath.Join(outside, "linked.md")
	if err := os.Symlink(filepath.Join(root, "source.txt"), link); err != nil {
		t.Fatal(err)
	}
	directoryLink := filepath.Join(outside, "tree")
	if err := os.Symlink(root, directoryLink); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{filepath.Join(root, "prompt.md"), link, filepath.Join(directoryLink, "prompt.md")} {
		if err := verifierPrivatePromptDestination(dest); err == nil {
			t.Fatalf("private prompt allowed into repository: %s", dest)
		}
	}
	if err := verifierPrivatePromptDestination(filepath.Join(outside, "prompt.md")); err != nil {
		t.Fatal(err)
	}
	// --prompt-file is never written; the emitted sibling is, so that is what is checked.
	caller := filepath.Join(outside, "task.md")
	if err := os.Symlink(filepath.Join(root, "source.txt"), emittedPathFor(caller)); err != nil {
		t.Fatal(err)
	}
	if err := verifierPrivatePromptDestination(verifierEmittedDest(caller)); err == nil {
		t.Fatal("emitted prompt allowed through a link into repository")
	}
	hardlink := filepath.Join(outside, "hardlinked.md")
	if err := os.Link(filepath.Join(root, "source.txt"), hardlink); err != nil {
		t.Fatal(err)
	}
	if err := writeVerifierPrompt(hardlink, []byte("private context\n")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "source.txt")); err != nil || string(b) != "source\n" {
		t.Fatal("prompt followed hardlink into repository")
	}
	if info, err := os.Stat(hardlink); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private prompt permissions are not owner-only")
	}
	if got := crossDispatchGit(t, root, "status", "--porcelain"); got != "" {
		t.Fatal("destination checks wrote repository")
	}
}
