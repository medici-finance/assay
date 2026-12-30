//go:build darwin || linux

package cellcache

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// wideShort opens a cache with more entries in tree than limit, on a file
// system that reports less free space than a launch needs.
func wideShort(t *testing.T, tree string, limit int) *manager {
	t.Helper()
	p := fixture(t)
	if _, err := Prepare(p); err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 65; i++ {
		must(os.WriteFile(filepath.Join(p.Root, tree, fmt.Sprintf("wide-%03d", i)), []byte("x"), 0600))
	}
	p.Floor, p.Budget = 10<<30, 100<<30
	m, err := open(p, false)
	must(err)
	t.Cleanup(m.close)
	m.free = func(string) (uint64, error) { return 35687936000, nil }
	m.scanLimit = limit
	return m
}

// A pass that ends on the entry limit with too little free space says what
// failed, how much is missing and which command helps.
//
// regression: cache-partial-says-what-helps
func TestCachePartialSaysWhatHelps(t *testing.T) {
	r, err := finish(wideShort(t, "build", 0), wideShort(t, "build", 32).check(false))
	if err == nil || r.Outcome != "could-not-check" || r.Reclaimed != 0 {
		t.Fatalf("incomplete pass gained authority: %+v %v", r, err)
	}
	for _, want := range []string{
		"measure build: ", "more than 32 entries",
		"free space is 1893027840 bytes (1.9 GB) short: a launch needs 37580963840 bytes (37.6 GB)", "has 35687936000 bytes (35.7 GB)",
		"run ASSAY_MAINTENANCE_ENTRY_LIMIT=1048576 cellctl cache <cell> clean before retrying launch",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not say %q:\n%v", want, err)
		}
	}
	for _, no := range []string{"inspect failures", "free space or wait"} {
		if strings.Contains(err.Error(), no) {
			t.Errorf("the refusal still says %q:\n%v", no, err)
		}
	}
}

// With space to spare the space is not mentioned, and another failure than the
// entry limit asks for another clean, not for a larger limit.
//
// regression: cache-partial-says-what-helps
func TestCachePartialNamesOnlyWhatHelps(t *testing.T) {
	m := wideShort(t, "build", 0)
	if got := m.partialRemedy([]string{"measure build: " + deskkit.ErrScanDepth.Error()}); got != cleanFirst {
		t.Errorf("a larger limit offered for a tree that is too deep: %s", got)
	}
	if got := m.partialRemedy([]string{"measure build: foreign, linked or unsupported cache entry x: " + deskkit.ErrScanLimit.Error()}); got != cleanFirst {
		t.Errorf("the name of an entry was taken for the entry limit: %s", got)
	}
	m.free = func(string) (uint64, error) { return 1 << 40, nil }
	if err := os.Symlink("/", filepath.Join(m.p.Root, "build", "foreign")); err != nil {
		t.Fatal(err)
	}
	r := m.check(false)
	if len(r.Failures) == 0 || !strings.Contains(r.Reason, r.Failures[0]) || !strings.HasSuffix(r.Reason, "; "+cleanFirst) ||
		strings.Contains(r.Reason, "short") || strings.Contains(r.Reason, "ENTRY_LIMIT") {
		t.Fatalf("reason %q for failures %v", r.Reason, r.Failures)
	}
}

// At the largest limit the reason names the commands that empty the cache; they
// work as printed, and the next pass measures it in full.
//
// regression: cache-partial-says-what-helps
func TestCachePartialAtLargestLimit(t *testing.T) {
	for _, tree := range []string{"build", "mod"} {
		t.Run(tree, func(t *testing.T) {
			m := wideShort(t, tree, 0)
			sub := filepath.Join(m.p.Root, tree, "00")
			if err := os.Mkdir(sub, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sub, "entry-a"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			got := m.partialRemedy([]string{fmt.Sprintf("measure %s: %v: more than %d entries", tree, deskkit.ErrScanLimit, m.inventoryLimit())})
			_, command, ok := strings.Cut(got, "empty the cache with ")
			command, after, ok2 := strings.Cut(command, ", then ")
			if !ok || !ok2 || after != cleanFirst || !strings.Contains(got, "no live consumer") {
				t.Fatalf("no command to empty the cache: %s", got)
			}
			if out, err := exec.Command("/bin/sh", "-c", command).CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", command, err, out)
			}
			if _, err := os.Stat(filepath.Join(sub, "entry-a")); !os.IsNotExist(err) {
				t.Fatalf("%s left the entry: %v", command, err)
			}
			time.Sleep(AdmitMtimeSlack)
			m.free = func(string) (uint64, error) { return 1 << 40, nil }
			if r := m.check(false); r.Outcome != "checked-clean" {
				t.Fatalf("the pass after %s: %+v", command, r)
			}
		})
	}
}

