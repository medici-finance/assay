//go:build darwin || linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
	"golang.org/x/sys/unix"
)

// upCleanLines returns the `up cache clean:` lines in stderr; each is one
// Check that up ran.
func upCleanLines(stderr string) []string {
	var out []string
	for _, l := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(l, "up cache clean: ") {
			out = append(out, l)
		}
	}
	return out
}

// nearBudget records 900000 of the cell's 1048576 logical bytes in a clean
// pass: over three quarters of the budget, and young enough that no trim
// takes it, so a further clean cannot bring it under.
func nearBudget(t *testing.T, p cellcache.Policy) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Join(p.Root, "build"), 0700))
	must(t, os.WriteFile(filepath.Join(p.Root, "build", "near"), make([]byte, 900000), 0600))
	time.Sleep(cellcache.AdmitMtimeSlack)
	if _, err := cellcache.Check(p, false); err != nil {
		t.Fatal(err)
	}
}

// When bounded admission defers on the recorded size, `up` runs one clean,
// names the bytes before and after on its one line, and prepares again; a
// clean that clears the pressure admits.
//
// regression: #6117
func TestCacheUpCleansSizeDeferralOnce(t *testing.T) {
	c, p := admissionCell(t)
	nearBudget(t, p)
	// The cache grew past what the cell now allows: the next admission defers
	// on size, and a clean is under pressure with no consumer, so it removes
	// the compiler cache whole.
	c.Env.Put("CELL_GO_CACHE_BYTES", "800000")
	var err error
	stderr := captureStderrOf(t, func() { _, err = c.upPrepareLaunch() })
	if err != nil {
		t.Fatalf("up did not admit after its clean: %v\n%s", err, stderr)
	}
	lines := upCleanLines(stderr)
	if len(lines) != 1 {
		t.Fatalf("want exactly one clean line, got %d:\n%s", len(lines), stderr)
	}
	for _, want := range []string{"recorded size 900000 is within a quarter of budget 800000", "logical bytes before 900000, after 0", "outcome checked-clean"} {
		if !strings.Contains(lines[0], want) {
			t.Fatalf("clean line does not name %q: %s", want, lines[0])
		}
	}
	if strings.Contains(lines[0], "run cellctl cache") {
		t.Fatalf("clean line repeats the operator instruction: %s", lines[0])
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "near")); !os.IsNotExist(err) {
		t.Fatalf("clean left the over-budget entry: %v", err)
	}
}

// A measurement whose only defect is age is stale, not a deferral: `up`
// admits on it with no clean, and its storage-admission line says it is stale
// and how old it is. A policy that carries a freshness bound refuses it
// reclaimably instead (TestCacheStaleBoundRefuses).
//
// regression: #6117
// regression: #6723
func TestCacheUpAdmitsStaleNoClean(t *testing.T) {
	c, p := admissionCell(t)
	raw, err := os.ReadFile(p.ReportPath())
	must(t, err)
	var r cellcache.Report
	must(t, json.Unmarshal(raw, &r))
	r.After.At = time.Now().Add(-time.Hour)
	raw, err = json.Marshal(r)
	must(t, err)
	must(t, os.WriteFile(p.ReportPath(), raw, 0600))
	stderr := captureStderrOf(t, func() { _, err = c.upPrepareLaunch() })
	if err != nil {
		t.Fatalf("up refused a stale-only measurement: %v\n%s", err, stderr)
	}
	if lines := upCleanLines(stderr); len(lines) != 0 {
		t.Fatalf("up cleaned a stale-only measurement:\n%s", stderr)
	}
	if !strings.Contains(stderr, `"admission":"precheck-stale"`) || !strings.Contains(stderr, "recorded measurement is stale: 1h0m") {
		t.Fatalf("up did not report the stale age:\n%s", stderr)
	}
}

