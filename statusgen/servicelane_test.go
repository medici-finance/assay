package main

import (
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The disposable-PostgreSQL lane (verifyrun-services/03, decision issue
// #8271). Rows 1 to 7 of the brief run here on fakes: `unshare`, `initdb`,
// `postgres`, `pg_ctl` and `psql` are #!/bin/sh scripts in a directory put
// first on PATH, each logging its call to an `events` file beside it, and
// the server is a `sleep` whose pid the fake pg_ctl records. Files beside
// the fakes plant each failure. TestServiceLaneRealServer and
// TestServiceLaneRequiresPassword need the real binaries and a nested user
// namespace, and skip elsewhere.

const laneDSNCell = "service:disposable-postgres:" + dsnName

// laneFakeScripts are the fakes, by name. `${0%/*}` is the fakes' own
// directory, where their control files and logs live.
var laneFakeScripts = map[string]string{
	"unshare": `d=${0%/*}
echo "unshare $*" >> "$d/events"
if [ -e "$d/refuse-unshare" ]; then echo "unshare: write failed /proc/self/uid_map: Operation not permitted" >&2; exit 1; fi
while [ $# -gt 0 ]; do
  case "$1" in
    --user|--map-user=*|--map-group=*) shift ;;
    -*) echo "fake unshare: refused flag $1" >&2; exit 2 ;;
    *) break ;;
  esac
done
FAKE_IN_NS=1 exec "$@"
`,
	"postgres": `d=${0%/*}
echo "postgres ns=${FAKE_IN_NS:-0} $*" >> "$d/events"
echo "postgres (PostgreSQL) 15.99-fake"
`,
	"initdb": `d=${0%/*}
echo "initdb ns=${FAKE_IN_NS:-0} $*" >> "$d/events"
if [ -e "$d/fail-initdb" ]; then echo "initdb: planted failure" >&2; exit 1; fi
data= method=trust pw=
while [ $# -gt 0 ]; do
  case "$1" in
    -D) data=$2; shift 2 ;;
    -A) method=$2; shift 2 ;;
    --pwfile=*) pw=${1#--pwfile=}; shift ;;
    *) shift ;;
  esac
done
[ -e "$d/hba-trust" ] && method=trust
/bin/mkdir -p "$data" || exit 1
if [ -n "$pw" ]; then read -r line < "$pw" || exit 1; printf '%s' "$line" > "$d/bootstrap-pw"; fi
printf 'local all all %s\nhost all all 127.0.0.1/32 %s\nhost all all ::1/128 %s\n' "$method" "$method" "$method" > "$data/pg_hba.conf"
`,
	"pg_ctl": `d=${0%/*}
echo "pg_ctl ns=${FAKE_IN_NS:-0} $*" >> "$d/events"
data= opts= act=
while [ $# -gt 0 ]; do
  case "$1" in
    -D) data=$2; shift 2 ;;
    -o) opts=$2; shift 2 ;;
    -l|-t|-m) shift 2 ;;
    start|stop) act=$1; shift ;;
    *) shift ;;
  esac
done
case "$act" in
start)
  if [ -e "$d/fail-start" ]; then echo "pg_ctl: could not start server" >&2; exit 1; fi
  port= listen=
  for o in $opts; do
    case "$o" in
      port=*) port=${o#port=} ;;
      listen_addresses=*) listen=${o#listen_addresses=} ;;
    esac
  done
  [ -e "$d/listen-any" ] && listen=0.0.0.0
  /bin/sleep 300 </dev/null >/dev/null 2>&1 &
  pid=$!
  echo "$pid" >> "$d/pids"
  st=ready
  [ -e "$d/never-ready" ] && st=starting
  printf '%s\n%s\n0\n%s\n/tmp\n%s\n0 0\n%s\n' "$pid" "$data" "$port" "$listen" "$st" > "$data/postmaster.pid"
  ;;
stop)
  [ -e "$d/stop-delay" ] && /bin/sleep 1
  if [ -e "$d/keep-alive" ]; then /bin/rm -f "$data/postmaster.pid"; exit 0; fi
  read -r pid < "$data/postmaster.pid"
  kill -9 "$pid" 2>/dev/null
  while alive "$pid"; do /bin/sleep 0.05; done
  /bin/rm -f "$data/postmaster.pid"
  echo "stopped" >> "$d/events"
  ;;
esac
`,
	"psql": `d=${0%/*}
echo "psql ns=${FAKE_IN_NS:-0} $*" >> "$d/events"
read -r want < "$d/bootstrap-pw"
if [ "$PGPASSWORD" != "$want" ]; then echo "psql: FATAL: password authentication failed" >&2; exit 2; fi
case "$*" in
*rolsuper*)
  s=$(/bin/cat "$d/sql" 2>/dev/null)
  case "$s" in *NOSUPERUSER*) echo f ;; *) echo t ;; esac
  exit 0 ;;
esac
if [ -e "$d/fail-psql" ]; then echo "psql: planted failure near: $(/bin/cat)" >&2; exit 2; fi
/bin/cat >> "$d/sql"
`,
}

// laneFakes installs the fakes first on PATH and points the lane's knobs at
// them: the account maps uid 999, the process list is the fakes' own `pids`
// file, and readiness waits two seconds. It returns the fakes' directory.
func laneFakes(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only: the fakes are #!/bin/sh scripts")
	}
	bin := t.TempDir()
	for name, body := range laneFakeScripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+laneAliveSh+body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dirs, account, procs, ready := serviceLaneBinDirs, serviceLaneAccountFn, serviceLaneProcsFn, serviceLaneReadyWait
	serviceLaneBinDirs = nil
	serviceLaneAccountFn = func() (string, string, error) { return "999", "999", nil }
	serviceLaneProcsFn = func() ([]int, error) { return laneLivePids(t, bin), nil }
	serviceLaneReadyWait = 2 * time.Second
	t.Cleanup(func() {
		for _, pid := range laneLivePids(t, bin) {
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
			}
		}
		serviceLaneBinDirs, serviceLaneAccountFn, serviceLaneProcsFn, serviceLaneReadyWait = dirs, account, procs, ready
	})
	return bin
}