// Every pass takes the largest entry budget by itself, and the operator's value
// still wins, a smaller one included.
//
// regression: cache-largest-entry-limit
func TestCacheEntryLimitDefault(t *testing.T) {
	for env, want := range map[string]int{"": 1048576, "32": 32, "524288": 524288} {
		t.Setenv("ASSAY_MAINTENANCE_ENTRY_LIMIT", env)
		if got, err := entryLimit(); err != nil || got != want {
			t.Errorf("limit %q: got %d (%v), want %d", env, got, err, want)
		}
	}
	t.Setenv("ASSAY_MAINTENANCE_ENTRY_LIMIT", "1048577")
	if _, err := entryLimit(); err == nil {
		t.Error("a limit over the largest was taken")
	}
}

// A launch that refuses on the record of an incomplete pass says what failed in it.
//
// regression: cache-partial-says-what-helps
func TestCacheRefusalNamesRecordedFailure(t *testing.T) {
	p := fixture(t)
	if _, err := Prepare(p); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p.ReportPath())
	if err != nil {
		t.Fatal(err)
	}
	var r Report
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	five := []string{"measure build: one", "two\nlines", "three", "four", "five"}
	for more, failures := range map[string][]string{"2": five, "7": append(five, five...)} { // a record keeps eight
		r.Outcome, r.Failures = "could-not-check", failures
		if raw, err = json.Marshal(r.bounded()); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.ReportPath(), raw, 0600); err != nil {
			t.Fatal(err)
		}
		_, err = Prepare(p)
		if want := "(measure build: one, two, lines, three, and " + more + " more); " + cleanFirst; err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q in %v", want, err)
		}
	}
}

func TestCacheSized(t *testing.T) {
	for n, want := range map[uint64]string{
		900: "900 bytes", 99_999_999: "99999999 bytes", 100_000_000: "100000000 bytes (0.1 GB)",
		1_893_027_840: "1893027840 bytes (1.9 GB)", 1_900_000_001: "1900000001 bytes (2.0 GB)", 100 << 30: "107374182400 bytes (107.4 GB)",
	} {
		if got := sized(n); got != want {
			t.Errorf("%d: got %q, want %q", n, got, want)
		}
	}
	for n, want := range map[uint64]string{7_806_668_800: "7806668800 bytes (7.8 GB)", 35_687_936_000: "35687936000 bytes (35.7 GB)"} {
		if got := about(n); got != want {
			t.Errorf("%d: got %q, want %q", n, got, want)
		}
	}
}

// hostileName is a legal file name with what a terminal acts on: a carriage
// return, an escape sequence, DEL, a C1 control and a bidi override.
const hostileName = "x\r\x1b[2K\x7f\u009b2K\u202egnp"

// checkGraphic fails when text has a character that a terminal acts on.
func checkGraphic(t *testing.T, text string) {
	t.Helper()
	for i, r := range text {
		if !strconv.IsGraphic(r) || r == utf8.RuneError {
			t.Errorf("%U at byte %d of %q", r, i, text)
		}
	}
}

// The name of an entry cannot act on the terminal through the refusal, neither
// the first one nor the one that repeats the record.
//
// regression: cache-refusal-raw-control-characters
func TestCacheRefusalQuotesEntryNames(t *testing.T) {
	const shown = `cache entry "x\r\x1b[2K\x7f\u009b2K\u202egnp"`
	p := fixture(t)
	if _, err := Prepare(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/", filepath.Join(p.Root, "build", hostileName)); err != nil {
		t.Skipf("this file system does not take the name: %v", err)
	}
	_, first := Check(p, false)
	_, again := Prepare(p)
	for name, err := range map[string]error{"first": first, "from the record": again} {
		if err == nil {
			t.Fatalf("%s: no refusal", name)
		}
		checkGraphic(t, err.Error())
		if !strings.Contains(err.Error(), shown) || !strings.Contains(err.Error(), cleanFirst) {
			t.Errorf("%s: want the quoted name %s and the command in %q", name, shown, err)
		}
	}
	checkGraphic(t, failureText(Report{Failures: []string{"measure build: x\x9b2K", "\xff\xfe"}})) // not UTF-8
}

// A cache directory that cannot be printed as it is comes quoted, not in a command.
//
// regression: cache-refusal-raw-control-characters
func TestCachePartialQuotesItsPath(t *testing.T) {
	m := wideShort(t, "build", 0)
	m.p.Root = "/cells/" + hostileName
	got := m.partialRemedy([]string{"measure build: " + deskkit.ErrScanLimit.Error()})
	checkGraphic(t, got)
	if !strings.Contains(got, `go clean -cache and GOCACHE set to the directory "/cells/x\r`) || !strings.HasSuffix(got, cleanFirst) {
		t.Errorf("got %s", got)
	}
}