// Still over budget after the clean, `up` refuses as before, with the clean
// run exactly once. The bounded launch path desk windows take is unchanged:
// it refuses the same cache without walking it.
//
// regression: #6117
func TestCacheUpStillOverBudgetRefuses(t *testing.T) {
	c, p := admissionCell(t)
	nearBudget(t, p)
	before, err := os.ReadFile(p.ReportPath())
	must(t, err)
	if _, err := c.prepareLaunch(); err == nil {
		t.Fatal("bounded launch admitted a near-budget cache")
	}
	after, err := os.ReadFile(p.ReportPath())
	must(t, err)
	if string(before) != string(after) {
		t.Fatal("bounded launch preparation walked the cache")
	}
	stderr := captureStderrOf(t, func() { _, err = c.upPrepareLaunch() })
	var d *cellcache.Deferred
	if !errors.As(err, &d) {
		t.Fatalf("up admitted a cache still over its margin: %v\n%s", err, stderr)
	}
	lines := upCleanLines(stderr)
	if len(lines) != 1 {
		t.Fatalf("want exactly one clean, got %d:\n%s", len(lines), stderr)
	}
	// The clean has just run, so the refusal does not start with running it.
	if !strings.Contains(err.Error(), "the clean this launch just ran was not enough: wait until") || strings.Contains(err.Error(), "run cellctl cache") {
		t.Fatalf("the refusal asks for the clean that just ran: %v", err)
	}
	if !strings.Contains(lines[0], "logical bytes before 900000, after 900000") {
		t.Fatalf("clean line does not name the unchanged size: %s", lines[0])
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "near")); err != nil {
		t.Fatalf("clean removed data under the budget: %v", err)
	}
}

// A refusal no clean can clear is returned untouched: no Check runs, no
// report is written, and the operator instruction stands. A missing report is
// no longer one of these: it is re-measured like a stale one (#6593).
//
// regression: #6117
func TestCacheUpLeavesOtherRefusalsToTheOperator(t *testing.T) {
	for _, kind := range []string{"corrupt", "dirty-pass"} {
		t.Run(kind, func(t *testing.T) {
			c, p := admissionCell(t)
			switch kind {
			case "corrupt":
				must(t, os.WriteFile(p.ReportPath(), []byte("broken"), 0600))
			case "dirty-pass":
				raw, err := os.ReadFile(p.ReportPath())
				must(t, err)
				var r cellcache.Report
				must(t, json.Unmarshal(raw, &r))
				r.Outcome = "storage-deferred"
				raw, err = json.Marshal(r)
				must(t, err)
				must(t, os.WriteFile(p.ReportPath(), raw, 0600))
			}
			before, _ := os.ReadFile(p.ReportPath())
			var err error
			stderr := captureStderrOf(t, func() { _, err = c.upPrepareLaunch() })
			if err == nil || !strings.Contains(err.Error(), "run cellctl cache <cell> clean") {
				t.Fatalf("%s: want the operator refusal, got %v", kind, err)
			}
			if lines := upCleanLines(stderr); len(lines) != 0 {
				t.Fatalf("%s: up cleaned a cache it must leave to the operator: %v", kind, lines)
			}
			after, _ := os.ReadFile(p.ReportPath())
			if string(before) != string(after) {
				t.Fatalf("%s: up rewrote the recorded measurement", kind)
			}
		})
	}
}

// The real `cellctl up` binary takes the clean: a cell whose recorded size has
// outgrown its budget gets one clean and opens its window; a cell still over
// its margin after the clean opens none and exits as before.
//
// regression: #6117
func TestCacheUpBinaryCleansOnce(t *testing.T) {
	for _, tc := range []struct {
		name   string
		budget string
		admit  bool
		bytes  string
	}{
		{"cleared", "800000", true, "logical bytes before 900000, after 0"},
		{"still over", "1048576", false, "logical bytes before 900000, after 900000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newUpWorld(t, "worker-desk", 10*time.Millisecond)
			root := filepath.Join(w.root, "gocache")
			cache := "\nCELL_GO_CACHE=on\nCELL_GO_CACHE_ROOT=" + root + "\nCELL_GO_CACHE_MIN_FREE=0\nCELL_GO_CACHE_BYTES="
			w.writeHouseEnv(t, "ROLES=\"worker-desk\""+cache+"1048576\n")
			if r := w.run(t, nil, "cache", "example", "clean"); r.Code != 0 {
				t.Fatalf("first clean exit=%d stderr=%s", r.Code, r.Stderr)
			}
			must(t, os.MkdirAll(filepath.Join(root, "build"), 0700))
			must(t, os.WriteFile(filepath.Join(root, "build", "near"), make([]byte, 900000), 0600))
			time.Sleep(cellcache.AdmitMtimeSlack)
			if r := w.run(t, nil, "cache", "example", "clean"); r.Code != 0 {
				t.Fatalf("recording clean exit=%d stderr=%s", r.Code, r.Stderr)
			}
			w.writeHouseEnv(t, "ROLES=\"worker-desk\""+cache+tc.budget+"\n")
			r := w.up(t, "--role", "worker-desk")
			lines := upCleanLines(r.Stderr)
			if len(lines) != 1 || !strings.Contains(lines[0], tc.bytes) {
				t.Fatalf("want one clean line naming %q, got exit=%d stderr=%s", tc.bytes, r.Code, r.Stderr)
			}
			started := strings.Contains(strings.Join(w.timeline(t), "\n"), "start worker-desk")
			if tc.admit && (r.Code != 0 || !started) {
				t.Fatalf("up did not open its window after the clean: exit=%d started=%v stderr=%s", r.Code, started, r.Stderr)
			}
			if !tc.admit && (r.Code == 0 || started || !strings.Contains(r.Stderr, "no windows launched")) {
				t.Fatalf("up launched past a cache still over its margin: exit=%d started=%v stderr=%s", r.Code, started, r.Stderr)
			}
		})
	}
}