// laneLivePids are the fake servers still alive.
func laneLivePids(t *testing.T, bin string) []int {
	raw, err := os.ReadFile(filepath.Join(bin, "pids"))
	if err != nil {
		return nil
	}
	var live []int
	for _, f := range strings.Fields(string(raw)) {
		pid, err := strconv.Atoi(f)
		if err != nil {
			t.Fatalf("pids file: %v", err)
		}
		if laneAlive(pid) {
			live = append(live, pid)
		}
	}
	return live
}

// The fixture's two liveness probes, laneAliveSh for the fakes and laneAlive
// for the test, agree with each other and with pg_alive in
// images/verify-runner/witness.sh and the lane's own serviceLaneProcs: a
// zombie is not alive (#9215). Signal 0 and `kill -0` succeed on a zombie,
// and under a PID 1 that does not reap (statusgen verifyrun in the verifier
// container) every orphaned fake server stays one, so neither may decide
// alone. With /proc the state letter in /proc/<pid>/stat decides (Z zombie,
// X dead); without it, the first letter of `ps -o stat=` does; with neither,
// the signal probe is the fallback.

// laneAliveSh defines `alive <pid>` for the fakes: whether pid is a live
// process. A zombie is not.
const laneAliveSh = `alive() {
  if [ -d /proc/self ]; then
    { IFS= read -r s < "/proc/$1/stat"; } 2>/dev/null || return 1
    s=${s##*) }
    case $s in Z*|X*) return 1 ;; esac
    return 0
  fi
  if command -v ps >/dev/null 2>&1; then
    s=$(ps -o stat= -p "$1" 2>/dev/null) || return 1
    s=${s#"${s%%[! ]*}"}
    case $s in ''|Z*|X*) return 1 ;; esac
    return 0
  fi
  kill -0 "$1" 2>/dev/null
}
`

// laneAlive reports whether pid is a live process. A zombie is not.
func laneAlive(pid int) bool {
	if _, err := os.Stat("/proc/self"); err == nil {
		raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
		if err != nil {
			return false // no such process
		}
		s := string(raw)
		if i := strings.LastIndex(s, ") "); i >= 0 {
			s = s[i+2:]
		}
		return !strings.HasPrefix(s, "Z") && !strings.HasPrefix(s, "X")
	}
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	var ee *exec.ExitError
	switch {
	case err == nil:
		s := strings.TrimSpace(string(out))
		return s != "" && s[0] != 'Z' && s[0] != 'X'
	case errors.As(err, &ee):
		return false // ps lists no such process
	}
	// Signal 0 probes liveness without delivering anything. os.Process
	// keeps this file compiling on Windows, where laneFakes skips.
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

// regression: #9215
// TestLaneProbeZombie plants a zombie: a child of this test that is killed
// and never waited for. Under a PID 1 that does not reap, every orphaned fake
// server ends this way, and a probe that reads it as alive never confirms a
// teardown. Both probes, the Go one and the fakes' shell one, must report it
// dead, and must still report a running process alive.
func TestLaneProbeZombie(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only: a zombie is a POSIX process state")
	}
	shAlive := func(pid int) bool {
		err := exec.Command("/bin/sh", "-c", laneAliveSh+`alive "$1"`, "sh", strconv.Itoa(pid)).Run()
		var ee *exec.ExitError
		if err != nil && !errors.As(err, &ee) {
			t.Fatalf("shell probe: %v", err)
		}
		return err == nil
	}

	live := exec.Command("/bin/sleep", "300")
	if err := live.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = live.Process.Kill(); _ = live.Wait() })
	if !laneAlive(live.Process.Pid) || !shAlive(live.Process.Pid) {
		t.Fatalf("a running process %d reads as dead", live.Process.Pid)
	}

	z := exec.Command("/bin/sleep", "300")
	if err := z.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = z.Wait() }) // reap only once the test is done
	pid := z.Process.Pid
	if err := z.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for laneAlive(pid) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if laneAlive(pid) {
		t.Errorf("the Go probe reads zombie %d as alive", pid)
	}
	if shAlive(pid) {
		t.Errorf("the fakes' shell probe reads zombie %d as alive", pid)
	}
	// The pid is still unreaped, so what the probes judged was a zombie and
	// not a process already gone.
	if p, err := os.FindProcess(pid); err != nil || p.Signal(syscall.Signal(0)) != nil {
		t.Fatalf("pid %d was reaped before the probes ran; no zombie was planted", pid)
	}
}

// lanePlant creates a control file beside the fakes.
func lanePlant(t *testing.T, bin string, names ...string) {
	t.Helper()
	for _, n := range names {
		putFile(t, filepath.Join(bin, n), "")
	}
}

// laneEvents is the fakes' call log, one call per line.
func laneEvents(t *testing.T, bin string) []string {
	t.Helper()
	raw := getFile(t, filepath.Join(bin, "events"))
	return strings.Split(strings.TrimSpace(raw), "\n")
}

// laneCount is how many logged calls start with prefix.
func laneCount(events []string, prefix string) int {
	n := 0
	for _, e := range events {
		if strings.HasPrefix(e, prefix) {
			n++
		}
	}
	return n
}

