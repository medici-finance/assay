package wiring

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The verify-runner image's witness entrypoint (images/verify-runner/witness.sh)
// carries out in a pod what the host ordered: given a <stream>/<NN> key it runs
// `statusgen verifyrun --ordered` in an empty network namespace and prints the
// file that statusgen wrote, for the host to take over.

const witnessEntrypoint = "../images/verify-runner/witness.sh"

const witnessFixtureBrief = "docs/streams/fx/brief-01-fixture.md"

type witnessFixture struct {
	home, admit, scratch, marker string
}

// newWitnessFixture builds a committed home holding one brief whose single
// Verify row touches a marker outside the home, and an admission directory
// holding the order that the host would have made for it.
func newWitnessFixture(t *testing.T) witnessFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only: the entrypoint is a bash script")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("SKIP (could-not-check, not a pass): no bash on this host")
	}
	outside := t.TempDir()
	fx := witnessFixture{
		home:    t.TempDir(),
		admit:   filepath.Join(outside, "admission"),
		scratch: filepath.Join(outside, "scratch"),
		marker:  filepath.Join(outside, "ran"),
	}
	for _, d := range []string{fx.admit, fx.scratch, filepath.Join(fx.home, "docs", "streams", "fx")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, fx.home, "init", "-q")
	tick := "`"
	putFile(t, filepath.Join(fx.home, witnessFixtureBrief), "# Fixture\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | "+tick+"touch "+fx.marker+tick+" | exit 0 |\n\n## Evidence\n\n## Review\n\nnone\n")
	runGit(t, fx.home, "add", ".")
	runGit(t, fx.home, "commit", "-m", "fixture")
	putFile(t, filepath.Join(fx.admit, "order.json"), `{"brief":"fx/01"}`) // what the script asks of it; statusgen reads the rest
	return fx
}

// run starts the entrypoint at script with key, with bin first on PATH and
// none of the caller's CI or desk variables.
func (fx witnessFixture) run(t *testing.T, script, bin, key string) (int, string, string) {
	t.Helper()
	cmd := exec.Command("bash", script, key)
	cmd.Env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + fx.scratch,
		"VR_WORK_DIR=" + fx.home,
		"VR_ADMISSION_DIR=" + fx.admit,
		"VR_SCRATCH_DIR=" + fx.scratch,
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("start %s: %v", script, err)
	}
	return code, stdout.String(), stderr.String()
}