// Module data alone over the margin: up still runs its one clean, which
// reclaims nothing, then refuses saying a clean cannot clear it. The budget
// the refusal names admits.
//
// regression: #4180
func TestCacheUpModShortfall(t *testing.T) {
	c, p := admissionCell(t)
	must(t, os.MkdirAll(filepath.Join(p.Root, "mod"), 0700))
	must(t, os.WriteFile(filepath.Join(p.Root, "mod", "big"), make([]byte, 900000), 0600))
	time.Sleep(cellcache.AdmitMtimeSlack)
	_, err := cellcache.Check(p, false)
	must(t, err)
	stderr := captureStderrOf(t, func() { _, err = c.upPrepareLaunch() })
	if err == nil || !strings.Contains(err.Error(), "a clean alone cannot clear this") || !strings.Contains(err.Error(), "CELL_GO_CACHE_BYTES to at least 1200000") {
		t.Fatalf("want a refusal naming a remedy that can work, got %v", err)
	}
	if strings.Contains(err.Error(), "run cellctl cache <cell> clean") {
		t.Fatalf("refusal still prescribes a clean: %v", err)
	}
	lines := upCleanLines(stderr)
	if len(lines) != 1 || !strings.Contains(lines[0], "after 900000, reclaimed 0") || strings.Contains(lines[0], "cannot clear") {
		t.Fatalf("want one short clean line that reclaimed nothing:\n%s", stderr)
	}
	c.Env.Put("CELL_GO_CACHE_BYTES", "1200000")
	if _, err = c.upPrepareLaunch(); err != nil {
		t.Fatalf("the named budget did not admit: %v", err)
	}
}

// The case of a cell on a nearly full disk: less free space than a launch needs,
// and a cache wider than the entry limit, so the launch's own clean cannot
// finish. The refusal says what failed, how much is missing and what to type,
// with the cell's name in it; the next launch, which finds that pass recorded,
// names the failure too. Desk and scratch launches speak the same way.
//
// regression: cache-partial-says-what-helps
func TestCacheLaunchSaysWhatHelps(t *testing.T) {
	for name, launch := range map[string]func(*Cell) (bool, error){"up": (*Cell).upPrepareLaunch, "desk": (*Cell).launchPrepareLaunch} {
		t.Run(name, func(t *testing.T) {
			c, p := admissionCell(t)
			c.Name = "example"
			must(t, os.MkdirAll(filepath.Join(p.Root, "build"), 0700))
			for i := 0; i < 65; i++ {
				must(t, os.WriteFile(filepath.Join(p.Root, "build", fmt.Sprintf("wide-%03d", i)), []byte("x"), 0600))
			}
			if name == "desk" {
				must(t, os.Remove(p.ReportPath())) // a desk launch cleans only for a missing or stale measurement
			}
			// Free space above the floor and about 2 GB below what a launch needs.
			var st unix.Statfs_t
			must(t, unix.Statfs(p.Root, &st))
			free := st.Bavail * uint64(st.Bsize)
			c.Env.Put("CELL_GO_CACHE_MIN_FREE", strconv.FormatUint(free/2, 10))
			c.Env.Put("CELL_GO_CACHE_BYTES", strconv.FormatUint(4*(free-free/2+2_000_000_000), 10))
			t.Setenv("ASSAY_MAINTENANCE_ENTRY_LIMIT", "32")

			var err error
			stderr := captureStderrOf(t, func() { _, err = launch(c) })
			if err == nil || !strings.Contains(stderr, "logical bytes before unknown") {
				t.Fatalf("want a clean that could not finish and a refusal, got %v\n%s", err, stderr)
			}
			var d *cellcache.Deferred
			if !errors.As(err, &d) {
				t.Fatalf("the refusal lost its type: %T", err)
			}
			for _, want := range []string{"more than 32 entries", "run ASSAY_MAINTENANCE_ENTRY_LIMIT=1048576 cellctl cache example clean before retrying launch"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal does not say %q:\n%v", want, err)
				}
			}
			if !regexp.MustCompile(`free space is \d+ bytes \(\d+\.\d GB\) short`).MatchString(err.Error()) {
				t.Errorf("the refusal does not say how much is missing:\n%v", err)
			}
			if strings.Contains(err.Error(), "<cell>") {
				t.Errorf("the refusal leaves the cell's name to the reader:\n%v", err)
			}
			if _, err = launch(c); err == nil || !strings.Contains(err.Error(), "more than 32 entries") || !strings.Contains(err.Error(), "run cellctl cache example clean") {
				t.Errorf("the next launch does not say what failed: %v", err)
			}
		})
	}
}

