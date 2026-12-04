//go:build darwin || linux

package cellcache

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func recordCount(t *testing.T, p Policy) int {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(p.Root, "active-*"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, name := range m {
		if !holderSidecar(filepath.Base(name)) {
			n++
		}
	}
	return n
}

// livePinned asserts that clean, wipe and the whole-root reclaim all leave the
// record and the module cache under it in place.
func livePinned(t *testing.T, p Policy, when string) {
	t.Helper()
	if r, err := Check(p, false); err != nil || len(r.SkippedActive) != 1 || len(r.SweptStale) != 0 {
		t.Fatalf("%s: clean swept a live record: %+v %v", when, r, err)
	}
	// A wipe keeps a live record's data; with no pressure left it records
	// clean, so the pin is the kept record, not an error (#8132).
	if r, err := Wipe(p, false); err != nil || len(r.SkippedActive) != 1 || len(r.SweptStale) != 0 {
		t.Fatalf("%s: wipe did not keep the live record: %+v %v", when, r, err)
	}
	if ok, err := Reap(p); ok || err == nil {
		t.Fatalf("%s: reap accepted", when)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "mod/module/file")); err != nil || recordCount(t, p) != 1 {
		t.Fatalf("%s: live cache touched: %v", when, err)
	}
}

// regression: #8133
func TestCacheHolderLockSweep(t *testing.T) {
	p := fixture(t)
	if _, err := Check(p, false); err != nil {
		t.Fatal(err)
	}
	material(t, p, "mod/module/file", 64)
	// Acquire admits only fresh accounting past the timestamp safety margin.
	time.Sleep(AdmitMtimeSlack)
	if _, err := Check(p, false); err != nil {
		t.Fatal(err)
	}
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Inherit()) != 1 {
		t.Fatal("lease offers no holder lock to inherit")
	}
	b, err := os.ReadFile(filepath.Join(p.Root, l.record))
	if r, perr := parseRecord(b); err != nil || perr != nil || !r.marked {
		t.Fatalf("record without the holder marker: %q %v %v", b, err, perr)
	}
	livePinned(t, p, "holder open")
	// A dry pass reports nothing stale while the holder is open, and a dry
	// pass after it closes reports the record without removing it.
	if err = l.holder.Close(); err != nil {
		t.Fatal(err)
	}
	l.holder = nil
	if r, err := Check(p, true); err != nil || len(r.SweptStale) != 1 || recordCount(t, p) != 1 {
		t.Fatalf("dry pass: %+v %v", r, err)
	}
	r, err := Check(p, false)
	if err != nil || len(r.SweptStale) != 1 || len(r.SkippedActive) != 0 || recordCount(t, p) != 0 {
		t.Fatalf("released record not swept: %+v %v", r, err)
	}
}

