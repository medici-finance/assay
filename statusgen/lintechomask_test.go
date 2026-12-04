package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

// lintMaskProbes are placeholder mapping values. A lint run on a CI runner must not print any of
// them: a CI log is often public, and these keys hold adopter identity data.
var lintMaskProbes = []string{"probe-name-qx", "probe-login-qx", "probe-former-qx", "probe-gone-qx"}

const lintMaskRoster = fixtureRoster +
	"ASSAY_HUMAN_LOGIN_MAP=probe-name-qx:probe-login-qx\n" +
	"ASSAY_FORMER_HUMAN_LOGIN_MAP=probe-former-qx:probe-gone-qx\n"

// TestLintLogMasksMapValues runs the real statusgen --lint the way the lint workflow does and
// asserts its whole log (stdout and stderr) carries no configured mapping value in CI, through
// both roster transports, while the same run outside CI does print them (the positive control
// that proves the probe would see a leak).
//
// regression: #8360
func TestLintLogMasksMapValues(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "statusgen")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if out, err := goquiet.Cmd(exec.CommandContext(ctx, "go", "build", "-o", bin, ".")).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	var base []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "ASSAY_") || strings.HasPrefix(key, "GITHUB_") || key == "CI" ||
			key == "HOME" || key == "USERPROFILE" || key == "DESK_ROOTS" {
			continue
		}
		base = append(base, entry)
	}
	rosterEnv := func() []string {
		var out []string
		for _, l := range strings.Split(lintMaskRoster, "\n") {
			if strings.HasPrefix(l, "ASSAY_") {
				out = append(out, l)
			}
		}
		return out
	}
	for _, tc := range []struct {
		name       string
		file       bool
		env        []string
		wantValues bool
	}{
		{"control outside CI", true, nil, true},
		{"CI file roster", true, []string{"CI=true"}, false},
		{"Actions env roster", false, append([]string{"GITHUB_ACTIONS=true", "CI=true"}, rosterEnv()...), false},
		{"CI refused entry", true, []string{"CI=true"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if tc.file {
				dir := filepath.Join(home, ".config", "assay")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				roster := lintMaskRoster
				if tc.name == "CI refused entry" {
					roster += "ASSAY_HUMAN_LOGIN_MAP=probe-name-qx\n"
				}
				if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(roster), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS("testdata/goodrepo")); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, bin, "--root", root, "--lint")
			cmd.Env = append(append(append([]string{}, base...), tc.env...), "HOME="+home, "USERPROFILE="+home)
			var log strings.Builder
			cmd.Stdout, cmd.Stderr = &log, &log
			_ = cmd.Run()
			got := log.String()
			if !strings.Contains(got, "assay-config: ASSAY_HUMAN_LOGIN_MAP=") &&
				!strings.Contains(got, "assay-config: REFUSED") {
				t.Fatalf("the lint log carries no config echo at all:\n%s", got)
			}
			for _, v := range lintMaskProbes {
				if has := strings.Contains(got, v); has != tc.wantValues {
					t.Errorf("value present=%t, want %t:\n%s", has, tc.wantValues, got)
				}
			}
		})
	}
}
