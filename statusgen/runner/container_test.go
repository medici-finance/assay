package runner

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

const someImage = "example.invalid/img@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// fakeTool is a stand-in docker that logs how it was called and runs what body says for "run".
// began "$@" does what bash in the container does first.
func fakeTool(t *testing.T, body string) (tool, log string) {
	t.Helper()
	dir := t.TempDir()
	tool, log = filepath.Join(dir, "docker"), filepath.Join(dir, "log")
	script := "#!/bin/bash\nprintf '%s\\n' \"$*\" >> " + log + "\n[ \"$1\" = run ] || exit 0\n" + `
began() { for a; do case $a in type=bind,*,target=/check) a=${a%,target=/check}; echo yes >"${a#*source=}/go/began";; esac; done; }
` + body + "\n"
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return "docker", log
}

func TestContainerCall(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	run := func(tool string, c fact.Check) (fact.CheckResult, Observation) {
		r := testRunner(t, rp)
		r.Timeout = 2 * time.Second
		r.Lanes["ci"] = Lane{Sandbox: Container{Tool: tool, Image: someImage}}
		got, seen, _ := ask(t, r, commit, c)
		return got, seen
	}
	tool, log := fakeTool(t, `began "$@"; while [ $# -gt 0 ]; do [ "$1" = --env-file ] && { stat -c %a "$2"; cat "$2"; }; shift; done`)
	got, _ := run(tool, one("1", "ci", "true", fact.Expect{Kind: "lines", Op: "contains", Value: "600"},
		fact.Expect{Kind: "lines", Op: "contains", Value: "GOPROXY=off"}, fact.Expect{Kind: "stdout", Op: "excludes", Value: "\nPATH="}))
	if got.Result != fact.Pass || got.Sandbox != "container:"+someImage {
		t.Errorf("%+v", got)
	}
	b, _ := os.ReadFile(log)
	calls := string(b)
	for _, want := range []string{"--network none", "--read-only", "--cap-drop ALL", "no-new-privileges", "--pull never",
		"--entrypoint /bin/bash", someImage + " -o pipefail -c true", ",readonly", "rm --force sg-"} {
		if !strings.Contains(calls, want) {
			t.Errorf("no %q in %s", want, calls)
		}
	}
	if strings.Contains(calls, "GOPROXY") {
		t.Error("a variable is on the command line")
	}

	tool, log = fakeTool(t, `began "$@"`)
	beside := testRunner(t, rp)
	beside.Beside = map[string]Neighbour{"lib": {Dir: rp.dir}}
	beside.Lanes["ci"] = Lane{Sandbox: Container{Tool: tool, Image: someImage}}
	c := one("1", "ci", "true")
	c.Repos = []string{"lib"}
	if got, seen, _ := ask(t, beside, commit, c); got.Result != fact.Pass {
		t.Errorf("got %v: %s", got.Result, seen.Why)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), ",target=/check/src/lib,readonly") {
		t.Errorf("the neighbour is not shown read-only: %s", b)
	}

	tool, _ = fakeTool(t, "echo no daemon >&2; exit 125")
	if got, seen := run(tool, one("1", "ci", "true", fact.Expect{Kind: "exit", Value: "125"})); got.Result != fact.Unknown || !strings.Contains(seen.Why, "no daemon") {
		t.Errorf("a container that never started answered %v (%s)", got.Result, seen.Why)
	}

	tool, log = fakeTool(t, "exec sleep 30")
	if got, _ := run(tool, one("1", "ci", "true")); got.Result != fact.Unknown {
		t.Errorf("timeout gave %v", got.Result)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "rm --force sg-") {
		t.Error("a timed-out container was left running")
	}
}

func TestImageNeedsDigest(t *testing.T) {
	for _, image := range []string{"", "img", "img:latest", "img@sha256:abc"} {
		for _, box := range []Sandbox{Container{Tool: "true", Image: image}, Sealed{image}} {
			if box.Ready(t.Context()) == nil {
				t.Errorf("%T accepted %q", box, image)
			}
		}
	}
}

