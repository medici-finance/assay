package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/runner"
	"github.com/medici-finance/assay/tools/desk/internal/briefstore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: #6274. One dispatch, one admission, one run: the command that the dispatcher hands
// over lands its record where the brief is, against a stateful local forge.
func TestDispatchPublicationHandoff(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX verifier row and local test process")
	}
	landedStatusgenOnPath(t)
	bin := t.TempDir()
	dispatch := filepath.Join(bin, "dispatch.test")
	build := exec.Command("go", "test", "-c", "-o", dispatch, ".")
	build.Dir = "../deskdispatch"
	if out, err := goquiet.Cmd(build).CombinedOutput(); err != nil {
		t.Fatalf("build dispatcher: %v %s", err, out)
	}
	for _, layout := range []string{"split", "same"} {
		t.Run(layout, func(t *testing.T) { qualifyPublication(t, dispatch, layout == "split") })
	}
}

func qualifyPublication(t *testing.T, dispatch string, split bool) {
	if split { // its checks are really run, which needs the sandbox; the variable is statusgen's
		if err := (runner.Netns{}).Ready(t.Context()); err != nil && os.Getenv("ASSAY_TEST_SANDBOX") == "required" {
			t.Fatal(err)
		} else if err != nil {
			t.Skipf("no sandbox on this machine: %v", err)
		}
	}
	const tracker, brief = "example-org/tracker", vgBrief
	for _, line := range strings.Split(fixtureRoster, "\n") {
		if key, val, ok := strings.Cut(line, "="); ok && strings.HasPrefix(key, "ASSAY_") {
			t.Setenv(key, val)
		}
	}
	t.Setenv(deskkit.EnvAllowedRepos, tracker+":ci:private,example-org/source:ci:private")
	t.Setenv(deskkit.EnvRepoForges, tracker+"=github,example-org/source=github")
	t.Setenv("DESK_LOOP", "verify-desk")
	t.Setenv("DESK_SESSION", "publication-fixture")
	t.Setenv("DESK_HUMAN", "alex")
	t.Setenv("VERIFIER_MAIN_OK", "1")
	deskkit.SetToolClass(deskkit.ClassCI)
	t.Cleanup(func() { deskkit.SetToolClass(deskkit.ClassWrite) })
	delivery, front, board := tracker, "", "implemented"
	if split {
		board = "in-progress" // the delivery is recorded after the conversion
		delivery, front = "example-org/source", "deliverable_repo: source\ndelivery: [{in: \"source#9\", covers: full}]\n"
	}
	body := strings.Replace(vgBriefText(""), "---\n", "---\n"+front, 1)
	body = strings.Replace(body, "| 1 | `true` | exit 0 |", "| 1 | `test -f delivery-marker.txt` | exit 0 |\n| 2 | `sh docs/streams/vg/verify.d/02.sh` | exit 0 |", 1)
	if split {
		body = strings.Replace(body, "`test -f delivery-marker.txt`", "`test -f ../source/delivery-marker.txt`", 1)
	}
	body = strings.Replace(body, "## Verify", "## Context\nfiles:\n- `source.txt`\n\n## Verify", 1)
	files := map[string]string{brief: body, "docs/streams/vg/README.md": vgReadme(board), "docs/streams/vg/verify.d/02.sh": "test -f source.txt\n", "docs/streams/graph-repos.yaml": "schema: graph-repos-v1\ncell: track\nself: track\nrepos:\n  track:\n    repo: " + tracker + "\n  source:\n    repo: example-org/source\n", "source.txt": "tracking fixture\n"}
	if !split {
		files["delivery-marker.txt"] = "execution home\n"
	}
	tracking := crossLandRepo(t, tracker, files)
	source, before := tracking, ""
	if split {
		// What the checks were at the delivery is only known where the history goes back further.
		crossLandGit(t, tracking, "commit", "--allow-empty", "-m", "go on")
		crossLandGit(t, tracking, "update-ref", "refs/remotes/origin/main", "HEAD")
		source, before = workNextDoor(t, delivery)
		forgeOfCommits(t, tracker)
	}
	if out, err := exec.Command("statusgen", "migrate", "records-v1", "--root", tracking).CombinedOutput(); err != nil {
		t.Fatalf("convert the tracking repository: %v %s", err, out)
	}
	if split {
		record := exec.Command("statusgen", "reconcile", "--apply", "--root", tracking)
		record.Env = append(os.Environ(), deskkit.RootsEnv+"="+delivery+"="+source)
		if out, err := record.CombinedOutput(); err != nil {
			t.Fatalf("record the delivery: %v %s", err, out)
		}
		if found, _ := filepath.Glob(filepath.Join(tracking, "docs/streams/vg/records/01/*-delivery-*.json")); len(found) != 1 {
			t.Fatalf("records of the delivery next door: %v", found)
		}
	}
	crossLandGit(t, tracking, "add", ".")
	crossLandGit(t, tracking, "commit", "-m", "keep records")
	crossLandGit(t, tracking, "update-ref", "refs/remotes/origin/main", "HEAD")
	crossLandGit(t, tracking, "update-ref", "refs/fixture-decisions/4", "HEAD")
	converted, err := os.ReadFile(filepath.Join(tracking, brief))
	if err != nil {
		t.Fatal(err)
	}
	body = string(converted)
	sourceHead := crossLandGit(t, source, "rev-parse", "HEAD")
	trackingHead := crossLandGit(t, tracking, "rev-parse", "HEAD")
	api := &attestationAPI{files: map[string]string{brief: body}, head: trackingHead}
	var prReads []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		enc := json.NewEncoder(w)
		if r.Method == "GET" {
			switch {
			case path == "/repos/"+tracker+"/git/ref/heads/main":
				_ = enc.Encode(map[string]any{"ref": "refs/heads/main", "object": map[string]any{"sha": api.head, "type": "commit"}})
				return
			case path == "/repos/"+tracker+"/commits/main":
				_ = enc.Encode(map[string]any{"sha": api.head, "files": []any{}})
				return
			case path == "/repos/"+tracker || path == "/repos/"+delivery:
				_ = enc.Encode(map[string]any{"private": true, "visibility": "private", "default_branch": "main"})
				return
			case path == "/repos/"+tracker+"/issues/7":
				_ = enc.Encode(map[string]any{"number": 7, "state": "open", "title": "missing change"})
				return
			case strings.HasSuffix(path, "/pulls/9"):
				prReads = append(prReads, path)
				sha := sourceHead
				if path != "/repos/"+delivery+"/pulls/9" {
					sha = trackingHead
				}
				_ = enc.Encode(map[string]any{"number": 9, "html_url": prURL(strings.TrimSuffix(strings.TrimPrefix(path, "/repos/"), "/pulls/9"), 9), "state": "closed", "merged": true, "merged_at": "2026-10-01T00:00:00Z", "merge_commit_sha": sha, "base": map[string]any{"ref": "main"}})
				return
			case strings.Contains(path, "/compare/"):
				base, head, _ := strings.Cut(strings.Split(path, "/compare/")[1], "...")
				if path == "/repos/"+delivery+"/compare/"+sourceHead+"...main" && split || base == head {
					_ = enc.Encode(map[string]any{"status": "identical", "total_commits": 0, "commits": []any{}, "files": []any{}})
					return
				}
				if base != trackingHead && base != sourceHead || head != api.head {
					t.Errorf("unknown fixture comparison %s", path)
					http.NotFound(w, r)
					return
				}
				_ = enc.Encode(map[string]any{"status": "ahead", "ahead_by": 1, "total_commits": 1, "commits": []any{map[string]any{"sha": api.head}}, "files": []any{}})
				return
			}
		}
		if strings.HasPrefix(path, "/repos/") && !strings.HasPrefix(path, "/repos/"+tracker+"/") {
			t.Errorf("unexpected %s on %s", r.Method, path)
			http.NotFound(w, r)
			return
		}
		api.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	deskkit.SetGitHubCustodyMinter(func(string, deskkit.ForgeRepo) (string, string, error) { return "fixture-token", srv.URL, nil })
	t.Cleanup(func() { deskkit.SetGitHubCustodyMinter(githubCustodyMint) })
	promptDir := filepath.Join(t.TempDir(), "operator's review desk")
	if err := os.Mkdir(promptDir, 0700); err != nil {
		t.Fatal(err)
	}
	prompt := filepath.Join(promptDir, "prompt.md")
	call := exec.Command(dispatch, "-test.run=^TestPublicationHandoffDispatcher$", "--", srv.URL, source, tracking, delivery, brief, prompt)
	if out, err := call.CombinedOutput(); err != nil {
		t.Fatalf("dispatch: %v %s", err, out)
	}
	if got := crossLandGit(t, tracking, "for-each-ref", "--format=%(objectname)", "refs/fixture-claims/"); got != trackingHead {
		t.Fatalf("tracking claim points to %q; want %s", got, trackingHead)
	}
	if split && crossLandGit(t, source, "for-each-ref", "refs/fixture-claims/") != "" {
		t.Fatal("verifier claim created in delivery repository")
	}
	command, err := os.ReadFile(prompt + ".command")
	if err != nil {
		t.Fatal(err)
	}
	args := capturedArgs(t, string(command))
	if len(args) != 8 || args[1] != tracker || args[2] != "main" || args[3] != "--run-record" || args[5] != "--root" || args[6] != source || args[7] != "--acceptance-forge" {
		t.Fatalf("unexpected emitted command: %s", command)
	}
	receipt, err := deskkit.RecoverVerifierAttestation(source)
	if err != nil {
		t.Fatal(err)
	}
	briefRoot := source
	if split {
		briefRoot = receipt.BriefRoot
		t.Cleanup(func() { os.RemoveAll(filepath.Dir(briefRoot)) })
		if receipt.Binding.SourceRepo != delivery || receipt.Binding.TrackingSource != trackingHead {
			t.Fatalf("lost tracking/delivery binding: %+v", receipt.Binding)
		}
	}
	if receipt.Binding.Source != sourceHead || receipt.Binding.Repo != tracker {
		t.Fatalf("wrong admission: %+v", receipt.Binding)
	}
	if split {
		args[4] = runNextDoor(t, dispatch, srv.URL, prompt, briefRoot)
	} else {
		args[4] = handoffRecord(t, tracking, body, sourceHead)
	}
	raw, err := os.ReadFile(args[4])
	if err != nil {
		t.Fatal(err)
	}
	remote := filepath.Join(t.TempDir(), "remote")
	crossLandGit(t, tracking, "clone", "--no-hardlinks", tracking, remote)
	crossLandGit(t, remote, "config", "user.name", "assay-verifier-app[bot]")
	crossLandGit(t, remote, "config", "user.email", verifierBotEmail)
	api.commit = func(file, content string) string {
		writeFixtureFile(t, filepath.Join(remote, file), content)
		crossLandGit(t, remote, "add", file)
		crossLandGit(t, remote, "commit", "-m", "record verification")
		sha := crossLandGit(t, remote, "rev-parse", "HEAD")
		crossLandGit(t, briefRoot, "fetch", remote, "HEAD")
		api.head = sha
		return sha
	}
	oldMint := mintTokenFn
	t.Cleanup(func() { mintTokenFn = oldMint; ghToken = "" })
	mintTokenFn = func(string) (deskkit.RoleCredential, error) {
		ghToken = "fixture-token"
		return deskkit.RoleCredential{Token: ghToken, Resolution: deskkit.ForgeResolution{Kind: deskkit.ForgeGitHub}}, nil
	}
	oldBudget := evidenceWriteBudget
	t.Cleanup(func() { evidenceWriteBudget = oldBudget })
	evidenceWriteBudget = func(_ string, repo string, _ int) error {
		if repo != tracker {
			t.Fatalf("write budget for %s", repo)
		}
		return nil
	}
	var messages bytes.Buffer
	oldStderr := stderr
	stderr = &messages
	t.Cleanup(func() { stderr = oldStderr })
	land := func(argv ...string) int { messages.Reset(); return run(argv) }
	if split {
		// The attacks land nothing, and the run itself lands after them.
		for name, c := range map[string]struct {
			record   string
			do, undo []string
			want     int
		}{
			"the neighbour before the work": {record: strings.ReplaceAll(string(raw), sourceHead, before), want: deskkit.ExitRefused},
			"a commit nobody has":           {record: strings.ReplaceAll(string(raw), sourceHead, strings.Repeat("d", 40)), want: deskkit.ExitUnverifiable},
			"the home left at an old state": {do: []string{"checkout", "-q", "--detach", before}, undo: []string{"checkout", "-q", "--detach", sourceHead}, want: deskkit.ExitRefused},
			"a home with another origin": {do: []string{"remote", "set-url", "origin", "https://github.com/example-org/agents.git"},
				undo: []string{"remote", "set-url", "origin", "https://github.com/" + delivery + ".git"}, want: deskkit.ExitRefused},
		} {
			attack := append([]string(nil), args[1:]...)
			if c.record != "" {
				attack[3] = filepath.Join(t.TempDir(), "run.json")
				writeFixtureFile(t, attack[3], c.record)
			}
			if c.do != nil {
				crossLandGit(t, source, c.do...)
			}
			if n := land(attack...); n != c.want || len(api.puts) != 0 {
				t.Errorf("%s: exit %d, writes %v: %s", name, n, api.puts, &messages)
			}
			if c.undo != nil {
				crossLandGit(t, source, c.undo...)
			}
		}
	}
	if n := land(args[1:]...); n != 0 || len(api.puts) != 1 || api.branch != "main" {
		t.Fatalf("emitted command exited %d, writes %v: %s\nunexpected=%v", n, api.puts, &messages, api.unexpected)
	}
	if got := api.puts[0]; !strings.HasPrefix(got.File, "docs/streams/vg/records/01/") || got.Content != string(raw) {
		t.Fatalf("landed %+v", got)
	}
	if split {
		flip := filepath.Join(t.TempDir(), "flip")
		crossLandGit(t, tracking, "clone", "-q", "--no-hardlinks", remote, flip)
		crossLandGit(t, flip, "remote", "set-url", "origin", "https://github.com/"+tracker+".git")
		crossLandGit(t, flip, "checkout", "-q", "-B", "flip", api.head)
		crossLandGit(t, flip, "update-ref", "refs/remotes/origin/main", api.head)
		t.Setenv(deskkit.CheckoutsEnv, delivery+"="+source)
		if n := land("flip", "--root", flip, "--brief", "vg/01", "--sha", trackingHead); n != 0 {
			t.Fatalf("flip: exit %d: %s", n, &messages)
		}
		if got := crossLandGit(t, flip, "show", "--format=", "--name-only", "HEAD"); !strings.HasPrefix(got, "docs/streams/vg/records/01/") || !strings.Contains(got, "-state-") {
			t.Fatalf("the flip committed %q", got)
		}
		return
	}
	missing := append([]string(nil), args[1:]...)
	missing[5] = filepath.Join(t.TempDir(), "missing")
	if n := land(missing...); n != deskkit.ExitRefused || !strings.Contains(messages.String(), "no pre-work verifier attestation") {
		t.Fatalf("missing root: got %d %s", n, &messages)
	}
	crossLandGit(t, source, "commit", "--allow-empty", "-m", "different revision")
	if n := land(args[1:]...); n != deskkit.ExitRefused || !strings.Contains(messages.String(), "attested detached source commit") {
		t.Fatalf("moved revision: got %d %s", n, &messages)
	}
	if len(api.puts) != 1 {
		t.Fatalf("refused publication wrote: %+v", api.puts)
	}
}