// lanePlan is an admitted container-netns plan under --service-lane
// witness-job whose inherited environment also carries a DSN, so a tagged
// row that ends with the inherited value shows the lane lost.
func lanePlan(t *testing.T) shellPlan {
	t.Helper()
	stubIfaces(t, netnoneIfaces)
	plan := declaredRunPlan(t, resolveShellPlan())
	plan.serviceLane = serviceLaneWitnessJob
	plan.imageDigest = fixtureImage
	return plan
}

// laneRun runs a Verify table through runWitnessesSandboxed in sandbox mode.
func laneRun(t *testing.T, plan shellPlan, sandbox string, timeout time.Duration, rows ...[4]string) []witness {
	t.Helper()
	v := declaredTable(rows...)
	ws := runWitnessesSandboxed(plan, sandbox, t.TempDir(), withRowDeclared(briefVerifyRows(v), v), "assay-verifier-app[bot]", "", r51Tree, r51Date, timeout, false)
	if len(ws) != len(rows) {
		t.Fatalf("got %d witnesses, want %d", len(ws), len(rows))
	}
	return ws
}

// laneLeftovers fails the test when a fake server is alive or a server
// directory remains under the run's row scratch.
func laneLeftovers(t *testing.T, plan shellPlan, bin, when string) {
	t.Helper()
	if live := laneLivePids(t, bin); len(live) > 0 {
		t.Errorf("%s: server process(es) %v survived", when, live)
	}
	left, _ := filepath.Glob(filepath.Join(plan.rowScratch, "service-*"))
	if len(left) > 0 {
		t.Errorf("%s: server directory left behind: %v", when, left)
	}
}

// wantLaneRefused: the row did not run (its marker is absent) and is
// could-not-run with a could-not-check note naming why.
func wantLaneRefused(t *testing.T, w witness, marker, why string) {
	t.Helper()
	if w.State != stateCouldNotRun || !strings.Contains(w.Note, "could-not-check: ") || !strings.Contains(w.Note, why) {
		t.Errorf("want could-not-run naming %q, got %s %q", why, w.State, w.Note)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Errorf("the row ran although its lane was refused (%s)", why)
	}
}

// pgtestShape mirrors workflow/internal/pgtest.Parse, which this package
// cannot import: the only DSN shape the CI fixture accepts.
func pgtestShape(dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return err
	}
	if u.Scheme != "postgresql" && u.Scheme != "postgres" {
		return errors.New("scheme " + u.Scheme)
	}
	pw, ok := u.User.Password()
	if u.User == nil || u.User.Username() == "" || !ok || pw == "" {
		return errors.New("no user and password")
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return errors.New("host " + host + " is not a loopback literal")
	}
	if p, err := strconv.Atoi(port); err != nil || p == 0 {
		return errors.New("port " + port)
	}
	if u.Path != "/postgres" {
		return errors.New("database " + u.Path)
	}
	q := u.Query()
	if q.Get("sslmode") != "disable" {
		return errors.New("sslmode")
	}
	for k, vs := range q {
		switch k {
		case "sslmode":
		case "connect_timeout":
			if n, err := strconv.Atoi(vs[0]); err != nil || n < 1 || n > 10 {
				return errors.New("connect_timeout")
			}
		default:
			return errors.New("query " + k)
		}
	}
	if u.Fragment != "" {
		return errors.New("fragment")
	}
	return nil
}

// regression: #8271
// TestServiceLaneFlag: --service-lane is refused before any row runs without
// --sandbox=container-netns, without an admission receipt, or with another
// value; a row the lane ran carries `service-lane=witness-job` in its Result
// cell, and the same run without the flag leaves the tagged row
// could-not-check.
func TestServiceLaneFlag(t *testing.T) {
	fx := newContainerFixture(t)
	bin := laneFakes(t)
	t.Setenv("DESK_LOOP", "")
	before := getFile(t, fx.brief)
	refusals := []struct {
		args []string
		why  string
	}{
		{[]string{"--root", fx.home, "--brief", fx.brief, "--service-lane", serviceLaneWitnessJob}, "requires --sandbox=" + sandboxContainerNetns},
		{[]string{"--sandbox=unshare", "--root", fx.home, "--brief", fx.brief, "--service-lane", serviceLaneWitnessJob}, "requires --sandbox=" + sandboxContainerNetns},
		{fx.containerArgs("--container-image-digest", fixtureImage, "--witness", fx.witness, "--service-lane", serviceLaneWitnessJob), "--service-lane witness-job requires --admission-receipt"},
		{append(fx.runArgs(), "--service-lane", "host"), `unknown --service-lane "host"`},
		{append(fx.runArgs(), "--service-lane="), `unknown --service-lane ""`},
	}
	fx.writeBracketReceipt(t, validCheck)
	for _, c := range refusals {
		res, stderr := captureVerifyrun(t, c.args)
		if res.code != verifyrunExitUsageError || !strings.Contains(stderr, c.why) {
			t.Errorf("%q: exit %d stderr %q, want a usage refusal naming %q", c.args, res.code, stderr, c.why)
		}
		fx.assertNothingRan(t, before)
	}
	if getFile(t, filepath.Join(bin, "events")) != "" {
		t.Fatal("a refused --service-lane run called a server binary")
	}

	// A brief with a tagged row and an untagged one, run in the container.
	tick := "`"
	body := "# Fixture\n\n## Verify\n\n" + envHeader + "\n" + envSep + "\n" +
		"| 1 | check | " + laneDSNCell + " | " + tick + `test -n "$` + dsnName + `"` + tick + " | exit 0 |\n" +
		"| 2 | check |  | " + tick + "touch " + fx.marker + tick + " | exit 0 |\n\n## Evidence\n\n## Review\n\nnone\n"
	putFile(t, fx.brief, body)
	fx.writeBracketReceipt(t, validCheck)
	res, out := captureVerifyrunOut(t, append(fx.runArgs(), "--service-lane", serviceLaneWitnessJob))
	if res.code != verifyrunExitPass {
		t.Fatalf("the lane run: exit %d output %q", res.code, out)
	}
	got := getFile(t, fx.witness)
	var one, two string
	for _, l := range strings.Split(got, "\n") {
		switch {
		case strings.HasPrefix(l, "| 1 |"):
			one = l
		case strings.HasPrefix(l, "| 2 |"):
			two = l
		}
	}
	if want := "| pass exit=0 sandbox=" + sandboxContainerNetns + " service-lane=" + serviceLaneWitnessJob + " |"; !strings.Contains(one, want) {
		t.Errorf("the tagged row's witness %q does not carry %q", one, want)
	}
	// The witness note (the report line, as for brief 02's origin record)
	// carries the server version, the image digest, the teardown result and
	// the origin record.
	wantRow(t, out, "1", "pass",
		"service-lane: postgres (PostgreSQL) 15.99-fake; Container-Image "+fixtureImage+"; teardown confirmed",
		"origin: "+dsnName+"="+rowOriginGenerated)
	if two == "" || strings.Contains(two, "service-lane") {
		t.Errorf("the untagged row's witness carries the lane: %q", two)
	}

	// The same run without the flag: the tagged row is could-not-check and
	// no server binary is called.
	putFile(t, filepath.Join(bin, "events"), "")
	if err := os.Remove(fx.witness); err != nil {
		t.Fatal(err)
	}
	fx.writeBracketReceipt(t, validCheck)
	_, out = captureVerifyrunOut(t, fx.runArgs())
	wantRow(t, out, "1", "could-not-run", "could-not-check: ", "--service-lane "+serviceLaneWitnessJob)
	if e := getFile(t, filepath.Join(bin, "events")); e != "" {
		t.Fatalf("a run without --service-lane called a server binary:\n%s", e)
	}
}

