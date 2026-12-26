package main

import (
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The deskevidence handoff test runs this companion in a process of its own.
// It supplies one loopback forge and the same Git trees used later by the writer.
func TestPublicationHandoffDispatcher(t *testing.T) {
	var fixture []string
	for i, arg := range os.Args {
		if arg == "--" {
			fixture = os.Args[i+1:]
			break
		}
	}
	if len(fixture) == 0 {
		t.Skip("companion to TestDispatchPublicationHandoff")
	}
	if len(fixture) != 6 {
		t.Fatal("invalid local handoff fixture")
	}
	api, source, tracking, deliveryRepo, brief, prompt := fixture[0], fixture[1], fixture[2], fixture[3], fixture[4], fixture[5]
	endpoint, err := url.Parse(api)
	if err != nil || endpoint.Scheme != "http" || !net.ParseIP(endpoint.Hostname()).IsLoopback() {
		t.Fatal("handoff fixture requires a loopback forge")
	}
	const tracker = "example-org/tracker"
	home := t.TempDir()
	isolateClaimTool(t, home)
	withPortsOnPath(t, goDecisionBinary, goClaimBinary)
	handoffRoster(t, home)
	deskkit.SetGitHubCustodyMinter(func(string, deskkit.ForgeRepo) (string, string, error) { return ghStampToken, api, nil })
	oldExec := execCommand
	defer func() { execCommand = oldExec }()
	claimed, decided := "", ""
	execCommand = func(name string, args ...string) *exec.Cmd {
		switch filepath.Base(name) {
		case "git":
			return exec.Command(name, args...)
		case "deskwt":
			return exec.Command("printf", "%s\n", source)
		case goDecisionBinary, goClaimBinary:
			var repo string
			for i, arg := range args {
				if arg == "--repo" && i+1 < len(args) {
					repo = args[i+1]
				}
			}
			root := tracking
			if repo != tracker {
				root = source
			}
			if repo != tracker && repo != deliveryRepo {
				t.Errorf("unknown fixture repository %q", repo)
				return exec.Command("false")
			}
			if filepath.Base(name) == goDecisionBinary && args[0] == "ensure" {
				decided = repo
				return exec.Command("git", "-C", root, "show-ref", "--verify", "refs/fixture-decisions/4")
			}
			if args[0] == "acquire" {
				claimed = repo
				return exec.Command("git", "-C", root, "update-ref", "refs/fixture-claims/"+args[1], "HEAD")
			}
			return exec.Command("true")
		default:
			t.Errorf("unhandled dispatch child %s %v", name, args)
			return exec.Command("false")
		}
	}
	appendDispatchRecord = func(*deskkit.DispatchRecord) error { return nil }
	args := []string{"vg/01", "--kit", "verifier", "--model", "gpt-6-astra", "--tier", "strong", "--repo", deliveryRepo,
		"--root", source, "--claim-root", tracking, "--brief", filepath.Join(tracking, brief), "--gate-human", "--prompt-file", prompt}
	if err := cmdDispatch(args); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if decided != tracker || claimed != tracker {
		t.Fatalf("decision=%q claim=%q, want both in %q", decided, claimed, tracker)
	}
	b, err := os.ReadFile(emittedPathFor(prompt))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "deskdispatch --run-checks ") {
			if err := os.WriteFile(prompt+".run", []byte(line), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasPrefix(line, "deskevidence ") {
			if err := os.WriteFile(prompt+".command", []byte(line), 0600); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("no publication command in dispatch assignment")
}

func handoffRoster(t *testing.T, home string) {
	t.Helper()
	// Which models are strong is read from the roster file only.
	var roster strings.Builder
	for _, line := range os.Environ() {
		if strings.HasPrefix(line, "ASSAY_") {
			roster.WriteString(line + "\n")
		}
	}
	if err := os.MkdirAll(filepath.Join(home, ".config", "assay"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "assay", "roster.env"), []byte(roster.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	listStrong(t, home, "gpt-6-astra")
}

// TestPublicationHandoffRun carries the emitted command for the checks out, with the real statusgen.
func TestPublicationHandoffRun(t *testing.T) {
	at := slices.Index(os.Args, "--")
	if at < 0 || len(os.Args) != at+3 {
		t.Skip("companion to TestDispatchPublicationHandoff")
	}
	api, prompt := os.Args[at+1], os.Args[at+2]
	handoffRoster(t, t.TempDir())
	deskkit.SetGitHubCustodyMinter(func(string, deskkit.ForgeRepo) (string, string, error) { return ghStampToken, api, nil })
	oldPath := lookPath
	defer func() { lookPath = oldPath }()
	lookPath = exec.LookPath
	line, err := os.ReadFile(prompt + ".run")
	if err != nil {
		t.Fatal(err)
	}
	args, err := exec.Command("sh", "-c", "deskdispatch() { printf '%s\\000' \"$@\"; }\n"+string(line)).Output()
	if err != nil {
		t.Fatal(err)
	}
	if code := run(strings.Split(strings.TrimSuffix(string(args), "\x00"), "\x00")); code != 0 {
		t.Fatalf("exit %d", code)
	}
}

// TestPublicationHandoffChecker is the deskdispatch that statusgen asks for the admission of that run.
func TestPublicationHandoffChecker(t *testing.T) {
	at := slices.Index(os.Args, "--")
	if at < 0 || len(os.Args) != at+7 {
		t.Skip("companion to TestDispatchPublicationHandoff")
	}
	deskkit.SetGitHubCustodyMinter(func(string, deskkit.ForgeRepo) (string, string, error) { return ghStampToken, os.Args[at+1], nil })
	os.Exit(run(os.Args[at+2:]))
}
