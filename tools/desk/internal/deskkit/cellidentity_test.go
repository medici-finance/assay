package deskkit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cellIdentityFixture is a temporary operator HOME (with its own config home and roster) and a
// temporary peer cell beside it. Nothing here is a real credential.
type cellIdentityFixture struct {
	opHome, opConfig, cellDir, cellHome, cellConfig string
}

func newCellIdentityFixture(t *testing.T) cellIdentityFixture {
	t.Helper()
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	f := cellIdentityFixture{
		opHome:  filepath.Join(root, "operator"),
		cellDir: filepath.Join(root, "cells", "peer1"),
	}
	f.opConfig = filepath.Join(f.opHome, ".config", "assay")
	f.cellHome = filepath.Join(f.cellDir, "home")
	f.cellConfig = filepath.Join(f.cellHome, ".config", "assay")
	for _, d := range []string{f.opConfig, f.cellConfig} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// The operator's files are deliberately unreadable-as-configured (0644 roster): a resolver
	// that READ them would report a permission problem, not the marker refusal.
	mustWrite(t, filepath.Join(f.opConfig, "roster.env"), "ASSAY_ALLOWED_REPOS=example-org/operator-repo\n", 0o644)
	mustWrite(t, filepath.Join(f.opConfig, "apps.env"), "WORKER_APP_ID=918273645\n", 0o600)
	mustWrite(t, filepath.Join(f.opConfig, "worker-app.pem"), "operator-key\n", 0o600)
	mustWrite(t, filepath.Join(f.cellConfig, "roster.env"), "ASSAY_ALLOWED_REPOS=example-org/example-repo\n", 0o600)
	mustWrite(t, filepath.Join(f.cellConfig, "apps.env"), "WORKER_APP_ID=564738291\n", 0o600)
	mustWrite(t, filepath.Join(f.cellConfig, "worker-app.pem"), "cell-key\n", 0o600)
	for _, k := range []string{EnvCellIdentityHome, EnvConfigHome, "WORKER_APP_ID", "WORKER_APP", "WORKER_PEM", "WORKER_TOKEN", "WORKER_INSTALL_ID"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	ReloadConfig()
	t.Cleanup(ReloadConfig)
	return f
}

func mustWrite(t *testing.T, p, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

// assertCellIdentityRefusal requires err to be the marker refusal: errors.Is matches, the text
// begins with the fixed prefix, and no value from either config home is printed.
func assertCellIdentityRefusal(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: want a cell identity refusal, got nil", what)
	}
	if !errors.Is(err, ErrCellIdentityHome) {
		t.Fatalf("%s: error does not match ErrCellIdentityHome: %v", what, err)
	}
	msg := err.Error()
	var de *DeskError
	if errors.As(err, &de) {
		if de.Code != ExitRefused {
			t.Fatalf("%s: exit %d, want %d", what, de.Code, ExitRefused)
		}
		msg = de.Msg
	}
	if !strings.HasPrefix(msg, "refused: cell identity home") {
		t.Fatalf("%s: refusal text does not begin with the fixed prefix: %q", what, msg)
	}
	for _, leak := range []string{"918273645", "564738291", "operator-key", "cell-key", "operator-repo"} {
		if strings.Contains(msg, leak) {
			t.Fatalf("%s: refusal prints a config-home value %q: %s", what, leak, msg)
		}
	}
}

// regression: #5877
func TestCellIdentityHomeFailsClosed(t *testing.T) {
	t.Run("marker unset: resolution is identical to today", func(t *testing.T) {
		f := newCellIdentityFixture(t)
		t.Setenv("HOME", f.opHome)
		if err := CheckCellIdentityHome(); err != nil {
			t.Fatalf("unset marker refused: %v", err)
		}
		if err := CheckCellIdentityHomeAt("/nowhere/at/all"); err != nil {
			t.Fatalf("unset marker refused the core: %v", err)
		}
		if id, err := AppID("worker"); err != nil || id != "918273645" {
			t.Fatalf("AppID = %q, %v; want the operator's apps.env", id, err)
		}
		p, _, found := FindConfigFile("worker-app.pem")
		if !found || p != filepath.Join(f.opConfig, "worker-app.pem") {
			t.Fatalf("FindConfigFile = %q, %v", p, found)
		}
		if h, err := ConfigHomeHeadChecked(); err != nil || h != ConfigHomeDirs()[0] {
			t.Fatalf("ConfigHomeHeadChecked = %q, %v; want the unchecked head", h, err)
		}
	})

	t.Run("marker set, matching paths resolve to the cell", func(t *testing.T) {
		f := newCellIdentityFixture(t)
		t.Setenv("HOME", f.cellHome)
		t.Setenv(EnvConfigHome, f.cellConfig)
		t.Setenv(EnvCellIdentityHome, f.cellConfig)
		if err := CheckCellIdentityHome(); err != nil {
			t.Fatalf("matching paths refused: %v", err)
		}
		if id, err := AppID("worker"); err != nil || id != "564738291" {
			t.Fatalf("AppID = %q, %v; want the cell's", id, err)
		}
		if id, err := AppIDForApp("worker-app"); err != nil || id != "564738291" {
			t.Fatalf("AppIDForApp = %q, %v; want the cell's", id, err)
		}
		if p, err := ResolveAppPEMPath("worker-app", "WORKER"); err != nil || p != filepath.Join(f.cellConfig, "worker-app.pem") {
			t.Fatalf("ResolveAppPEMPath = %q, %v", p, err)
		}
		req, err := GitHubCredentialRequest("worker")
		if err != nil || req.AppID != "564738291" || len(req.Paths.Dirs) == 0 || req.Paths.Dirs[0] != f.cellConfig {
			t.Fatalf("GitHubCredentialRequest = %+v, %v", req, err)
		}
		if d := CredentialPaths().Dirs; len(d) == 0 || d[0] != f.cellConfig {
			t.Fatalf("CredentialPaths = %v", d)
		}
		if p, err := ConfigHomeWritePathChecked("apps.env"); err != nil || p != filepath.Join(f.cellConfig, "apps.env") {
			t.Fatalf("ConfigHomeWritePathChecked = %q, %v", p, err)
		}
		cfg := LoadConfig(ClassWrite)
		for _, p := range cfg.Problems {
			if strings.Contains(p, "cell identity") {
				t.Fatalf("roster refused at the cell: %v", cfg.Problems)
			}
		}
		if !strings.Contains(cfg.Source, f.cellConfig) {
			t.Fatalf("roster source %q is not the cell's", cfg.Source)
		}
	})

	t.Run("marker that is a link to the cell's config home passes", func(t *testing.T) {
		f := newCellIdentityFixture(t)
		// The cell keeps its config home in a directory of its own and links
		// home/.config/assay at it: the marker is then itself a link, resolving inside the cell.
		store := filepath.Join(f.cellDir, "store")
		if err := os.Rename(f.cellConfig, store); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(store, f.cellConfig); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOME", f.cellHome)
		t.Setenv(EnvConfigHome, f.cellConfig)
		t.Setenv(EnvCellIdentityHome, f.cellConfig)
		if err := CheckCellIdentityHome(); err != nil {
			t.Fatalf("a marker link resolving inside the cell refused: %v", err)
		}
		if id, err := AppID("worker"); err != nil || id != "564738291" {
			t.Fatalf("AppID = %q, %v; want the cell's", id, err)
		}
	})

	// Every refusing shape, each checked against every exported resolver.
	refusing := []struct {
		name  string
		setup func(t *testing.T, f cellIdentityFixture)
	}{
		{"the operator's HOME", func(t *testing.T, f cellIdentityFixture) {
			t.Setenv("HOME", f.opHome)
			t.Setenv(EnvConfigHome, f.cellConfig)
			t.Setenv(EnvCellIdentityHome, f.cellConfig)
		}},
		{"a foreign ASSAY_CONFIG_HOME", func(t *testing.T, f cellIdentityFixture) {
			t.Setenv("HOME", f.cellHome)
			t.Setenv(EnvConfigHome, f.opConfig)
			t.Setenv(EnvCellIdentityHome, f.cellConfig)
		}},
		{"a config home linked to a path other than the marker's", func(t *testing.T, f cellIdentityFixture) {
			other := filepath.Join(f.cellDir, "elsewhere")
			if err := os.MkdirAll(other, 0o700); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(f.cellDir, "linked-config")
			if err := os.Symlink(other, link); err != nil {
				t.Fatal(err)
			}
			t.Setenv("HOME", f.cellHome)
			t.Setenv(EnvConfigHome, link)
			t.Setenv(EnvCellIdentityHome, f.cellConfig)
		}},
		{"a marker linked to the operator's config home", func(t *testing.T, f cellIdentityFixture) {
			// The cell's config home is replaced by a link into the operator's: $HOME/.config/assay
			// and the marker then resolve to the SAME place, and it still refuses.
			if err := os.RemoveAll(f.cellConfig); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(f.opConfig, f.cellConfig); err != nil {
				t.Fatal(err)
			}
			t.Setenv("HOME", f.cellHome)
			t.Setenv(EnvConfigHome, f.cellConfig)
			t.Setenv(EnvCellIdentityHome, f.cellConfig)
		}},
		{"a marker linked outside the cell directory", func(t *testing.T, f cellIdentityFixture) {
			outside := filepath.Join(filepath.Dir(f.cellDir), "outside", "home", ".config", "assay")
			if err := os.MkdirAll(outside, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(f.cellConfig); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, f.cellConfig); err != nil {
				t.Fatal(err)
			}
			t.Setenv("HOME", f.cellHome)
			t.Setenv(EnvConfigHome, f.cellConfig)
			t.Setenv(EnvCellIdentityHome, f.cellConfig)
		}},
		{"a marker not ending in home/.config/assay", func(t *testing.T, f cellIdentityFixture) {
			t.Setenv("HOME", f.cellHome)
			t.Setenv(EnvConfigHome, f.cellConfig)
			t.Setenv(EnvCellIdentityHome, f.cellDir)
		}},
		{"an empty marker", func(t *testing.T, f cellIdentityFixture) {
			t.Setenv("HOME", f.cellHome)
			t.Setenv(EnvConfigHome, f.cellConfig)
			t.Setenv(EnvCellIdentityHome, "")
		}},
	}
	for _, rc := range refusing {
		t.Run("refuses: "+rc.name, func(t *testing.T) {
			f := newCellIdentityFixture(t)
			rc.setup(t, f)
			assertCellIdentityRefusal(t, "CheckCellIdentityHome", CheckCellIdentityHome())
			assertCellIdentityRefusal(t, "CheckCellIdentityHomeAt(the operator's config home)", CheckCellIdentityHomeAt(f.opConfig))

			// The roster: write class and read-only class both fail closed on the refusal, and
			// the problem is the refusal, never the operator roster's permission complaint (it
			// was never opened).
			for _, class := range []ToolClass{ClassWrite, ClassReadOnly} {
				cfg := LoadConfig(class)
				if len(cfg.Problems) == 0 || !strings.HasPrefix(cfg.Problems[0], "refused: cell identity home") {
					t.Fatalf("LoadConfig(%v) problems = %v; want the refusal first", class, cfg.Problems)
				}
				if len(cfg.Repos) != 0 {
					t.Fatalf("LoadConfig(%v) loaded repos after a refusal", class)
				}
			}
			if _, _, err := readConfigFile(); !errors.Is(err, ErrCellIdentityHome) {
				t.Fatalf("readConfigFile = %v", err)
			}
			// apps.env.
			_, aerr := AppID("worker")
			assertCellIdentityRefusal(t, "AppID", aerr)
			_, aerr = AppIDForApp("worker-app")
			assertCellIdentityRefusal(t, "AppIDForApp", aerr)
			if _, _, found := FindConfigFile("apps.env"); found {
				t.Fatal("FindConfigFile found apps.env after a refusal")
			}
			if b := AppBinding("worker"); b != "worker-app" {
				t.Fatalf("AppBinding read a binding after a refusal: %q", b)
			}
			// App keys.
			_, perr := ResolveAppPEMPath("worker-app", "WORKER")
			assertCellIdentityRefusal(t, "ResolveAppPEMPath", perr)
			_, rerr := GitHubCredentialRequest("worker")
			assertCellIdentityRefusal(t, "GitHubCredentialRequest", rerr)
			_, _, gerr := GitLabRoleToken("worker")
			assertCellIdentityRefusal(t, "GitLabRoleToken", gerr)
			_, cerr := gitlabColdCustodyProbe("worker")
			assertCellIdentityRefusal(t, "gitlabColdCustodyProbe", cerr)
			// The token cache: no directory at all, so nothing is read or written.
			if d := CredentialPaths().Dirs; len(d) != 0 {
				t.Fatalf("CredentialPaths = %v after a refusal; want none", d)
			}
			// The write-path resolvers (apps.env, App keys, role PATs): the refusal and no path.
			head, herr := ConfigHomeHeadChecked()
			assertCellIdentityRefusal(t, "ConfigHomeHeadChecked", herr)
			wp, werr := ConfigHomeWritePathChecked("apps.env")
			assertCellIdentityRefusal(t, "ConfigHomeWritePathChecked", werr)
			if head != "" || wp != "" {
				t.Fatalf("write-path resolvers named a directory after a refusal: %q %q", head, wp)
			}
		})
	}
}