// regression: #8133
func TestCacheGroupKeepsRecord(t *testing.T) {
	p := fixture(t)
	if _, err := Check(p, false); err != nil {
		t.Fatal(err)
	}
	material(t, p, "mod/module/file", 64)
	time.Sleep(AdmitMtimeSlack)
	if _, err := Check(p, false); err != nil {
		t.Fatal(err)
	}
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	// A process group the lock never reached: a leader that is not started
	// through the lease, as a fd-closing descendant would be.
	cmd := exec.Command("/bin/sleep", "300")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	if err = l.Starting(); err != nil {
		t.Fatal(err)
	}
	// The supervisor lets go of the lock (as a crash would): only the record
	// says whether a child may be running.
	drop := func() {
		if err = l.holder.Close(); err != nil {
			t.Fatal(err)
		}
		l.holder = nil
	}
	f, err := os.OpenFile(filepath.Join(p.Root, l.record), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	size := l.size
	drop()
	livePinned(t, p, "starting, no group")
	if _, err = f.WriteAt([]byte(recordGroup+strconv.Itoa(cmd.Process.Pid)+"\n"), size); err != nil {
		t.Fatal(err)
	}
	livePinned(t, p, "group alive, lock free")
	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()
	// The group is empty and the lock free: the record is stale.
	if r, err := Check(p, false); err != nil || len(r.SweptStale) != 1 || recordCount(t, p) != 0 {
		t.Fatalf("emptied group's record not swept: %+v %v", r, err)
	}
}

// regression: #8133
func TestCacheLegacyRecordPinned(t *testing.T) {
	p := fixture(t)
	if _, err := Check(p, false); err != nil {
		t.Fatal(err)
	}
	material(t, p, "mod/module/file", 64)
	// A record written before the holder lock: a bare timestamp, years old,
	// with no lock held by anyone. Nothing proves its consumer gone.
	old := time.Now().Add(-1000*24*time.Hour).UTC().Format(time.RFC3339Nano) + "\n"
	if err := os.WriteFile(filepath.Join(p.Root, "active-"+strings.Repeat("0", 31)+"1"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	livePinned(t, p, "legacy record")
	if err := Recover(p, true); err != nil || recordCount(t, p) != 0 {
		t.Fatal("recover --confirm-stopped did not clear the legacy record", err)
	}
}

// regression: #8133
func TestCacheUncertainKeepsHolder(t *testing.T) {
	p := fixture(t)
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	if err = l.Finish(false); err != nil {
		t.Fatal(err)
	}
	if l.Inherit() != nil {
		t.Fatal("finished lease still offers its holder")
	}
	retained.Lock()
	n := len(retained.files)
	retained.Unlock()
	if n == 0 {
		t.Fatal("uncertain finish let go of the holder lock")
	}
	if r, err := Check(p, false); err != nil || len(r.SkippedActive) != 1 {
		t.Fatalf("uncertain record swept while its supervisor lives: %+v %v", r, err)
	}
	if err = Recover(p, true); err != nil {
		t.Fatal(err)
	}
}

// regression: #8133
func TestCacheHolderSidecarName(t *testing.T) {
	rec := "active-" + strings.Repeat("a1", 16)
	for name, want := range map[string]bool{
		rec + ".holder": true, rec + ".holder.4242.tmp": true,
		rec: false, rec + ".holderx": false, rec + ".holder.42x.tmp": false,
		rec + ".holder..tmp": false, rec + ".holder.42": false, rec + ".holder.42.tmp.x": false,
		"active-" + strings.Repeat("A1", 16) + ".holder": false, "active-1.holder": false,
		"lock.holder": false,
	} {
		if got := holderSidecar(name); got != want {
			t.Errorf("holderSidecar(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestCacheParseRecord(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	m := now + "\n" + recordMarker + "\n"
	for in, want := range map[string]record{
		now + "\n":                   {},
		m:                            {marked: true},
		m + "starting\n":             {marked: true, starting: true},
		m + "starting\ngroup 4242\n": {marked: true, starting: true, group: 4242},
	} {
		got, err := parseRecord([]byte(in))
		got.at = time.Time{}
		if err != nil || got != want {
			t.Fatalf("%q: %+v %v", in, got, err)
		}
	}
	for _, in := range []string{
		"", "x", now + "\nholder-lock-v2\n", m + "more\n", m + "starting", m + "starting\ngroup 4242",
		m + "starting\ngroup 42x\n", m + "starting\ngroup 042\n", m + "starting\ngroup 1\n",
		m + "starting\ngroup -5\n", m + "group 4242\n", m + "starting\ngroup 4242\nx\n",
	} {
		if _, err := parseRecord([]byte(in)); err == nil {
			t.Fatalf("%q parsed", in)
		}
	}
}

// recordReaders returns "<func>" for every call to the manager's raw record
// listing, active(), in one source file.
func recordReaders(f *ast.File) []string {
	var out []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 0 {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "active" {
					out = append(out, fn.Name.Name)
				}
			}
			return true
		})
	}
	return out
}

// recordReaderAllow is every function allowed to read the raw record list:
// liveRecords (the holder-lock probe every deletion decision goes through),
// Recover (the operator's explicit confirmation that consumers stopped), and
// tmpCut (which only lowers the sweep's cut, never deletes a record).
var recordReaderAllow = map[string]bool{"liveRecords": true, "Recover": true, "tmpCut": true}

func unprobedReaders(t *testing.T, name string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	for _, fn := range recordReaders(f) {
		if !recordReaderAllow[fn] {
			bad = append(bad, name+": "+fn)
		}
	}
	return bad
}

// Class guard. Defect class: a sweep or deletion path that decides whether a
// consumer record is live without the holder-lock probe (by its presence,
// age, or any other reading of the raw list), so a crashed consumer's record
// either pins the cache forever or a live tree's record is misjudged.
//
// regression: #8133
func TestCacheRecordReadGuard(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var bad, seen []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		bad = append(bad, unprobedReaders(t, name, nil)...)
		f, _ := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		seen = append(seen, recordReaders(f)...)
	}
	if len(bad) > 0 {
		t.Fatalf("raw consumer-record reads outside the holder-lock probe: %v", bad)
	}
	sort.Strings(seen)
	if strings.Join(seen, ",") != "Recover,liveRecords,tmpCut" {
		t.Fatalf("guard saw %v: the scan no longer reaches every reader", seen)
	}
}

func TestCacheRecordGuardPlant(t *testing.T) {
	plant := "package cellcache\nfunc (m *manager) sweepAll() { names, _ := m.active(); _ = names }\n"
	if bad := unprobedReaders(t, "plant.go", plant); len(bad) != 1 {
		t.Fatalf("planted second unprobed reader not caught: %v", bad)
	}
}