// alone: the only interface of this machine that is up is its loopback.
func alone(t *testing.T) bool {
	t.Helper()
	ifs, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	ifs = slices.DeleteFunc(ifs, func(i net.Interface) bool { return i.Flags&net.FlagUp == 0 })
	return len(ifs) == 1 && ifs[0].Flags&net.FlagLoopback != 0
}

// A machine without a network, such as the sandbox of a check, is one where it runs.
func TestSealedRefusesANetwork(t *testing.T) {
	rp := newRepo(t)
	commit := rp.commit(map[string]string{"f": "x"})
	r := testRunner(t, rp)
	r.Lanes["ci"] = Lane{Sandbox: Sealed{someImage}}
	want := fact.Unknown
	// TestContainerLive sets SG_SEALED inside a --network none container.
	if os.Getenv("SG_SEALED") != "" || runtime.GOOS == "linux" && alone(t) {
		want = fact.Pass
	}
	if got, seen, _ := ask(t, r, commit, one("1", "ci", "true")); got.Result != want {
		t.Errorf("got %v (%s), want %v", got.Result, seen.Why, want)
	}
	if want == fact.Pass && os.Getenv("SG_SEALED") == "" {
		t.Skip("no network here, so nobody looked whether it refuses one")
	}
}

// TestContainerLive needs a container tool and an image with bash, git and Go, for example
// SG_TEST_CONTAINER="docker golang@sha256:...".
func TestContainerLive(t *testing.T) {
	tool, image, ok := strings.Cut(os.Getenv("SG_TEST_CONTAINER"), " ")
	if !ok {
		t.Skip("SG_TEST_CONTAINER is not set")
	}
	rp := newRepo(t)
	commit := rp.commit(map[string]string{
		"go.mod": "module example.test/m\n\ngo 1.21\n", "m.go": "package m\n",
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestReal(t *testing.T) {}\n",
	})
	t.Setenv("GH_TOKEN", "leak-me")
	for _, c := range []struct {
		run  string
		want fact.Result
	}{
		{"go test ./...", fact.Pass},
		{"git log --oneline && git diff --quiet HEAD", fact.Pass},
		{"touch /tmp/x \"$HOME/x\" ./x", fact.Pass},
		{"echo ok; exit 1", fact.Fail},
		{"exec 3<>/dev/tcp/192.0.2.1/80", fact.Fail},
		{"echo x > /usr/planted", fact.Fail},
		{"git -C ../lib show origin/main:m.go && test -f ../lib/go.mod", fact.Pass},
		{"echo x > ../lib/planted", fact.Fail},
		{"env | grep leak-me", fact.Fail},
		{"no-such-tool", fact.Unknown},
		{"(setsid sleep 97531 &) ; sleep 60", fact.Unknown},
	} {
		r := testRunner(t, rp)
		r.Timeout = 5 * time.Minute // the image has no build cache
		r.Lanes["ci"] = Lane{Sandbox: Container{Tool: tool, Image: image}}
		if c.want == fact.Unknown {
			r.Timeout = 3 * time.Second
		}
		r.Beside = map[string]Neighbour{"lib": {Dir: rp.dir}}
		check := one("1", "ci", c.run)
		check.Repos = []string{"lib"}
		if got, seen, _ := ask(t, r, commit, check); got.Result != c.want {
			t.Errorf("%s: got %v (%s), want %v\n%s", c.run, got.Result, seen.Why, c.want, seen.Tail)
		}
	}
	if alive("sleep\x0097531") {
		t.Error("a daemonised child outlived its container")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(tool, "run", "--rm", "--network", "none", "-e", "SG_SEALED=1", "--mount", "type=bind,source="+self+",target=/t,readonly",
		image, "/t", "-test.run", "TestSealedRefusesANetwork").CombinedOutput()
	if err != nil {
		t.Errorf("inside a sealed container: %v\n%s", err, out)
	}
}