// regression: #8271
// TestServiceLaneFailsClosed: every path the lane cannot complete is
// could-not-check before the row runs, never pass and never the row's own
// fail: missing binaries, no account or a root one, an unlistable or busy
// process table, a refused nested unshare, a failed initdb, a client
// authentication that admits a connection without a password, a failed
// start, a readiness timeout, a server off loopback, a failed or superuser
// fixture role, the plain host lane, and container-netns without the flag
// even when the nested unshare succeeds. Every server the lane started is
// gone afterwards.
func TestServiceLaneFailsClosed(t *testing.T) {
	cases := []struct {
		name  string
		plant func(t *testing.T, bin string, plan *shellPlan) string // returns the sandbox
		why   string
	}{
		{"no binaries", func(t *testing.T, bin string, _ *shellPlan) string {
			if err := os.Remove(filepath.Join(bin, "initdb")); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":/nonexistent")
			return sandboxContainerNetns
		}, "the server binaries are missing (initdb"},
		{"no account", func(t *testing.T, _ string, _ *shellPlan) string {
			serviceLaneAccountFn = func() (string, string, error) { return "", "", errors.New("unknown user postgres") }
			return sandboxContainerNetns
		}, "no `postgres` account"},
		{"root account", func(t *testing.T, _ string, _ *shellPlan) string {
			serviceLaneAccountFn = func() (string, string, error) { return "0", "0", nil }
			return sandboxContainerNetns
		}, "never runs as uid 0"},
		{"process table unreadable", func(t *testing.T, _ string, _ *shellPlan) string {
			serviceLaneProcsFn = func() ([]int, error) { return nil, errors.New("no /proc") }
			return sandboxContainerNetns
		}, "cannot list the server processes"},
		{"a server already up", func(t *testing.T, _ string, _ *shellPlan) string {
			serviceLaneProcsFn = func() ([]int, error) { return []int{4242}, nil }
			return sandboxContainerNetns
		}, "already running before this row's server started"},
		{"nested unshare refused", func(t *testing.T, bin string, _ *shellPlan) string {
			lanePlant(t, bin, "refuse-unshare")
			return sandboxContainerNetns
		}, "the nested user namespace for the server was refused"},
		{"initdb fails", func(t *testing.T, bin string, _ *shellPlan) string {
			lanePlant(t, bin, "fail-initdb")
			return sandboxContainerNetns
		}, "initdb failed"},
		{"passwordless client auth", func(t *testing.T, bin string, _ *shellPlan) string {
			lanePlant(t, bin, "hba-trust")
			return sandboxContainerNetns
		}, `admits a connection with "trust"`},
		{"start fails", func(t *testing.T, bin string, _ *shellPlan) string {
			lanePlant(t, bin, "fail-start")
			return sandboxContainerNetns
		}, "the server did not start"},
		{"never ready", func(t *testing.T, bin string, _ *shellPlan) string {
			lanePlant(t, bin, "never-ready")
			return sandboxContainerNetns
		}, "was not ready within"},
		{"off loopback", func(t *testing.T, bin string, _ *shellPlan) string {
			lanePlant(t, bin, "listen-any")
			return sandboxContainerNetns
		}, "not 127.0.0.1 alone"},
		{"fixture role fails", func(t *testing.T, bin string, _ *shellPlan) string {
			lanePlant(t, bin, "fail-psql")
			return sandboxContainerNetns
		}, "cannot create the fixture role"},
		{"plain host lane", func(t *testing.T, _ string, plan *shellPlan) string {
			plan.serviceLane = ""
			return ""
		}, "the disposable-PostgreSQL lane runs only in the witness Job"},
		{"host lane with the flag", func(t *testing.T, _ string, _ *shellPlan) string {
			return ""
		}, "loopback-only namespace was not approved"},
		{"container-netns without the flag", func(t *testing.T, _ string, plan *shellPlan) string {
			plan.serviceLane = ""
			return sandboxContainerNetns
		}, "the disposable-PostgreSQL lane runs only in the witness Job"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bin := laneFakes(t)
			plan := lanePlan(t)
			sandbox := c.plant(t, bin, &plan)
			marker := filepath.Join(t.TempDir(), "ran")
			ws := laneRun(t, plan, sandbox, time.Minute,
				[4]string{"1", laneDSNCell, "touch " + marker, "exit 0"})
			wantLaneRefused(t, ws[0], marker, c.why)
			laneLeftovers(t, plan, bin, c.name)
			switch c.name {
			case "plain host lane", "host lane with the flag", "container-netns without the flag":
				// Nothing was tried: a successful nested unshare never selects
				// the lane.
				if e := getFile(t, filepath.Join(bin, "events")); e != "" {
					t.Errorf("no lane was selected, yet a server binary ran:\n%s", e)
				}
			}
		})
	}
}