// The name of a cache entry, which a confined role can choose, cannot act on the
// terminal of the operator who starts the cell.
//
// regression: cache-refusal-raw-control-characters
func TestCacheLaunchQuotesEntryNames(t *testing.T) {
	c, p := admissionCell(t)
	c.Name = "example"
	must(t, os.MkdirAll(filepath.Join(p.Root, "build"), 0700))
	if err := os.Symlink("/", filepath.Join(p.Root, "build", "x\r\x1b[2K\x7f\u009b2K\u202egnp")); err != nil {
		t.Skipf("this file system does not take the name: %v", err)
	}
	for _, launch := range []string{"first", "next"} {
		var err error
		stderr := captureStderrOf(t, func() { _, err = c.upPrepareLaunch() })
		if err == nil || !strings.Contains(err.Error(), `x\r\x1b[2K\x7f\u009b2K\u202egnp`) || !strings.Contains(err.Error(), "run cellctl cache example clean") {
			t.Fatalf("%s launch: want the quoted name and the command, got %q", launch, err)
		}
		for _, r := range err.Error() + strings.ReplaceAll(stderr, "\n", "") {
			if !strconv.IsGraphic(r) {
				t.Errorf("%s launch: %U reaches the terminal: %q\n%q", launch, r, err, stderr)
				break
			}
		}
	}
}

// The report that `cellctl cache` prints names what lies under tmp/, too. It is JSON as before, and
// nothing in it acts on the terminal.
//
// regression: cache-refusal-raw-control-characters
func TestCacheReportEscapesEntryNames(t *testing.T) {
	const hostile = "go-build\r\x1b[2K\x7f\u009b2K\u202egnp"
	w := newCLIWorld(t, "CELL_GO_CACHE=on\n"+cacheSpacePin+"\n")
	if r := w.run(t, nil, "cache", "example", "clean"); r.Code != 0 {
		t.Fatalf("clean: %d\n%s%s", r.Code, r.Stdout, r.Stderr)
	}
	dir := filepath.Join(w.cellDir, "go-cache", "tmp", hostile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Skipf("this file system does not take the name: %v", err)
	}
	must(t, os.Symlink("x", filepath.Join(dir, "link")))
	old := time.Now().Add(-72 * time.Hour)
	must(t, os.Chtimes(dir, old, old))
	r := w.run(t, nil, "cache", "example", "status")
	for _, c := range strings.TrimSuffix(r.Stdout, "\n") {
		if !strconv.IsGraphic(c) {
			t.Fatalf("%U reaches the terminal: %q", c, r.Stdout)
		}
	}
	var rep cellcache.Report
	if err := json.Unmarshal([]byte(r.Stdout), &rep); err != nil || rep.Tmp == nil || !strings.Contains(rep.Tmp.Reason, hostile) {
		t.Fatalf("the report lost the name (%v):\n%s%s", err, r.Stdout, r.Stderr)
	}
}