// capturedArgs are the literal arguments that a verifier's shell would pass to deskevidence.
func capturedArgs(t *testing.T, command string) []string {
	t.Helper()
	command = strings.ReplaceAll(command, "<absolute path>", "/record.json") // the one part that the verifier fills in
	fields, err := exec.Command("sh", "-c", "deskevidence() { printf '%s\\000' deskevidence \"$@\"; }\n"+command).Output()
	if err != nil {
		t.Fatalf("cannot read the emitted arguments: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(fields), "\x00"), "\x00")
}

// handoffRecord writes the record of a run that passed every check, outside the home.
func handoffRecord(t *testing.T, root, brief, commit string) string {
	t.Helper()
	checks, native, err := briefstore.ChecksAt(t.Context(), root, commit, brief)
	if err != nil || !native {
		t.Fatalf("the converted brief has no checks: %v", err)
	}
	who, _ := deskkit.EffectiveConfig().RoleBotIdentity("verifier")
	principal, err := runPerson("example-org/tracker")
	if err != nil {
		t.Fatal(err)
	}
	e := fact.Event{V: 1, Kind: fact.KRun, Brief: "vg/01", At: time.Date(2026, 9, 7, 2, 0, 0, 0, time.UTC), Commit: commit, Basis: fact.Recorded,
		By: fact.Actor{UID: who.ID, Login: deskkit.RoleAppLoginOrEmpty("verifier"), For: principal}, Run: &fact.Run{Verdict: fact.Pass, Tier: "strong", Model: "gpt-6-astra"}}
	for _, c := range checks {
		e.Run.Checks = append(e.Run.Checks, fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: fact.Pass})
	}
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "run.json")
	writeFixtureFile(t, file, string(raw)+"\n")
	return file
}