// regression: #8271
// TestServiceLaneInjectsTaggedOnly: a tagged row receives a generated DSN in
// the pgtest.Parse shape, replacing the inherited one, with origin
// `generated`; an untagged row in the same run receives none; a bare
// `service:disposable-postgres` row and a row of another service declaring
// the name get no server. Every server binary runs in the nested user
// namespace, and the fixture role is created with the D5 grants.
func TestServiceLaneInjectsTaggedOnly(t *testing.T) {
	bin := laneFakes(t)
	plan := lanePlan(t)
	seen := filepath.Join(t.TempDir(), "dsn")
	ws := laneRun(t, plan, sandboxContainerNetns, time.Minute,
		[4]string{"1", laneDSNCell, `printf '%s' "$` + dsnName + `" > ` + seen, "exit 0"},
		[4]string{"2", "", "printenv " + dsnName + "; test $? -eq 1", "exit 0"},
		[4]string{"3", "service:disposable-postgres", "printenv " + dsnName + "; test $? -eq 1", "exit 0"},
		[4]string{"4", dsnCell, `test "$` + dsnName + `" = "` + dsnValue + `"`, "exit 0"})
	for i, w := range ws {
		if w.State != statePass {
			t.Errorf("row %d: %s %q", i+1, w.State, w.Note)
		}
	}
	dsn := getFile(t, seen)
	if err := pgtestShape(dsn); err != nil || !strings.HasPrefix(dsn, "postgresql://"+serviceLaneRole+":") {
		t.Fatalf("the tagged row's DSN %q is not the generated pgtest shape: %v", dsn, err)
	}
	if ws[0].ServiceLane != serviceLaneWitnessJob || !strings.Contains(ws[0].Note, "origin: "+dsnName+"="+rowOriginGenerated) {
		t.Errorf("the tagged row: lane %q note %q", ws[0].ServiceLane, ws[0].Note)
	}
	for i, w := range ws[1:] {
		if w.ServiceLane != "" || strings.Contains(w.Note, "service-lane") {
			t.Errorf("row %d got the lane: %+v", i+2, w)
		}
	}
	if !strings.Contains(ws[3].Note, "origin: "+dsnName+"="+rowOriginInherited) {
		t.Errorf("row 4 (another service) did not keep its inherited value: %q", ws[3].Note)
	}
	events := laneEvents(t, bin)
	if n := laneCount(events, "initdb "); n != 1 {
		t.Errorf("%d servers were made for one tagged row:\n%s", n, strings.Join(events, "\n"))
	}
	for _, e := range events {
		for _, server := range []string{"initdb ", "pg_ctl ", "postgres "} {
			if strings.HasPrefix(e, server) && !strings.HasPrefix(e, server+"ns=1 ") {
				t.Errorf("%q ran outside the nested user namespace", e)
			}
		}
	}
	if n := laneCount(events, "unshare --user --map-user=999 --map-group=999 "); n != laneCount(events, "unshare ") || n == 0 {
		t.Errorf("an unshare call is not the one-uid user namespace:\n%s", strings.Join(events, "\n"))
	}
	sql := getFile(t, filepath.Join(bin, "sql"))
	if !strings.HasPrefix(sql, "CREATE ROLE "+serviceLaneRole+" LOGIN CREATEDB CREATEROLE NOSUPERUSER PASSWORD '") ||
		strings.Count(sql, "SUPERUSER") != 1 {
		t.Errorf("the fixture role is not exactly LOGIN CREATEDB CREATEROLE NOSUPERUSER: %q", sql)
	}
}

