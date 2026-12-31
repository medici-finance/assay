package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
)

const (
	bundleTestRole = "worker-desk"
	// bundleTestError stands for what a failing plugin CLI may say.
	bundleTestError = "open /private/example/plugins.json: permission denied"
)

// realBundleCLI is the production lister, taken before init puts the fake in its place.
var realBundleCLI = bundlePluginCLI

// No test in this package asks the machine's own Claude for its plugins.
func init() {
	bundlePluginCLI = func(context.Context, string, string) pluginCLI {
		return pluginCLI{list: func() ([]byte, error) { return nil, errors.New(bundleTestError) }}
	}
}

func fakeBundleList(t *testing.T, list func() ([]byte, error)) {
	t.Helper()
	old := bundlePluginCLI
	t.Cleanup(func() { bundlePluginCLI = old })
	bundlePluginCLI = func(context.Context, string, string) pluginCLI { return pluginCLI{list: list} }
}

// bundleList is a plugin list with one project-scoped Assay record. The Go encoder writes the
// path, so a Windows separator stays valid JSON.
func bundleList(wt, version string) []byte {
	b, _ := json.Marshal([]map[string]string{{"id": "assay@assay", "version": version, "scope": "project", "projectPath": wt}})
	return b
}

func readBundleFile(t *testing.T, path string) (bundleRecord, string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	must(t, err)
	var r bundleRecord
	must(t, json.Unmarshal(raw, &r))
	return r, string(raw)
}

// regression: #9460
func TestLaunchRecordsBundle(t *testing.T) {
	// One real cadenced run over a child process that ends well.
	pass := func(t *testing.T, c *Cell, harness, wt string) cellcadence.Result {
		t.Helper()
		env := fixtureProcessEnv("CELL_SCRATCH_FIXTURE=1", "ASSAY_SOURCE_REVISION=fixture-revision", "DESK_LOOP="+bundleTestRole,
			"SCRATCH_EVIDENCE="+filepath.Join(t.TempDir(), "result"))
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return c.executeCadencePass(ctx, bundleTestRole, harness, []string{os.Args[0], "--fixture-prompt"}, env, wt)
	}
	cell := func(t *testing.T) (*Cell, string) {
		c := &Cell{Name: "fixture", Dir: t.TempDir(), Config: t.TempDir()}
		return c, bundleRecordPath(c.cadenceDir(bundleTestRole))
	}

	t.Run("each cadenced run writes it", func(t *testing.T) {
		c, path := cell(t)
		wt, version := t.TempDir(), ""
		fakeBundleList(t, func() ([]byte, error) { return bundleList(wt, version), nil })
		var last time.Time
		for _, version = range []string{"1.0.104", "1.0.105"} {
			if res := pass(t, c, "claude", wt); res.Err != nil || res.Outcome != "ok" {
				t.Fatalf("run: %+v", res)
			}
			r, raw := readBundleFile(t, path)
			if r.Schema != bundleSchema || r.Version != version || r.Cell != "fixture" || r.Role != bundleTestRole || r.Harness != "claude" || r.Reason != "" {
				t.Errorf("record after the %s run: %s", version, raw)
			}
			if !r.LaunchedAt.After(last) {
				t.Errorf("the run did not write its own record: %s", raw)
			}
			last = r.LaunchedAt
		}
		if res := pass(t, c, "codex", wt); res.ExitCode != 0 {
			t.Fatalf("codex run: %+v", res)
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("a codex run kept the record of an earlier process: %v", err)
		}
	})

	t.Run("a version it cannot read", func(t *testing.T) {
		managed := func(body string) func(*testing.T, string) {
			return func(t *testing.T, wt string) {
				must(t, os.MkdirAll(filepath.Join(wt, ".cursor"), 0o755))
				must(t, os.WriteFile(filepath.Join(wt, ".cursor", "assay-managed.json"), []byte(body), 0o644))
			}
		}
		for name, tc := range map[string]struct {
			harness string
			list    func(wt string) ([]byte, error)
			place   func(*testing.T, string)
			version string
			reason  string
		}{
			"list fails":        {harness: "claude", list: func(string) ([]byte, error) { return nil, errors.New(bundleTestError) }, reason: "plugin-cli-failed"},
			"list is not JSON":  {harness: "claude", list: func(string) ([]byte, error) { return []byte(bundleTestError), nil }, reason: "plugin-cli-failed"},
			"not listed":        {harness: "claude", list: func(string) ([]byte, error) { return bundleList("/elsewhere", "1.0.104"), nil }, reason: "plugin-not-listed"},
			"listed malformed":  {harness: "claude", list: func(wt string) ([]byte, error) { return bundleList(wt, "/private/example"), nil }, reason: "version-malformed"},
			"cursor placed":     {harness: "cursor", place: managed(`{"schema":1,"version":"1.0.104"}`), version: "1.0.104"},
			"cursor no file":    {harness: "cursor", reason: "managed-file-missing"},
			"cursor not JSON":   {harness: "cursor", place: managed("/private/example"), reason: "managed-file-unreadable"},
			"cursor no version": {harness: "cursor", place: managed(`{"schema":1}`), reason: "version-malformed"},
		} {
			t.Run(name, func(t *testing.T) {
				c, path := cell(t)
				wt := t.TempDir()
				if tc.list != nil {
					fakeBundleList(t, func() ([]byte, error) { return tc.list(wt) })
				}
				if tc.place != nil {
					tc.place(t, wt)
				}
				if res := pass(t, c, tc.harness, wt); res.Err != nil || res.Outcome != "ok" {
					t.Fatalf("the launch did not proceed: %+v", res)
				}
				r, raw := readBundleFile(t, path)
				if r.Version != tc.version || r.Reason != tc.reason || r.Harness != tc.harness {
					t.Errorf("record %s, want version %q reason %q", raw, tc.version, tc.reason)
				}
				if strings.Contains(raw, "/private/example") || strings.Contains(raw, "permission denied") {
					t.Errorf("the record carries error text: %s", raw)
				}
			})
		}
	})

	t.Run("a record it cannot write", func(t *testing.T) {
		c, path := cell(t)
		must(t, os.MkdirAll(filepath.Join(path, "in-the-way"), 0o700))
		if res := pass(t, c, "claude", t.TempDir()); res.Err != nil || res.Outcome != "ok" {
			t.Fatalf("the launch did not proceed: %+v", res)
		}
	})

	t.Run("a list that hangs", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("the stub is a Unix shell script")
		}
		bin := t.TempDir()
		must(t, os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nsleep 60\n"), 0o700))
		t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		began := time.Now()
		version, reason := claudeBundle(realBundleCLI(ctx, t.TempDir(), t.TempDir()), "")
		if version != "" || reason != "plugin-cli-failed" || time.Since(began) > 20*time.Second {
			t.Errorf("version %q reason %q after %s", version, reason, time.Since(began))
		}
	})

	// The compiled binary and a stub claude, which keeps the record it finds when it starts.
	for name, extra := range map[string][]string{"interactive": {"--cadence", "off"}, "foreground": {"--kind", "k8s"}} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("offline launch fixture uses Unix shell")
			}
			f := newPolicyFixture(t, "2.1.278")
			f.prepareLocalLaunch(t)
			path := bundleRecordPath((&Cell{Dir: f.cellDir}).cadenceDir(bundleTestRole))
			seen := filepath.Join(t.TempDir(), "seen.json")
			script := "#!/bin/sh\ncase \"$1 $2\" in\n--version*) echo '2.1.278 (stub)';;\n" +
				"'plugin list') printf '[{\"id\":\"assay@assay\",\"version\":\"1.0.104\",\"scope\":\"project\",\"projectPath\":\"%s\"}]' \"$PWD\";;\n" +
				"plugin*) ;;\n*) cp " + cockpitQuote(path) + " " + cockpitQuote(seen) + ";;\nesac\nexit 0\n"
			must(t, os.WriteFile(filepath.Join(f.binDir, "claude"), []byte(script), 0o700))
			r := f.run(t, []string{"CELLCTL_DESKWT=0"}, append([]string{"desk", "example", bundleTestRole}, extra...)...)
			if r.code != 0 {
				t.Fatalf("launch exit=%d stderr=%s", r.code, r.stderr)
			}
			if rec, raw := readBundleFile(t, seen); rec.Version != "1.0.104" || rec.Cell != "example" || rec.Role != bundleTestRole || rec.Harness != "claude" {
				t.Errorf("the harness started with the record %s", raw)
			}
		})
	}
}

