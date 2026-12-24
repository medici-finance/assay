package preflight

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func has(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNothingReadIsNotGreen(t *testing.T) {
	if (Report{}).Green() || (Report{}).Err() == nil {
		t.Error("an empty report is green")
	}
	r := Request{Role: "  "}.Run()
	if r.Green() || len(r.Checks) != 1 || r.Checks[0].State != Unknown {
		t.Errorf("%+v", r)
	}
	has(t, r.Summary(), "token-mint-cold=could-not-check: no role given → fix: call preflight with the desk role")

	var a Admission
	if a.Ready() || !kit.IsUnverifiable(a.Err()) {
		t.Error("an empty admission is ready")
	}
	has(t, a.Reason(), "environment could-not-check: no prerequisite was read")
	if c := a.Check(); c.State != Unknown || c.Detail != "no prerequisite was read" || c.Remediation != "admit the run with a WorldSpec naming its root" {
		t.Errorf("%+v", c)
	}
}

func TestMintWithoutATokenFile(t *testing.T) {
	for gitlab, want := range map[bool]string{false: "the mint reported success but named no token file",
		true: "the GitLab custody check reported success but named no token file"} {
		e := envelope{role: "worker", gitlab: gitlab}
		if c := e.minted(" ", nil); c.State != Unknown || c.Detail != want || e.tokenPath != "" {
			t.Errorf("%+v", c)
		}
		if c := e.minted("", errors.New("could not read x")); c.State != map[bool]State{false: Failed, true: Unknown}[gitlab] {
			t.Errorf("%+v", c)
		}
		if c := e.minted("/t", nil); c.State != Clean || e.tokenPath != "/t" {
			t.Errorf("%+v", c)
		}
	}
}

func TestRecheckLandingNeedsMain(t *testing.T) {
	_, err := World{}.RecheckLanding(nil)
	if !kit.IsRefused(err) {
		t.Error(err)
	}
	has(t, err.Error(), "a landing recheck needs a reader for the desk-tools pin on main")
	if err := (World{}).Recheck(); !kit.IsUnverifiable(err) {
		t.Error(err)
	}
}

func TestToolUpgrade(t *testing.T) {
	main := func(tag string, err error) MainPin { return func() (string, string, error) { return tag, "main", err } }
	for _, c := range []struct {
		main     MainPin
		from, to string
		want     string
	}{
		{main("desk-tools/v1.0.1", nil), "v1.0.0", "v1.0.1", ""},
		{main("v1.0.2", nil), "v1.0.0", "v1.0.1", "is not the v1.0.2 pinned at main"},
		{main("v1.0.1", nil), "v1.0.1", "v1.0.0", "is not newer than"},
		{main("v1.0.1", nil), "v1.0.0", "dev", "desk-tools dev is not a stamped release"},
		{main("v1.0.1", nil), "dev", "v1.0.1", "the admitted desk-tools dev is not a stamped release"},
		{main("", errors.New("unread")), "v1.0.0", "v1.0.1", "unread"},
	} {
		u, err := c.main.accept(c.from, c.to)
		if (err == nil) != (c.want == "") || (u == nil) != (err != nil) {
			t.Errorf("%+v: %v, %v", c, u, err)
		} else if err != nil {
			has(t, err.Error(), c.want)
		}
	}
}

func TestShimTarget(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "deskx")
	shim := func(bin string) string { return RenderShim(ShimTemplate, "c", "/h", "/w", bin) }
	for script, want := range map[string]string{
		shim(bin): "",
		RenderShim(PeerShimTemplate, "c", "/h", "", bin): "",
		shim(bin) + "\n": "not byte-for-byte a generated cellctl shim",
		strings.Replace(shim(bin), "/h", "/other", 1): "__CELL_HOME__ differs between its uses",
		shim("$X"):     "cellctl shim field __BIN__ is not a plain literal",
		shim("deskx"):  "cellctl shim binary deskx is not an absolute path",
		shim("/a=b/x"): "is not an absolute path env(1) runs as a program",
	} {
		got, isShim, err := ShimTarget(script)
		if !isShim || (err == nil) != (want == "") || err == nil && got != bin {
			t.Errorf("%s: %q, %v", script, got, err)
		} else if err != nil {
			has(t, err.Error(), want)
		}
	}
	if _, isShim, err := ShimTarget("#!/bin/sh\n"); isShim || err != nil {
		t.Error("took a plain script for a shim")
	}
}

func TestSiblingDir(t *testing.T) {
	root := t.TempDir()
	at := filepath.Join(root, "x")
	for rel, want := range map[string]string{"../b": filepath.Join(filepath.Dir(root), "b"), "../a": at, at: at} {
		if got := siblingDir(root, rel, []kit.Root{{Repo: "o/a", Path: at}}); got != want {
			t.Errorf("%s: %s, want %s", rel, got, want)
		}
	}
}

func TestNetrcFiles(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("USERPROFILE", "/u")
	t.Setenv("NETRC", "")
	j := filepath.Join
	if got := netrcFiles("linux"); !slices.Equal(got, []string{j("/h", ".netrc")}) {
		t.Error(got)
	}
	got := netrcFiles("windows")
	for _, want := range []string{j("/h", ".netrc"), j("/h", "_netrc"), j("/u", ".netrc"), j("/u", "_netrc")} {
		if !slices.Contains(got, want) {
			t.Errorf("%v lacks %s", got, want)
		}
	}
	t.Setenv("NETRC", "/n")
	if got := netrcFiles("linux"); !slices.Contains(got, "/n") {
		t.Error(got)
	}
}

func TestInstrumentPinOnWindows(t *testing.T) {
	pins, sum := t.TempDir(), strings.Repeat("ab", 32)
	line := "tool-windows-amd64.exe v1 " + sum + "\n"
	if err := os.WriteFile(filepath.Join(pins, kit.AssayVersionsFile), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		host, digest string
		state        State
	}{{"windows-amd64", sum, Clean}, {"windows-amd64", strings.Repeat("cd", 32), Failed}, {"linux-amd64", sum, Failed}} {
		if state, detail, _ := judgeInstrument(pins, c.host, "tool", "/tool", c.digest); state != c.state {
			t.Errorf("%+v: %s, %s", c, state, detail)
		}
	}
}

func TestAlarmTellsNoLocalDetail(t *testing.T) {
	out := AlarmBody("worker", "preflight role=worker RED 4/6 checked-clean · token-mint-cold=checked-failed: /home/me/key → fix: x"+
		" · token-mint-cold=checked-failed: again · secret-host=checked-failed: y · app-scopes-vs-duties=odd: z")
	has(t, out, "preflight role=worker RED 4/6 checked-clean\ntoken-mint-cold=checked-failed\n(2 further verdict token(s) outside")
	for _, private := range []string{"/home/me", "secret-host", "odd"} {
		if strings.Contains(out, private) {
			t.Errorf("shows %s", private)
		}
	}
	has(t, AlarmBody("worker", "?"), "(no preflight summary line was recognised in the roster output)")
}
