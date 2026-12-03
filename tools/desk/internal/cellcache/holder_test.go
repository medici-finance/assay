//go:build darwin || linux

package cellcache

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	if _, err := Wipe(p, false); err == nil {
		t.Fatalf("%s: wipe accepted", when)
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
	if _, v1, perr := parseRecord(b); err != nil || perr != nil || !v1 {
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
	for in, v1 := range map[string]bool{now + "\n": false, now + "\n" + recordMarker + "\n": true} {
		if _, got, err := parseRecord([]byte(in)); err != nil || got != v1 {
			t.Fatalf("%q: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "x", now + "\nholder-lock-v2\n", now + "\n" + recordMarker + "\nmore\n"} {
		if _, _, err := parseRecord([]byte(in)); err == nil {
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