// cellTree is every path under dir with its size and, for a file, its content.
func cellTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	must(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			tree[p] = d.Type().String()
			return err
		}
		b, err := os.ReadFile(p)
		tree[p] = string(b)
		return err
	}))
	return tree
}

// regression: #9460
func TestStatusReportsBundle(t *testing.T) {
	const cellName = "example"
	started := time.Now().UTC()
	record := func(version, reason string) *bundleRecord {
		return &bundleRecord{Schema: bundleSchema, Cell: cellName, Role: bundleTestRole, Harness: "claude", Version: version, Reason: reason, LaunchedAt: started.Add(time.Second)}
	}
	with := func(r *bundleRecord, change func(*bundleRecord)) *bundleRecord { change(r); return r }
	const betweenRuns, stopped, killed = "between runs", "stopped", "killed"
	for name, tc := range map[string]struct {
		kind   string // default house
		state  string // default running
		record *bundleRecord
		raw    string // the record file's bytes, in place of record
		pin    string // default v1.0.105
		want   string // the text after `[bundle] role=<r> `; empty means no line
	}{
		"behind the pin":       {record: record("1.0.104", ""), want: "stale launched=1.0.104 pin=v1.0.105 — relaunch: cellctl cycle example worker-desk"},
		"behind by the number": {record: record("1.0.99", ""), want: "stale launched=1.0.99 pin=v1.0.105 — relaunch: cellctl cycle example worker-desk"},
		"equal to the pin":     {record: record("1.0.105", ""), want: "current 1.0.105"},
		"ahead of the pin":     {record: record("1.0.106", ""), want: "ahead launched=1.0.106 pin=v1.0.105"},
		"a peer cell":          {kind: "peer", record: record("1.0.105", ""), want: "current 1.0.105"},
		"no record":            {want: "could-not-check: no-record"},
		"an earlier process's record": {record: with(record("1.0.105", ""), func(r *bundleRecord) { r.LaunchedAt = started.Add(-time.Minute) }),
			want: "could-not-check: no-record"},
		"another role":      {record: with(record("1.0.105", ""), func(r *bundleRecord) { r.Role = "review-desk" }), want: "could-not-check: record-other-role"},
		"another cell":      {record: with(record("1.0.105", ""), func(r *bundleRecord) { r.Cell = "other" }), want: "could-not-check: record-other-cell"},
		"another schema":    {record: with(record("1.0.105", ""), func(r *bundleRecord) { r.Schema = "bundle-launch-v2" }), want: "could-not-check: record-unreadable"},
		"not JSON":          {raw: bundleTestError, want: "could-not-check: record-unreadable"},
		"empty version":     {record: record("", "plugin-cli-failed"), want: "could-not-check: version-empty/plugin-cli-failed"},
		"reason not a code": {record: record("", bundleTestError), want: "could-not-check: record-unreadable"},
		"version not X.Y.Z": {record: record(bundleTestError, ""), want: "could-not-check: record-unreadable"},
		"unreadable pin":    {record: record("1.0.105", ""), pin: "main", want: "could-not-check: pin-unreadable"},
		"stopped":           {state: stopped, record: record("1.0.104", "")},
		// Its checkpoint still says running; no process holds the lease.
		"killed":               {state: killed, record: record("1.0.104", "")},
		"between cadence runs": {state: betweenRuns, record: record("1.0.104", "")},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCLIWorld(t, "")
			if tc.kind != "" {
				path := filepath.Join(w.cellDir, "cell.env")
				b, err := os.ReadFile(path)
				must(t, err)
				must(t, os.WriteFile(path, []byte(strings.Replace(string(b), "CELL_KIND=house", "CELL_KIND="+tc.kind, 1)), 0o644))
			}
			t.Setenv("CELLS_ROOT", w.cellsRoot)
			t.Setenv("HOME", w.cellDir)
			c := &Cell{Name: cellName, Dir: w.cellDir}
			if tc.pin == "" {
				tc.pin = "v1.0.105"
			}
			settings := filepath.Join(w.cellDir, "worktrees", bundleTestRole, ".claude", "settings.json")
			must(t, os.MkdirAll(filepath.Dir(settings), 0o755))
			must(t, os.WriteFile(settings, []byte(`{"extraKnownMarketplaces":{"assay":{"source":{"source":"github","repo":"example-org/example-repo","ref":"`+tc.pin+`"}}}}`), 0o644))

			dir := c.cadenceDir(bundleTestRole)
			lease, err := cellcadence.Acquire(dir)
			must(t, err)
			t.Cleanup(func() { _ = lease.Close() }) // a stopped role closed it already
			s := cellcadence.State{Schema: cellcadence.Schema, Cell: cellName, Role: bundleTestRole, PID: os.Getpid(), Interval: time.Hour, Budget: time.Minute,
				NextDue: started, Heartbeat: started, LastStart: started, Running: true, Sequence: 1, Outcome: "running"}
			if tc.state == stopped || tc.state == betweenRuns {
				s.Running, s.Outcome, s.LastFinish = false, "ok", started
			}
			if tc.state == stopped || tc.state == killed {
				must(t, lease.Close())
			}
			b, err := json.Marshal(s)
			must(t, err)
			must(t, os.WriteFile(filepath.Join(dir, "checkpoint.json"), b, 0o600))
			if tc.record != nil {
				b, err := json.Marshal(tc.record)
				must(t, err)
				tc.raw = string(b)
			}
			if tc.raw != "" {
				must(t, os.WriteFile(bundleRecordPath(dir), []byte(tc.raw), 0o600))
			}

			before := cellTree(t, w.cellDir)
			out := captureStdout(t, func() { cmdStatus(cellName) })
			after := cellTree(t, w.cellDir)
			if len(before) != len(after) {
				t.Errorf("status changed the cell dir: %d entries, then %d", len(before), len(after))
			}
			for p, body := range before {
				if after[p] != body {
					t.Errorf("status changed %s", p)
				}
			}
			if !strings.Contains(out, "[cadence] role="+bundleTestRole+" supervisor=") {
				t.Fatalf("the fixture's checkpoint was not read:\n%s", out)
			}
			if strings.Contains(out, "/private/example") || strings.Contains(out, "permission denied") {
				t.Errorf("status prints error text:\n%s", out)
			}
			var got []string
			for _, l := range strings.Split(out, "\n") {
				if strings.HasPrefix(l, "[bundle]") {
					got = append(got, l)
				}
			}
			want := ""
			if tc.want != "" {
				want = "[bundle] role=" + bundleTestRole + " " + tc.want
			}
			if strings.Join(got, "\n") != want {
				t.Errorf("bundle lines %q, want %q", got, want)
			}
		})
	}
}