// regression: #8271
// TestServiceLaneTeardown: teardown stops the server and removes its
// directory after a passing, a failing and a timed-out row; a server that
// survives its stop, or a process table that cannot confirm it, makes the
// row could-not-check and withdraws a passing verdict.
func TestServiceLaneTeardown(t *testing.T) {
	for _, c := range []struct {
		name, command, state string
		timeout              time.Duration
	}{
		{"pass", "true", statePass, time.Minute},
		{"fail", "exit 3", stateFail, time.Minute},
		{"timeout", "/bin/sleep 30", "", 2 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			bin := laneFakes(t)
			plan := lanePlan(t)
			ws := laneRun(t, plan, sandboxContainerNetns, c.timeout, [4]string{"1", laneDSNCell, c.command, "exit 0"})
			if c.state != "" && ws[0].State != c.state {
				t.Errorf("want %s, got %s %q", c.state, ws[0].State, ws[0].Note)
			}
			if !strings.Contains(ws[0].Note, "teardown confirmed") {
				t.Errorf("the note does not record a confirmed teardown: %q", ws[0].Note)
			}
			events := laneEvents(t, bin)
			if laneCount(events, "pg_ctl ns=1 -D ") != 2 || laneCount(events, "stopped") != 1 {
				t.Errorf("no immediate stop:\n%s", strings.Join(events, "\n"))
			}
			if !strings.Contains(strings.Join(events, "\n"), " -m immediate ") {
				t.Errorf("the stop was not `immediate`:\n%s", strings.Join(events, "\n"))
			}
			laneLeftovers(t, plan, bin, c.name)
		})
	}

	t.Run("survivor", func(t *testing.T) {
		bin := laneFakes(t)
		plan := lanePlan(t)
		lanePlant(t, bin, "keep-alive")
		ws := laneRun(t, plan, sandboxContainerNetns, time.Minute, [4]string{"1", laneDSNCell, "true", "exit 0"})
		if ws[0].State != stateCouldNotRun || !strings.Contains(ws[0].Note, "could-not-check: teardown not confirmed") || !strings.Contains(ws[0].Note, "survived the row") {
			t.Errorf("a passing row whose server survived kept a verdict: %s %q", ws[0].State, ws[0].Note)
		}
		// The survivor is killed, but the verdict stays withdrawn.
		deadline := time.Now().Add(5 * time.Second)
		for len(laneLivePids(t, bin)) > 0 && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		laneLeftovers(t, plan, bin, "survivor")
	})

	t.Run("unconfirmable", func(t *testing.T) {
		bin := laneFakes(t)
		plan := lanePlan(t)
		calls := 0
		serviceLaneProcsFn = func() ([]int, error) {
			calls++
			if calls > 1 {
				return nil, errors.New("no /proc")
			}
			return laneLivePids(t, bin), nil
		}
		ws := laneRun(t, plan, sandboxContainerNetns, time.Minute, [4]string{"1", laneDSNCell, "true", "exit 0"})
		if ws[0].State != stateCouldNotRun || !strings.Contains(ws[0].Note, "cannot list the server processes to confirm none survived") {
			t.Errorf("a teardown that could not be confirmed kept a verdict: %s %q", ws[0].State, ws[0].Note)
		}
	})
}

// regression: #8271
// TestServiceLaneSerializes: the next row starts only after the last
// tagged row's teardown is confirmed, even when the stop is slow.
func TestServiceLaneSerializes(t *testing.T) {
	bin := laneFakes(t)
	plan := lanePlan(t)
	lanePlant(t, bin, "stop-delay")
	ev := filepath.Join(bin, "events")
	ws := laneRun(t, plan, sandboxContainerNetns, time.Minute,
		[4]string{"1", laneDSNCell, "echo row1 >> " + ev, "exit 0"},
		[4]string{"2", laneDSNCell, "echo row2 >> " + ev, "exit 0"},
		[4]string{"3", "", "echo row3 >> " + ev, "exit 0"})
	for i, w := range ws {
		if w.State != statePass {
			t.Errorf("row %d: %s %q", i+1, w.State, w.Note)
		}
	}
	var order []string
	for _, e := range laneEvents(t, bin) {
		switch {
		case strings.HasPrefix(e, "initdb "):
			order = append(order, "initdb")
		case e == "stopped", strings.HasPrefix(e, "row"):
			order = append(order, e)
		}
	}
	want := "initdb row1 stopped initdb row2 stopped row3"
	if got := strings.Join(order, " "); got != want {
		t.Fatalf("rows and servers interleaved: got %q, want %q", got, want)
	}
	laneLeftovers(t, plan, bin, "serialized run")
}

// regression: #8271
// TestServiceLaneRedactsCredentials: a row that echoes its DSN and both
// passwords leaves none of them in its output hash input, its witness or a
// lane failure's reason, and no password reaches a helper's argv.
func TestServiceLaneRedactsCredentials(t *testing.T) {
	bin := laneFakes(t)
	plan := lanePlan(t)
	echo := `echo "$` + dsnName + `"; x=${` + dsnName + `#postgresql://` + serviceLaneRole + `:}; echo "${x%%@*}"; /bin/cat ` + filepath.Join(bin, "bootstrap-pw") + `; echo`
	ws := laneRun(t, plan, sandboxContainerNetns, time.Minute,
		[4]string{"1", laneDSNCell, echo, "exit 0"},
		[4]string{"2", laneDSNCell, echo + "; exit 3", "exit 0"})
	want := hashOutput([]byte("[redacted " + dsnName + "]\n[redacted fixture role password]\n[redacted bootstrap password]\n"))
	if ws[0].State != statePass || ws[0].OutHash != want {
		t.Errorf("row 1: %s hash %s, want pass over the redacted output %s (%q)", ws[0].State, ws[0].OutHash, want, ws[0].Note)
	}
	if ws[1].State != stateFail || ws[1].OutHash != want {
		t.Errorf("row 2: %s hash %s, want fail over the redacted output %s", ws[1].State, ws[1].OutHash, want)
	}
	sql := getFile(t, filepath.Join(bin, "sql"))
	var rolePWs []string
	for _, l := range strings.Split(strings.TrimSpace(sql), "\n") {
		_, after, ok := strings.Cut(l, "PASSWORD '")
		pw, _, _ := strings.Cut(after, "'")
		if !ok || len(pw) < 32 {
			t.Fatalf("no generated fixture role password in %q", l)
		}
		rolePWs = append(rolePWs, pw)
	}
	if len(rolePWs) != 2 || rolePWs[0] == rolePWs[1] {
		t.Fatalf("want one fresh fixture password per row, got %d", len(rolePWs))
	}
	super := getFile(t, filepath.Join(bin, "bootstrap-pw"))
	events := getFile(t, filepath.Join(bin, "events"))
	for _, secret := range append(rolePWs, super) {
		for _, w := range ws {
			if strings.Contains(w.row(), secret) || strings.Contains(w.Note, secret) {
				t.Errorf("a password reached the witness: %q", w.row())
			}
		}
		if strings.Contains(events, secret) {
			t.Errorf("a password reached a helper's argv:\n%s", events)
		}
	}

	// A lane failure whose helper output carries the role password: the
	// reason is redacted too.
	putFile(t, filepath.Join(bin, "sql"), "")
	lanePlant(t, bin, "fail-psql")
	ws = laneRun(t, plan, sandboxContainerNetns, time.Minute, [4]string{"1", laneDSNCell, "true", "exit 0"})
	if !strings.Contains(ws[0].Note, "planted failure near: CREATE ROLE "+serviceLaneRole+" LOGIN CREATEDB CREATEROLE NOSUPERUSER PASSWORD '[redacted fixture role password]'") {
		t.Errorf("the failed role creation's reason is not redacted: %q", ws[0].Note)
	}
	laneLeftovers(t, plan, bin, "redaction")
}

