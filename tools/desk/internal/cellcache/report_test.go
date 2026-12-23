//go:build darwin || linux

package cellcache

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestCacheReportHeld: a sweep that holds 500 work directories records a report
// every reader of report.json still accepts, with the total held count and
// bytes beside a few examples.
//
// regression: #9577
func TestCacheReportHeld(t *testing.T) {
	p := fixture(t)
	l, err := Acquire(p.Env())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Finish(true); err != nil {
			t.Error(err)
		}
	})
	now := time.Now()
	enrolled := now.Add(-3 * p.BuildAge())
	record := filepath.Join(p.Root, l.record)
	if err := os.WriteFile(record, []byte(enrolled.UTC().Format(time.RFC3339Nano)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(record, enrolled, enrolled); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-2 * p.BuildAge())
	for i := range 500 {
		workDir(t, p, fmt.Sprintf("go-build%03d", i), old)
	}
	// The lock-free pre-check below needs build/ and mod/ unchanged since the
	// measurement.
	for _, name := range []string{"build", "mod"} {
		if err := os.Chtimes(filepath.Join(p.Root, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Check(p, false)
	if err != nil {
		t.Fatal(err)
	}
	// The caller's own report stays whole; only the recorded one is cut.
	if r.Tmp == nil || len(r.Tmp.Held) != 500 {
		t.Fatalf("the sweep did not hold the 500 directories: %s", r.Tmp.Reason)
	}

	// The four reads of report.json, each with its own size limit.
	if _, err := RecordedReport(p); err != nil {
		t.Errorf("RecordedReport: %v", err)
	}
	if _, err := LoadMarkedPolicy(p.Root); err != nil {
		t.Errorf("LoadMarkedPolicy: %v", err)
	}
	if _, err := CheckRecorded(p.Root, true); err != nil {
		t.Errorf("CheckRecorded: %v", err)
	}
	plenty := func(string) (uint64, error) { return 1 << 62, nil }
	if _, why := cheapClean(p, false, admitEnv{free: plenty, now: time.Now}, AdmitMaxAge); why != "" {
		t.Errorf("the lock-free pre-check did not admit: %s", why)
	}

	b, err := os.ReadFile(p.ReportPath())
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Tmp struct {
			Held      []string `json:"held"`
			HeldCount int      `json:"held_count"`
			HeldBytes int64    `json:"held_bytes"`
		} `json:"tmp_sweep"`
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Tmp.HeldCount != 500 || rec.Tmp.HeldBytes != 500*int64(len("binary")) {
		t.Errorf("recorded totals: count=%d bytes=%d, want 500 and %d", rec.Tmp.HeldCount, rec.Tmp.HeldBytes, 500*len("binary"))
	}
	if len(rec.Tmp.Held) != 8 || !strings.Contains(rec.Tmp.Held[0], l.record) {
		t.Errorf("recorded examples: %d, want 8 naming the holding record", len(rec.Tmp.Held))
	}
}

// flood fills every list, map and string reachable from v far past the report
// readers' limit. It walks by reflection, so a field added to Report later is
// filled without this test being told about it. Policy is the operator's
// configuration, not something a pass accumulates, and is left alone.
func flood(v reflect.Value) {
	const items = 2000
	switch v.Kind() {
	case reflect.String:
		v.SetString(strings.Repeat("x", 1024))
	case reflect.Slice:
		s := reflect.MakeSlice(v.Type(), items, items)
		for i := range items {
			flood(s.Index(i))
		}
		v.Set(s)
	case reflect.Map:
		m := reflect.MakeMapWithSize(v.Type(), items)
		for i := range items {
			k := reflect.New(v.Type().Key()).Elem()
			k.SetString(fmt.Sprintf("key-%d", i))
			val := reflect.New(v.Type().Elem()).Elem()
			flood(val)
			m.SetMapIndex(k, val)
		}
		v.Set(m)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		flood(v.Elem())
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[Policy]() || v.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				flood(f)
			}
		}
	}
}

// TestCacheReportBounded is the guard on the class: whatever a pass piles into
// a report, the recorded file is one its readers accept.
//
// regression: #9577
func TestCacheReportBounded(t *testing.T) {
	p := fixture(t)
	var r Report
	flood(reflect.ValueOf(&r).Elem())
	r.Schema, r.Policy = schema, p
	m, err := open(p, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	if err := m.record(r); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordedReport(p); err != nil {
		t.Fatal(err)
	}
	if len(r.Failures) != 2000 || len(r.Tmp.Removed) != 2000 || len(r.Reason) != 1024 {
		t.Fatal("recording cut the caller's own report")
	}
	b, err := os.ReadFile(p.ReportPath())
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Reason  string         `json:"reason"`
		Omitted map[string]int `json:"omitted"`
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Reason) > 600 || !strings.HasSuffix(rec.Reason, " more bytes not recorded]") {
		t.Errorf("the recorded reason was not cut: %d bytes", len(rec.Reason))
	}
	for _, list := range []string{"skipped_active", "swept_stale", "failures", "tmp_sweep.removed", "tmp_sweep.held"} {
		if rec.Omitted[list] != 2000-8 {
			t.Errorf("omitted[%s] = %d, want %d", list, rec.Omitted[list], 2000-8)
		}
	}
}

// TestCacheReportOverLimit: a report the list bounds cannot bring under the
// readers' limit is refused by the writer, and the previous report stays.
//
// regression: #9577
func TestCacheReportOverLimit(t *testing.T) {
	p := fixture(t)
	r, err := Check(p, false)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(p.ReportPath())
	if err != nil {
		t.Fatal(err)
	}
	m, err := open(p, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	r.Policy.Domain = strings.Repeat("d", 1<<17)
	if err := m.record(r); err == nil {
		t.Error("a report over the readers' limit was written")
	}
	after, err := os.ReadFile(p.ReportPath())
	if err != nil || !bytes.Equal(before, after) {
		t.Errorf("the previous report did not survive: %d bytes, then %d (%v)", len(before), len(after), err)
	}
}