// workNextDoor is a repository whose second commit is the work, and the commit before it.
func workNextDoor(t *testing.T, repo string) (root, before string) {
	t.Helper()
	root = crossLandRepo(t, repo, map[string]string{vgBrief: "# Different brief, same path\n", "source.txt": "delivery fixture\n"})
	before = crossLandGit(t, root, "rev-parse", "HEAD")
	writeFixtureFile(t, filepath.Join(root, "delivery-marker.txt"), "execution home\n")
	crossLandGit(t, root, "add", ".")
	who, _ := deskkit.EffectiveConfig().RoleBotIdentity("worker")
	name := deskkit.RoleAppLoginOrEmpty("worker")
	crossLandGit(t, root, "-c", "user.name="+name, "-c", "user.email="+strconv.FormatInt(who.ID, 10)+"+"+name+"@users.noreply.github.com", "commit", "-m", "do the work (#9)\n\nBrief: track:vg/01")
	crossLandGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	return root, before
}

// forgeOfCommits puts a deskread beside statusgen that says of the caller, and of each commit it
// is asked about, that it is the verifier's.
func forgeOfCommits(t *testing.T, repo string) {
	t.Helper()
	who, _ := deskkit.EffectiveConfig().RoleBotIdentity("verifier")
	bin, err := exec.LookPath("statusgen") // which starts a deskread of its own folder only
	if err != nil {
		t.Fatal(err)
	}
	me := `{"login":"` + deskkit.RoleAppLoginOrEmpty("verifier") + `","id":` + strconv.FormatInt(who.ID, 10) + `,"type":"Bot"}`
	script := `#!/bin/sh
case "$1" in
self) echo '{"schema":1,"repos":[{"repo":"` + repo + `","self":` + me + `}]}' ;;
commit)
	found=
	while [ $# -gt 0 ]; do
		[ "$1" = --sha ] && found="$found${found:+,}{\"repo\":\"` + repo + `\",\"sha\":\"$2\",\"verified\":true,\"changes\":[],\"author\":` + strings.ReplaceAll(me, `"`, `\"`) + `,\"committer\":` + strings.ReplaceAll(me, `"`, `\"`) + `}"
		shift
	done
	echo "{\"schema\":1,\"commits\":[$found]}" ;;
changes|issue-list) echo '{"schema":1,"repos":[{"repo":"` + repo + `","changes":[],"issues":[]}]}' ;;
*) echo "no such read here: $*" >&2; exit 1 ;;
esac
`
	tool := filepath.Join(filepath.Dir(bin), "deskread")
	_ = os.Remove(tool) // it may be a link to this very test program
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// runNextDoor gives the emitted command to deskdispatch and returns the record, moved out of the
// checkout that it was written in.
func runNextDoor(t *testing.T, dispatch, api, prompt, briefRoot string) string {
	t.Helper()
	tool, err := exec.LookPath("statusgen")
	if err != nil {
		t.Fatal(err)
	}
	checker := filepath.Join(filepath.Dir(tool), "deskdispatch")
	script := "#!/bin/sh\nexec '" + dispatch + "' '-test.run=^TestPublicationHandoffChecker$' -- '" + api + "' \"$@\"\n"
	if err := os.WriteFile(checker, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	call := exec.Command(dispatch, "-test.run=^TestPublicationHandoffRun$", "-test.v", "--", api, prompt)
	out, err := call.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Fatalf("run: %v %s", err, out)
	}
	found, _ := filepath.Glob(filepath.Join(briefRoot, "docs/streams/vg/records/01/*-run-*.json"))
	if len(found) != 1 {
		t.Fatalf("records of a run: %v\n%s", found, out)
	}
	file := filepath.Join(t.TempDir(), "run.json")
	raw, err := os.ReadFile(found[0])
	if err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, file, string(raw))
	if err := os.Remove(found[0]); err != nil {
		t.Fatal(err)
	}
	return file
}