// regression: #8271
// TestServiceLaneAfterHelper: the lane starts only once the run's
// loopback-only precheck (the helper's approval of the namespace) has
// passed; a refused precheck starts no server. The lane builds no network
// namespace argv of its own (TestNetnsWrapperOneChokePoint holds the class),
// and witness.sh passes --service-lane witness-job on its brief-run
// verifyrun command and nowhere else.
func TestServiceLaneAfterHelper(t *testing.T) {
	bin := laneFakes(t)
	plan := lanePlan(t)
	stubIfaces(t, bridgedIfaces)
	marker := filepath.Join(t.TempDir(), "ran")
	ws := laneRun(t, plan, sandboxContainerNetns, time.Minute, [4]string{"1", laneDSNCell, "touch " + marker, "exit 0"})
	if ws[0].State != stateCouldNotRun || !strings.Contains(ws[0].Note, "eth0") {
		t.Errorf("a refused namespace: %s %q", ws[0].State, ws[0].Note)
	}
	if e := getFile(t, filepath.Join(bin, "events")); e != "" {
		t.Fatalf("a server binary ran before the namespace was approved:\n%s", e)
	}
	// A run whose namespace no helper proved (any mode but container-netns)
	// starts no server, even when the plan carries the flag.
	for _, sandbox := range []string{"", sandboxUnshare} {
		ws = laneRun(t, plan, sandbox, time.Minute, [4]string{"1", laneDSNCell, "touch " + marker, "exit 0"})
		wantLaneRefused(t, ws[0], marker, "loopback-only namespace was not approved")
		if e := getFile(t, filepath.Join(bin, "events")); e != "" {
			t.Fatalf("a server binary ran in a %q run, whose namespace no helper approved:\n%s", sandbox, e)
		}
	}
	// The row plan itself refuses an unapproved namespace, whatever its caller.
	plan.laneApproved = false
	plan.rowService, plan.rowDeclared = rowEnvService+":"+rowEnvPostgresService, []string{dsnName}
	res := runVerifyCommandWith(t.TempDir(), "touch "+marker, time.Minute, nil, plan, "")
	if !res.couldNotRun || !strings.Contains(res.reason, "was not approved") {
		t.Errorf("an unapproved row plan: %+v", res)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a row ran under an unapproved lane")
	}

	// witness.sh, the Job's only caller, opts into the lane once, on its
	// brief-run verifyrun command. (The test reads ../images, so a mutation
	// sweep over this suite runs with -j 1, in place.)
	raw, err := os.ReadFile(filepath.Join("..", "images", "verify-runner", "witness.sh"))
	if err != nil {
		t.Fatal(err)
	}
	var uses []string
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.Contains(l, "--service-lane") && !strings.HasPrefix(strings.TrimSpace(l), "#") {
			uses = append(uses, l)
		}
	}
	if len(uses) != 1 || !strings.Contains(uses[0], "--service-lane "+serviceLaneWitnessJob) || !strings.Contains(uses[0], "--witness \"$WITNESS\"") {
		t.Fatalf("witness.sh must pass --service-lane %s once, on its brief-run verifyrun command; got %q", serviceLaneWitnessJob, uses)
	}
	src, err := os.ReadFile("verifyrun.go")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(src), "\nfunc (l *serviceLane) ns(")
	end := strings.Index(string(src)[start+1:], "\n}\n")
	if start < 0 || end < 0 {
		t.Fatal("no serviceLane.ns in verifyrun.go")
	}
	if ns := string(src)[start : start+1+end]; strings.Contains(ns, `"--net`) || !strings.Contains(ns, `"--user"`) {
		t.Fatalf("the lane's namespace argv is not a user namespace alone:\n%s", ns)
	}
}

// laneRealServer skips unless the real server binaries, a postgres
// account and a nested user namespace are all here (the witness Job image).
func laneRealServer(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the real lane needs Linux (the witness Job image)")
	}
	for _, name := range []string{"initdb", "pg_ctl", "postgres", "psql"} {
		if serviceLaneBin(name) == "" {
			t.Skipf("no %s here: run inside the witness Job image", name)
		}
	}
	uid, gid, err := serviceLaneAccountFn()
	if err != nil || !serviceLaneID(uid) {
		t.Skipf("no postgres account: %v", err)
	}
	if out, err := exec.Command("unshare", "--user", "--map-user="+uid, "--map-group="+gid, "true").CombinedOutput(); err != nil {
		t.Skipf("no nested user namespace here: %v %s", err, out)
	}
	if live, err := serviceLaneProcs(); err != nil || len(live) > 0 {
		t.Skipf("a postgres server is already running here (%v %v)", live, err)
	}
}

