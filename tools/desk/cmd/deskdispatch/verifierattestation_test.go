package main

import (
	"encoding/json"
	"fmt"
	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The helper is a separate checker process, like statusgen's installed-tool
// boundary. Only forge transport/custody is replaced; the shared reader is real.
func TestVerifierCheckHelper(t *testing.T) {
	if os.Getenv("VERIFIER_CHECK_FIXTURE") != "1" {
		return
	}
	deskkit.SetGitHubCustodyMinter(func(role string, repo deskkit.ForgeRepo) (string, string, error) {
		return ghStampToken, os.Getenv("VERIFIER_CHECK_API"), nil
	})
	if err := cmdVerifierAttestation("--check-verifier", []string{"--root", os.Getenv("VERIFIER_CHECK_ROOT"), "--brief", filepath.Join(os.Getenv("VERIFIER_CHECK_ROOT"), admissionBrief)}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(5)
	}
	os.Exit(0)
}

// recordedStream is a stream that keeps records, with one brief of these checks.
func recordedStream(brief, front string, checks ...string) map[string]string {
	dir, file := path.Split(brief)
	stream, num := path.Base(dir), strings.Split(file, "-")[1]
	var list strings.Builder
	for i, run := range checks {
		fmt.Fprintf(&list, "  - {id: c%d, class: host, %s}\n", i+1, run)
	}
	return map[string]string{
		brief: "---\nschema: brief-v2\nbrief: " + stream + "/" + num + "\ntitle: Check\nauthored: 2026-01-01\nwave: 1\neffort: S\ngate: model\n" +
			"risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}\nrisk-why: a fixture\nexec-tier: any\n" + front +
			"checks:\n" + list.String() + "depends: []\n---\n# Restricted fixture canary\n",
		dir + "README.md": "---\nstream: " + stream + "\ntitle: Example\nstatus: active\nboard: generated\n---\n# Example\n\n" +
			"<!-- statusgen:briefs:begin -->\n<!-- statusgen:briefs:end -->\n",
		dir + "records/" + num + "/import.jsonl": "",
	}
}

// takeRunRecord moves the one record of a run out of the checkout, as a verifier does, and returns it with its path there.
func takeRunRecord(t *testing.T, root, brief string) (fact.Event, string) {
	t.Helper()
	dir, file := path.Split(brief)
	found, _ := filepath.Glob(filepath.Join(root, dir, "records", strings.Split(file, "-")[1], "*-run-*.json"))
	if len(found) != 1 {
		t.Fatalf("records of a run: %v", found)
	}
	raw, err := os.ReadFile(found[0])
	if err != nil {
		t.Fatal(err)
	}
	e, err := fact.DecodeEvent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(found[0]); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(root, found[0])
	if err != nil {
		t.Fatal(err)
	}
	return e, filepath.ToSlash(rel)
}

func verifierGHFixture(t *testing.T, gh *ghStampServer) {
	t.Helper()
	var title, body, state string
	gh.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gh.mu.Lock()
		defer gh.mu.Unlock()
		enc := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		issue := func() map[string]any {
			labels := []map[string]any{}
			for _, l := range gh.labels {
				labels = append(labels, map[string]any{"name": l})
			}
			return map[string]any{"number": 77, "title": title, "body": body, "state": state, "labels": labels, "html_url": "https://example.invalid/attestation/77", "user": map[string]any{"login": "assay-desk-app[bot]", "id": 300000001}}
		}
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/issues"):
			var in struct{ Title, Body string }
			json.NewDecoder(r.Body).Decode(&in)
			title, body, state = in.Title, in.Body, "open"
			w.WriteHeader(201)
			enc(issue())
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/issues/77"):
			if gh.failAfter && gh.writes > 0 {
				w.WriteHeader(500)
				return
			}
			enc(issue())
		case r.Method == "PATCH" && strings.HasSuffix(r.URL.Path, "/issues/77"):
			state = "closed"
			enc(issue())
		case strings.HasSuffix(r.URL.Path, "/graphql"):
			enc(map[string]any{"data": map[string]any{"repository": map[string]any{"issue": map[string]any{"lastEditedAt": nil, "comments": map[string]any{"nodes": []any{}, "pageInfo": map[string]any{"hasNextPage": false}}}}}})
		default:
			gh.handle(w, r)
		}
	})
}

const admissionBrief = "docs/streams/example/brief-01-check.md"

func TestVerifierDispatchAdmissionEndToEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX two-row executor fixture; shared admission reader and native adapter are portable tests")
	}
	for _, model := range []string{"gpt-6-astra", "gpt-6.1-sol"} {
		t.Run(model, func(t *testing.T) {
			cache, err := goquiet.Cmd(exec.Command("go", "env", "GOMODCACHE")).Output()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("GOMODCACHE", strings.TrimSpace(string(cache)))
			s := &stub{}
			deskHome, root := s.install(t)
			plantScripts(t, root)
			// Forge selection belongs to the fixture, not the enclosing checkout's origin.
			pinFixtureForge(t, deskHome, allowedRepo)
			listStrong(t, deskHome, model)
			t.Setenv("DESK_LOOP", "verify-desk") // the real standing caller, same verifier App as its worker
			t.Setenv("DESK_SESSION", "fixture-shared-claim-owner")
			attestVerifierDispatchFn = attestVerifierDispatch
			home := t.TempDir()
			git := func(args ...string) {
				t.Helper()
				c := exec.Command("git", append([]string{"-C", home}, args...)...)
				if out, err := c.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %s %v", args, out, err)
				}
			}
			git("init")
			git("remote", "add", "origin", "https://github.com/"+allowedRepo+".git")
			git("config", "user.name", "fixture")
			git("config", "user.email", "fixture@example.invalid")
			outputHome := t.TempDir()
			// A row's environment is an allow-list, so each names its output file by absolute path.
			touch := func(name string) string {
				return `run: "touch '` + filepath.Join(outputHome, name) + `'", expect: [{kind: exit, value: "0"}]`
			}
			for file, text := range recordedStream(admissionBrief, "", touch("row-one"), touch("row-two")) {
				for _, dir := range []string{home, root} {
					at := filepath.Join(dir, file)
					if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			git("add", ".")
			git("commit", "-m", "fixture")
			git("update-ref", "refs/remotes/origin/main", "HEAD")
			git("checkout", "--detach")
			s.replies = happyReplies(home)
			gh := installGHStamp(t)
			verifierGHFixture(t, gh)
			var claimRoles []string
			mintTokenFn = func(role, repo string) (string, string, error) {
				claimRoles = append(claimRoles, role)
				return stubMintedToken, stubMintedTokenPath(t, t.TempDir()), nil
			}
			prompt := filepath.Join(t.TempDir(), "prompt.md")
			if rc := run([]string{"example/01", "--root", root, "--repo", allowedRepo, "--kit", "verifier", "--model", model, "--tier", "strong", "--brief", admissionBrief, "--prompt-file", prompt}); rc != 0 {
				t.Fatalf("real verifier-desk dispatch rc=%d", rc)
			}
			// The claim runs under the verify-desk window's own verifier App, so the window
			// advances and releases it without a cross-role desk mint (#7815). The stamp below
			// stays on the existing desk custody.
			if len(claimRoles) != 1 || claimRoles[0] != verifierClaimRole {
				t.Fatalf("claim custody %v", claimRoles)
			}
			for _, mint := range gh.minted {
				if mint.role != deskkit.DispatcherRole {
					t.Fatalf("stamp did not use existing desk custody: %v", gh.minted)
				}
			}
			receipt, err := deskkit.CheckVerifierAttestation(home, admissionBrief)
			if err != nil {
				t.Fatal(err)
			}
			if receipt.Binding.Model != model || receipt.Binding.Tier != "strong" {
				t.Fatalf("wrong actual selection %+v", receipt)
			}
			p, _ := os.ReadFile(emittedPathFor(prompt))
			if strings.Contains(string(p), "stamp PENDING") {
				t.Fatal("pending verifier emitted")
			}
			// Run the actual separate-module Verify executor, with its checker subprocess
			// pointed at the same offline forge. Neither Verify command can run first.
			bin := filepath.Join(t.TempDir(), "statusgen")
			build := exec.Command("go", "build", "-o", bin, ".")
			build.Dir = "../../../../statusgen"
			if out, err := goquiet.Cmd(build).CombinedOutput(); err != nil {
				t.Fatalf("build statusgen: %s %v", out, err)
			}
			helperDir := filepath.Dir(bin) // statusgen starts the one of its own folder
			helper := filepath.Join(helperDir, "deskdispatch")
			script := "#!/bin/sh\nexec '" + strings.ReplaceAll(os.Args[0], "'", "'\\''") + "' -test.run=TestVerifierCheckHelper\n"
			if err := os.WriteFile(helper, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", helperDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("VERIFIER_CHECK_FIXTURE", "1")
			t.Setenv("VERIFIER_CHECK_API", gh.srv.URL)
			t.Setenv("VERIFIER_CHECK_ROOT", home)
			execute := func() ([]byte, error) {
				c := exec.Command(bin, "verifyrun", "--root", home, "--brief", filepath.Join(home, admissionBrief), "--sandbox", "none")
				c.Dir = home
				return c.CombinedOutput()
			}
			gh.mu.Lock()
			saved := gh.labels
			gh.labels = nil
			gh.mu.Unlock()
			if out, err := execute(); err == nil {
				t.Fatalf("missing stamp ran Verify: %s", out)
			}
			for _, name := range []string{"row-one", "row-two"} {
				if _, err := os.Stat(filepath.Join(outputHome, name)); err == nil {
					t.Fatalf("row ran without admission: %s", name)
				}
			}
			gh.mu.Lock()
			gh.labels = saved
			gh.mu.Unlock()
			if out, err := execute(); err != nil {
				t.Fatalf("admitted Verify failed: %s %v", out, err)
			}
			for _, name := range []string{"row-one", "row-two"} {
				if _, err := os.Stat(filepath.Join(outputHome, name)); err != nil {
					t.Fatalf("admitted row did not run: %s", name)
				}
			}
			ran, record := takeRunRecord(t, home, admissionBrief)
			if ran.Commit != receipt.Binding.Source || ran.Run.Verdict != fact.Pass {
				t.Fatalf("the record is not the admitted run: %+v", ran)
			}
			if _, err := deskkit.CheckVerifierEvidence(home, allowedRepo, record); err != nil {
				t.Fatalf("the record of the admitted run cannot land: %v", err)
			}
			// The closure stays as tight as before the read-set recorder: an
			// untracked file in the home, even one shaped like a read-set file,
			// still refuses. The recorder writes under the git dir instead.
			planted := filepath.Join(home, "reads", strings.Repeat("a", 64))
			if err := os.MkdirAll(filepath.Dir(planted), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(planted, []byte("x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := deskkit.CheckVerifierEvidence(home, allowedRepo, record); err == nil || !strings.Contains(err.Error(), "unattested worktree file: reads/") {
				t.Fatalf("an untracked read-set-shaped file in the home was admitted: %v", err)
			}
			if err := os.RemoveAll(filepath.Dir(planted)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVerifierDispatchFailedStampEmitsNoPromptAndReleasesClaim(t *testing.T) {
	s := &stub{}
	_, root := s.install(t)
	plantScripts(t, root)
	attestVerifierDispatchFn = func(dispatchOpts, string, string) (string, error) {
		return "", deskkit.Unverifiable("fixture dropped stamp", nil)
	}
	s.replies = happyReplies(t.TempDir())
	prompt := filepath.Join(t.TempDir(), "prompt.md")
	if rc := run([]string{"example/01", "--root", root, "--repo", allowedRepo, "--kit", "verifier", "--model", "gpt-6-astra", "--brief", "spec.md", "--prompt-file", prompt}); rc == 0 {
		t.Fatal("failed stamp reported success")
	}
	if _, err := os.Stat(emittedPathFor(prompt)); err == nil {
		t.Fatal("failed stamp emitted verifier prompt")
	}
	released := false
	for _, call := range s.calls {
		if strings.Contains(strings.Join(call, " "), "dispatch-claim.sh release") {
			released = true
		}
	}
	if !released {
		t.Fatal("failed pre-work attestation leaked claim")
	}
}

// regression: #9174
func TestWorkerDeskPostOpenCoordinatorHandoff(t *testing.T) {
	s := &stub{}
	_, root := s.installGitHub(t)
	plantScripts(t, root)
	s.replies = happyReplies(t.TempDir())
	t.Setenv("DESK_LOOP", "worker-desk")
	t.Setenv("DESK_SESSION", "same-inherited-claim-owner")
	gh := installGHStamp(t)
	prompt := filepath.Join(t.TempDir(), "prompt.md")
	if rc := run([]string{"example/01", "--root", root, "--repo", allowedRepo, "--model", "gpt-6.1-sol", "--tier", "strong", "--prompt-file", prompt}); rc != 0 {
		t.Fatal(rc)
	}
	p, _ := os.ReadFile(emittedPathFor(prompt))
	if !strings.Contains(string(p), "coordinator") {
		t.Fatal("worker-desk was not given a reachable coordinator handoff")
	}
	// Both original worker-desk and its child share this role/session: neither may
	// turn that inherited claim identity into stamp authority.
	for _, caller := range []string{"worker dispatcher", "dispatched child"} {
		if rc := run(onlyArgs("gpt-6.1-sol")); rc != 5 {
			t.Fatalf("%s self-stamped: %d", caller, rc)
		}
	}
	if gh.writes != 0 {
		t.Fatal("worker role wrote a stamp")
	}
	// A separate coordinator session receives the exact real dispatch selection.
	t.Setenv("DESK_LOOP", "the-desk")
	t.Setenv("DESK_SESSION", "fixture-coordinator")
	if rc := run(onlyArgs("gpt-6.1-sol")); rc != 0 {
		t.Fatal(rc)
	}
}

// pinFixtureForge names the fixture repository's forge in the fixture roster,
// so admission never falls back to the forge of the enclosing checkout's origin.
func pinFixtureForge(t *testing.T, home, repo string) {
	t.Helper()
	path := filepath.Join(home, ".config", "assay", "roster.env")
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	contents = append(contents, []byte("\nASSAY_REPO_FORGES="+repo+"=github\n")...)
	if err := os.WriteFile(path, contents, 0600); err != nil {
		t.Fatal(err)
	}
	deskkit.ReloadConfig()
	t.Cleanup(deskkit.ReloadConfig)
}