// recordingStatusgen is a statusgen stand-in that records that it was started.
func recordingStatusgen(t *testing.T) (bin, log string) {
	t.Helper()
	bin = t.TempDir()
	log = filepath.Join(t.TempDir(), "calls")
	putFile(t, filepath.Join(bin, "statusgen"), "#!/bin/sh\necho \"$*\" >> '"+log+"'\nexit 0\n")
	if err := os.Chmod(filepath.Join(bin, "statusgen"), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

// regression: #4264
// TestWitnessKeyRefusals: a key run with no order, an order that cannot be read
// or is for another brief, or a symlink on the way to the brief exits 2 before
// statusgen is started, so no row runs. Portable: every refusal is decided
// before the script reads its network namespace.
func TestWitnessKeyRefusals(t *testing.T) {
	fx := newWitnessFixture(t)
	bin, log := recordingStatusgen(t)
	order := filepath.Join(fx.admit, "order.json")
	good := getFile(t, order)
	streams := filepath.Join(fx.home, "docs", "streams")
	cases := []struct {
		name, why       string
		mutate, restore func()
	}{
		{name: "no order", why: "no order at",
			mutate:  func() { mustRename(t, order, order+".off") },
			restore: func() { mustRename(t, order+".off", order) }},
		{name: "another brief's order", why: "is not for fx/01",
			mutate:  func() { putFile(t, order, `{"brief":"fx/02"}`) },
			restore: func() { putFile(t, order, good) }},
		{name: "an order cut short", why: "is not for fx/01",
			mutate:  func() { putFile(t, order, `{"brief":`) },
			restore: func() { putFile(t, order, good) }},
		{name: "symlinked stream directory", why: "is a symlink",
			mutate: func() {
				real := filepath.Join(t.TempDir(), "fx")
				mustRename(t, filepath.Join(streams, "fx"), real)
				if err := os.Symlink(real, filepath.Join(streams, "fx")); err != nil {
					t.Fatal(err)
				}
			},
			restore: func() {
				link := filepath.Join(streams, "fx")
				real, err := os.Readlink(link)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				mustRename(t, real, link)
			}},
	}
	for _, c := range cases {
		c.mutate()
		code, _, stderr := fx.run(t, witnessEntrypoint, bin, "fx/01")
		c.restore()
		if code != 2 || !strings.Contains(stderr, c.why) {
			t.Fatalf("%s: exit %d stderr %q, want exit 2 naming %q", c.name, code, stderr, c.why)
		}
		if calls := getFile(t, log); calls != "" {
			t.Fatalf("%s: statusgen was started: %q", c.name, calls)
		}
		if _, err := os.Stat(fx.marker); err == nil {
			t.Fatalf("%s: a Verify row ran", c.name)
		}
	}
}

func mustRename(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

// witnessStubs puts stand-ins for the namespace tools and statusgen on a PATH
// directory. In "writes" mode statusgen writes its file, reports it and
// exits 1; in "refuses" mode a file appears at that path that statusgen
// did not write, and it exits 3 as its exclusive create would. The two
// "forges-" modes are "refuses" with the report's words planted where a row
// could put them: in a run log file beside that path, or before the end of
// statusgen's output.
func witnessStubs(t *testing.T, mode string) (bin, log string) {
	t.Helper()
	bin = t.TempDir()
	log = filepath.Join(t.TempDir(), "calls")
	putFile(t, log, "")
	act := `printf 'table\n' > "$w"; printf '\nrun written to %s\n' "$w"; exit 1`
	// a row that wrote to the path itself, so statusgen's exclusive create is refused
	refused := `printf 'other\n' > "$w"; echo "statusgen verifyrun: open $w: file exists" >&2; exit 3`
	switch mode {
	case "refuses":
		act = refused
	case "forges-log":
		// the row also appends statusgen's report to any run log beside the path
		act = `for f in "${w%/*}"/vr-run.*; do [ -f "$f" ] && printf 'run written to %s\n' "$w" >> "$f"; done; ` + refused
	case "forges-early":
		// the report's words reach statusgen's output before its own last line
		act = `printf 'run written to %s\n| table |\n' "$w"; ` + refused
	}
	for name, body := range map[string]string{
		"readlink": "#!/bin/sh\necho 'net:[1]'\n",
		"unshare":  "#!/bin/sh\nshift 3\nexec \"$@\"\n",
		// python3 -I -c <code> <outer id> <command...>: the step into the namespace
		"python3": "#!/bin/sh\nshift 4\nexec \"$@\"\n",
		"statusgen": "#!/bin/sh\n" +
			"echo run >> " + shq(t, log) + "\n" +
			"w=; prev=\n" +
			"for a in \"$@\"; do [ \"$prev\" = --out ] && w=$a; prev=$a; done\n" +
			act + "\n",
	} {
		putFile(t, filepath.Join(bin, name), body)
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin, log
}

// regression: #4268
// TestWitnessLeftoverFile: a file or a link already at the path of the answer exits 2
// before statusgen starts, and neither is printed as this run's.
func TestWitnessLeftoverFile(t *testing.T) {
	for _, kind := range []string{"file", "dangling link"} {
		fx := newWitnessFixture(t)
		bin, log := witnessStubs(t, "refuses")
		witness := filepath.Join(fx.scratch, "vr-answer.json")
		if kind == "file" {
			putFile(t, witness, "left over\n")
		} else if err := os.Symlink(filepath.Join(fx.scratch, "absent"), witness); err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := fx.run(t, witnessEntrypoint, bin, "fx/01")
		if code != 2 || !strings.Contains(stderr, "already exists") || strings.Contains(stdout, "vr-answer ") {
			t.Errorf("%s: exit %d stdout %q stderr %q, want exit 2 and nothing handed off", kind, code, stdout, stderr)
		}
		if calls := getFile(t, log); calls != "" {
			t.Errorf("%s: statusgen was started: %q", kind, calls)
		}
	}
}

// regression: #4268
// TestWitnessHandOff: the hand-off line is printed only for a file that statusgen
// reports writing in this run, and the run keeps statusgen's exit status.
func TestWitnessHandOff(t *testing.T) {
	fx := newWitnessFixture(t)
	bin, _ := witnessStubs(t, "refuses")
	code, stdout, stderr := fx.run(t, witnessEntrypoint, bin, "fx/01")
	if code != 3 || strings.Contains(stdout, "vr-answer ") || !strings.Contains(stderr, "nothing is handed off") {
		t.Errorf("refused write: exit %d stdout %q stderr %q, want exit 3 and nothing handed off", code, stdout, stderr)
	}

	fx = newWitnessFixture(t)
	bin, _ = witnessStubs(t, "writes")
	code, stdout, stderr = fx.run(t, witnessEntrypoint, bin, "fx/01")
	want := "\nvr-answer " + base64.StdEncoding.EncodeToString([]byte("table\n")) + "\n"
	if code != 1 || !strings.HasSuffix(stdout, want) {
		t.Errorf("written witness: exit %d stdout %q stderr %q, want exit 1 ending %q", code, stdout, stderr, want)
	}
	if left, err := filepath.Glob(filepath.Join(fx.scratch, "vr-run.*")); err != nil || len(left) != 0 {
		t.Errorf("the run log was left behind: %v %v", left, err)
	}
}

// childNames are what an entrypoint may hand to a row: where to find things, who and where the row
// runs, and how Go is set up.
var childNames = strings.Fields(`PATH HOME TMPDIR USER LOGNAME SHELL LANG LANGUAGE TERM COLORTERM NO_COLOR TZ
	COLUMNS LINES CI GOROOT GOPATH GOCACHE GOMODCACHE GOFLAGS GOTOOLCHAIN GOPROXY GOSUMDB GONOSUMDB GONOPROXY
	GOPRIVATE GOINSECURE GOVCS GODEBUG GOEXPERIMENT GOOS GOARCH GOAMD64 GOARM GOARM64 GO386 GOWORK GOTMPDIR
	GOMAXPROCS GOGC GOMEMLIMIT GOTRACEBACK GORACE GOCOVERDIR GOFIPS140 CGO_ENABLED CC CXX
	HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY SSL_CERT_FILE SSL_CERT_DIR`)

// regression: #8033
// TestWitnessChildEnv: executed directly with a startup file in BASH_ENV and
// ENV, an exported function and a stray variable in its environment, the
// entrypoint starts every child that runs a shell (the probe's checks, the
// namespace wrapper, statusgen and the rows behind it) with none of them. The
// children are bash stand-ins, so a startup setting that reached one would run.
// Each child still gets PATH and HOME.
func TestWitnessChildEnv(t *testing.T) {
	requireStageBash(t)
	for _, key := range []string{"probe", "fx/01"} {
		fx := newWitnessFixture(t)
		dir := t.TempDir()
		marker, rec, rc := filepath.Join(dir, "ran"), filepath.Join(dir, "env"), filepath.Join(dir, "startup")
		putFile(t, rc, "echo startup-file >> "+shq(t, marker)+"\n")
		bin := t.TempDir()
		record := func(name string) string {
			return "{ echo '== " + name + "'; env; } >> " + shq(t, rec) + "\n"
		}
		for name, body := range map[string]string{
			"readlink":  "echo 'net:[1]'\n",
			"unshare":   record("unshare") + "shift 3\nexec \"$@\"\n",
			"python3":   record("python3") + "shift 4\nexec \"$@\"\n",
			"statusgen": record("statusgen"),
			"timeout":   record("timeout") + "exit 1\n",
			"getent":    "exit 1\n",
			"go":        "exit 1\n",
			// The probe's PostgreSQL start (#8392): the image's postgres account, and an
			// initdb and pg_ctl that leave what the probe reads.
			"id": "case $* in '-g postgres') echo 103 ;; *) echo 100 ;; esac\n",
			"initdb": record("initdb") + "while [ $# -gt 0 ]; do [ \"$1\" != -D ] || d=$2; shift; done\n" +
				"mkdir -p \"$d\" && printf 'local all all scram-sha-256\\nhost all all 127.0.0.1/32 scram-sha-256\\n' > \"$d/pg_hba.conf\"\n",
			"pg_ctl": record("pg_ctl") + "for a; do [ \"$p\" != -D ] || d=$a; [ \"$p\" != -o ] || o=$a; p=$a; done\n" +
				"case $p in start) printf '%s\\n' $$ \"$d\" 0 \"${o##*port=}\" \"$d\" 127.0.0.1 0 'ready   ' | sed '4s/ .*//' > \"$d/postmaster.pid\" ;;\n" +
				"stop) rm -f \"$d/postmaster.pid\" ;; esac\n",
		} {
			putFile(t, filepath.Join(bin, name), "#!/bin/bash\n"+body)
			if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		script, err := filepath.Abs(witnessEntrypoint)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(script, key)
		cmd.Env = []string{
			"PATH=" + bin + string(os.PathListSeparator) + "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			"HOME=" + fx.scratch,
			"VR_WORK_DIR=" + fx.home,
			"VR_ADMISSION_DIR=" + fx.admit,
			"VR_SCRATCH_DIR=" + fx.scratch,
			"BASH_ENV=" + rc,
			"ENV=" + rc,
			"BASH_FUNC_env%%=() { echo exported-function >> " + shq(t, marker) + "; }",
			"WITNESS_STRAY=1",
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", key, err, out)
		}
		if got, err := os.ReadFile(marker); err == nil {
			t.Errorf("%s: a child ran the caller's startup settings: %q", key, got)
		}
		sections := strings.Split(getFile(t, rec), "== ")[1:]
		if len(sections) < 2 {
			t.Fatalf("%s: %d children recorded, want the wrapper and statusgen at least", key, len(sections))
		}
		for _, s := range sections {
			name, env, _ := strings.Cut(s, "\n")
			for _, kv := range strings.Split(env, "\n") {
				for _, bad := range []string{"BASH_ENV=", "ENV=", "BASH_FUNC_", "WITNESS_STRAY=", "VR_"} {
					if strings.HasPrefix(kv, bad) {
						t.Errorf("%s: %s was started with %q", key, name, kv)
					}
				}
			}
			for _, want := range []string{"\nPATH=" + bin, "\nHOME=" + fx.scratch + "\n"} {
				if !strings.Contains("\n"+env, want) {
					t.Errorf("%s: %s was started without %q", key, name, strings.TrimSpace(want))
				}
			}
		}
	}
}

// regression: #8033
// TestWitnessEnvAllowList: the names the entrypoint lets reach its children are the reviewed ones,
// and a login is dropped from every one that holds an address. None of them names a credential.
func TestWitnessEnvAllowList(t *testing.T) {
	src := getFile(t, witnessEntrypoint)
	list := func(re string) []string {
		m := regexp.MustCompile(re).FindStringSubmatch(src)
		if m == nil {
			t.Fatalf("%s: no match for %s", witnessEntrypoint, re)
		}
		return strings.Fields(m[1])
	}
	names := list(`(?s)\nCHILD_ENV_NAMES=\(([^)]*)\)\n`)
	for _, n := range names {
		if !slices.Contains(childNames, n) {
			t.Errorf("CHILD_ENV_NAMES carries %s, which nobody reviewed for a row", n)
		}
	}
	if len(names) < 10 || !slices.Contains(names, "PATH") {
		t.Errorf("CHILD_ENV_NAMES parsed as %q", names)
	}
	urls := list(`\nCHILD_ENV_URLS='([^']*)'\n`)
	slices.Sort(urls)
	want := []string{"ALL_PROXY", "GOPROXY", "GOSUMDB", "HTTPS_PROXY", "HTTP_PROXY"}
	if !slices.Equal(urls, want) {
		t.Errorf("CHILD_ENV_URLS = %q, want %q", urls, want)
	}
}

// regression: #4268 F-sec-1
// TestWitnessForgedReport: a file statusgen did not write is not handed off when
// a row plants the report's words in a file beside it or earlier in
// statusgen's output: only statusgen's own last line counts.
func TestWitnessForgedReport(t *testing.T) {
	for _, mode := range []string{"forges-log", "forges-early"} {
		fx := newWitnessFixture(t)
		bin, _ := witnessStubs(t, mode)
		code, stdout, stderr := fx.run(t, witnessEntrypoint, bin, "fx/01")
		if code != 3 || strings.Contains(stdout, "vr-answer ") || !strings.Contains(stderr, "nothing is handed off") {
			t.Errorf("%s: exit %d stdout %q stderr %q, want exit 3 and nothing handed off", mode, code, stdout, stderr)
		}
	}
}