// laneDuringRow runs one tagged row that writes its DSN to a file and waits
// for a release file; during calls check with the DSN while the server is
// up, then releases the row.
func laneDuringRow(t *testing.T, during func(dsn, sock string)) witness {
	t.Helper()
	stubIfaces(t, netnoneIfaces)
	plan := declaredRunPlan(t, resolveShellPlan())
	plan.serviceLane, plan.imageDigest = serviceLaneWitnessJob, fixtureImage
	dir := t.TempDir()
	seen, release := filepath.Join(dir, "dsn"), filepath.Join(dir, "release")
	cmd := `printf '%s' "$` + dsnName + `" > ` + seen + `.tmp && mv ` + seen + `.tmp ` + seen + `; i=0; while [ ! -e ` + release + ` ] && [ $i -lt 600 ]; do sleep 0.1; i=$((i+1)); done; ` +
		serviceLaneBin("psql") + ` "$` + dsnName + `" -X -tA -c "SELECT current_user || ' ' || (SELECT rolsuper FROM pg_roles WHERE rolname = current_user) || ' ' || current_setting('listen_addresses')" | grep -qx '` + serviceLaneRole + ` false 127.0.0.1'`
	done := make(chan witness, 1)
	go func() {
		// A bare pipe in the command would end the table cell.
		v := declaredTable([4]string{"1", laneDSNCell, strings.ReplaceAll(cmd, "|", `\|`), "exit 0"})
		ws := runWitnessesSandboxed(plan, sandboxContainerNetns, t.TempDir(), withRowDeclared(briefVerifyRows(v), v), "assay-verifier-app[bot]", "", r51Tree, r51Date, 2*time.Minute, false)
		done <- ws[0]
	}()
	var dsn string
	deadline := time.Now().Add(90 * time.Second)
	for dsn == "" && time.Now().Before(deadline) {
		select {
		case w := <-done:
			t.Fatalf("the row ended before its server was checked: %s %q", w.State, w.Note)
		default:
		}
		dsn = getFile(t, seen)
		time.Sleep(100 * time.Millisecond)
	}
	if dsn == "" {
		t.Fatal("the row never received its DSN")
	}
	socks, _ := filepath.Glob(filepath.Join(plan.rowScratch, "service-*"))
	if len(socks) != 1 {
		t.Fatalf("want one server directory, got %v", socks)
	}
	during(dsn, socks[0])
	putFile(t, release, "")
	w := <-done
	if live, err := serviceLaneProcs(); err != nil || len(live) > 0 {
		t.Errorf("after teardown: server processes %v (%v)", live, err)
	}
	if _, err := os.Stat(socks[0]); err == nil {
		t.Errorf("after teardown the server directory %s remains", socks[0])
	}
	return w
}

// regression: #8271
// TestServiceLaneRealServer: in the witness Job image, a tagged row's DSN
// connects as the fixture role, which is not a superuser, to a server
// listening on 127.0.0.1 alone: its port is refused on every other address
// of the run's namespace while the row runs. After teardown no server
// process and no data directory remain.
func TestServiceLaneRealServer(t *testing.T) {
	laneRealServer(t)
	w := laneDuringRow(t, func(dsn, _ string) {
		u, err := url.Parse(dsn)
		if err != nil || pgtestShape(dsn) != nil {
			t.Fatalf("DSN shape: %v", err)
		}
		if c, err := net.DialTimeout("tcp", u.Host, 2*time.Second); err != nil {
			t.Errorf("the row's own DSN address is not reachable: %v", err)
		} else {
			_ = c.Close()
		}
		addrs, _ := net.InterfaceAddrs()
		for _, a := range addrs {
			ip, _, _ := net.ParseCIDR(a.String())
			if ip == nil || ip.IsLoopback() {
				continue
			}
			if c, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), u.Port()), 2*time.Second); err == nil {
				_ = c.Close()
				t.Errorf("the server's port answers on %s", ip)
			}
		}
	})
	if w.State != statePass || w.ServiceLane != serviceLaneWitnessJob || !strings.Contains(w.Note, "teardown confirmed") {
		t.Fatalf("the real lane row: %s %q", w.State, w.Note)
	}
}

// regression: #8271
// TestServiceLaneRequiresPassword: in the witness Job image, a connection
// as the fixture role or the bootstrap superuser with a wrong password, and
// one with no password, are refused over the Unix socket and over loopback;
// the row's own DSN still connects.
func TestServiceLaneRequiresPassword(t *testing.T) {
	laneRealServer(t)
	psql := serviceLaneBin("psql")
	w := laneDuringRow(t, func(dsn, sock string) {
		u, _ := url.Parse(dsn)
		try := func(host, user, pw string) error {
			cmd := exec.Command(psql, "-X", "-w", "-h", host, "-p", u.Port(), "-U", user, "-d", "postgres", "-c", "SELECT 1")
			cmd.Env = []string{"PATH=/usr/bin:/bin", "PGCONNECT_TIMEOUT=5"}
			if pw != "" {
				cmd.Env = append(cmd.Env, "PGPASSWORD="+pw)
			}
			return cmd.Run()
		}
		for _, host := range []string{sock, "127.0.0.1"} {
			for _, user := range []string{serviceLaneRole, serviceLaneSuper} {
				for _, pw := range []string{"wrong-password-0123456789", ""} {
					if try(host, user, pw) == nil {
						t.Errorf("%s connected over %s with password %q", user, host, pw)
					}
				}
			}
		}
		if out, err := exec.Command(psql, "-X", "-w", dsn, "-c", "SELECT 1").CombinedOutput(); err != nil {
			t.Errorf("the row's own DSN does not connect: %v %s", err, out)
		}
	})
	if w.State != statePass {
		t.Fatalf("the real lane row: %s %q", w.State, w.Note)
	}
}
