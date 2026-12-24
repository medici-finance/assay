package kit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateHotfix(t *testing.T) {
	built := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stamp := func(d time.Duration) string { return built.Add(d).Format(time.RFC3339) }
	anyone := func(string) error { return nil }
	entry := func(e *HotfixEntry) {}
	for name, c := range map[string]struct {
		edit  func(*HotfixEntry)
		mess  func(dir string) error
		owner OwnerCheck
		pin   string
		after time.Duration
		code  int
		want  string
	}{
		"good":            {edit: entry, want: ""},
		"no owner check":  {edit: entry, owner: OwnerCheck(nil), code: 6, want: HotfixNotRootOwned + ": no owner check supplied"},
		"another's":       {edit: entry, owner: func(string) error { return errors.New("theirs") }, code: 6, want: HotfixNotRootOwned + ": theirs"},
		"owner unread":    {edit: entry, owner: func(string) error { return ErrOwnerUnverified }, code: 6, want: HotfixOwnerUnverified},
		"changed":         {edit: func(e *HotfixEntry) { e.SHA256 = strings.Repeat("0", 64) }, code: 1, want: "manifest says 000"},
		"short source":    {edit: func(e *HotfixEntry) { e.SourceSHA = "abc" }, code: 1, want: `source_sha "abc" is not a 40-hex commit`},
		"no pin":          {edit: entry, pin: " ", code: 6, want: HotfixNoPin},
		"newer pin":       {edit: entry, pin: "desk-tools/v1.0.1", code: 1, want: HotfixOutlived},
		"no date":         {edit: func(e *HotfixEntry) { e.Expires = "soon" }, code: 1, want: "not RFC 3339"},
		"expired":         {edit: entry, after: 2 * time.Hour, code: 1, want: HotfixExpired},
		"long life":       {edit: func(e *HotfixEntry) { e.Expires = stamp(HotfixMaxTTL + time.Hour) }, code: 1, want: HotfixCeiling},
		"another rule":    {edit: func(e *HotfixEntry) { e.SourceRule = "any" }, code: 1, want: HotfixWrongRule},
		"unnamed":         {edit: func(e *HotfixEntry) { e.Tool = "other" }, code: 1, want: "has no manifest entry"},
		"no program":      {edit: entry, mess: func(d string) error { return os.Remove(HotfixBinaryPath(d, "deskx")) }, code: 1, want: "but no binary at"},
		"no manifest":     {edit: entry, mess: func(d string) error { return os.Remove(HotfixManifestPath(d)) }, code: 1, want: "present with no manifest"},
		"broken manifest": {edit: entry, mess: func(d string) error { return os.WriteFile(HotfixManifestPath(d), []byte("{"), 0o600) }, code: 1, want: HotfixTampered},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			bin := HotfixBinaryPath(dir, "deskx")
			if err := errors.Join(os.MkdirAll(filepath.Dir(bin), 0o755), os.WriteFile(bin, []byte("x"), 0o755)); err != nil {
				t.Fatal(err)
			}
			sum, _ := FileSHA256(bin)
			e := HotfixEntry{Tool: "deskx", SHA256: sum, SourceSHA: strings.Repeat("a", 40), BasePin: "desk-tools/v1.0.0",
				BuiltAt: stamp(0), Expires: stamp(time.Hour), SourceRule: HotfixSourceRule}
			c.edit(&e)
			if err := WriteHotfixManifest(dir, HotfixManifest{Entries: []HotfixEntry{e}}); err != nil {
				t.Fatal(err)
			}
			if c.mess != nil {
				if err := c.mess(dir); err != nil {
					t.Fatal(err)
				}
			}
			owner := c.owner
			if owner == nil && name != "no owner check" {
				owner = anyone
			}
			_, err := ValidateHotfix(dir, "deskx", or(c.pin, "desk-tools/v1.0.0"), built.Add(c.after), owner)
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) || HotfixCodeOf(err) != c.code {
				t.Errorf("%v (%d), want %q (%d)", err, HotfixCodeOf(err), c.want, c.code)
			}
			shim := ChooseHotfixShim(dir, "/pinned", "deskx", or(c.pin, "desk-tools/v1.0.0"), built.Add(c.after), owner)
			if shim.Hotfix != (c.want == "") || !shim.Hotfix && (shim.Bin != filepath.Join("/pinned", "deskx") || shim.Notice == "") {
				t.Errorf("%+v", shim)
			}
		})
	}
	if _, err := ValidateHotfix(filepath.Join(t.TempDir(), "none"), "deskx", "", built, nil); err != ErrNoHotfix {
		t.Errorf("no overlay: %v", err)
	}
	if !HotfixNeverTarget("cellctl") || !HotfixNeverTarget("deskboot") || HotfixNeverTarget("deskx") {
		t.Error("never targets")
	}
}

func TestHotfixIneligible(t *testing.T) {
	for path, want := range map[string]string{
		"migrations/v2/a.yaml":                    "migrations/",
		"tools/desk/internal/deskkit/pins.go":     "tools/desk/internal/deskkit/pins.go",
		"tools/desk/internal/deskkit/pinsx.go":    "",
		"rebuild/internal/cred/files.go":          "rebuild/internal/cred/",
		"rebuild/internal/kit/hotfixoverlay.go":   "rebuild/internal/kit/hotfixoverlay.go",
		"rebuild/internal/kit/text.go":            "",
		"tools/desk/internal/deskkit/migrations/": "",
	} {
		if got := HotfixIneligibleMatch(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	// Every entry of this tree must name something, so that moving a file does not take it out of the list.
	for _, e := range hotfixIneligible {
		if rest, ok := strings.CutPrefix(e, "rebuild/"); ok {
			if _, err := os.Stat(filepath.Join("..", "..", rest)); err != nil && !strings.Contains(rest, "board") && !strings.Contains(rest, "statusgen") {
				t.Error(err)
			}
		}
	}
}
