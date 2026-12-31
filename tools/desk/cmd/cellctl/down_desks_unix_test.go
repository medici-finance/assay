//go:build darwin || linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cockpitStub puts a program first on PATH that answers like Herdr or Orca and keeps each close in calls.
func cockpitStub(t *testing.T, name, script string) (c *Cell, calls func() string) {
	t.Helper()
	dir := t.TempDir()
	write := func(p, text string) {
		p = filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write("bin/"+name, "#!/bin/sh\ncase \"$*\" in *close*--help) ;; *close*) echo \"$*\" >> "+dir+"/calls ;; esac\n"+script)
	t.Setenv("PATH", dir+"/bin:/usr/bin:/bin")
	c = &Cell{Name: "acme", Dir: filepath.Join(dir, "acme"), Repo: "/app", Kind: "k8s", Env: envWith(map[string]string{"ROLES": "worker-desk review-desk verify-desk intake-desk"})}
	write("acme/run/herdr/workspace.json", `{"workspace_id":"w1","owner":"ours","default_tab":"w1:t9"}`)
	if err := os.Chmod(filepath.Join(c.Dir, "run/herdr/workspace.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	return c, func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "calls"))
		return string(b)
	}
}

func receipt(t *testing.T, c *Cell, cockpit, role, surface string) {
	t.Helper()
	if err := writeSurfaceReceipt(c.cadenceDir(role), surfaceReceipt{Cell: c.Name, Role: role, Cockpit: cockpit, Workspace: "w1", Surface: surface, Pane: "p-" + role, Name: role}); err != nil {
		t.Fatal(err)
	}
}

const fullWorkspace = `case "$1 $2" in
"workspace list") echo '{"result":{"workspaces":[{"workspace_id":"w1","tokens":{"cellctl_owner":"ours"}}]}}' ;;
"tab list") echo '{"result":{"tabs":[{"tab_id":"w1:t1","label":"the-desk"},{"tab_id":"w1:t2","label":"renamed"},{"tab_id":"w1:t3","label":"acme-verify-desk"},{"tab_id":"w1:t4","label":"deskd"},{"tab_id":"w1:t5","label":"notes"},{"tab_id":"w1:t6","label":"review-desk"},{"tab_id":"w1:t9","label":"1"}]}}' ;;
"pane process-info") echo '{"result":{"shell_pid":PID,"foreground_processes":[]}}' ;;
esac
`

// The tabs of the desks close, by receipt or by name. The person's own tabs stay, and the one in which
// the command runs, also when a desk was in it before.
func TestDownOnlyDesksInHerdr(t *testing.T) {
	for _, own := range []string{"w1:t5", "w1:t6", "w1:t9", "worker-desk"} {
		t.Run(own, func(t *testing.T) {
			c, calls := cockpitStub(t, "herdr", strings.ReplaceAll(fullWorkspace, "PID", fmt.Sprint(map[bool]int{true: os.Getppid(), false: 1 << 30}[own == "worker-desk"])))
			receipt(t, c, "herdr", "worker-desk", "w1:t2")
			t.Setenv("HERDR_TAB_ID", own)
			if all, err := c.closeDeskWindows("herdr"); err != nil || !all {
				t.Fatal(all, err)
			}
			want := "tab close w1:t1\ntab close w1:t2\ntab close w1:t3\ntab close w1:t4\ntab close w1:t6\n"
			if want = strings.ReplaceAll(want, "tab close "+own+"\n", ""); own == "worker-desk" {
				want = strings.ReplaceAll(want, "tab close w1:t2\n", "")
			}
			if got := calls(); got != want {
				t.Errorf("closed:\n%swant:\n%s", got, want)
			}
			// The next `up` goes on in this workspace, and does not close the tab of the person.
			if w, err := c.readHerdrWorkspace(); err != nil || w == nil || w.ID != "w1" || (w.DefaultTab == "") != (own == "w1:t9") {
				t.Errorf("%+v, %v", w, err)
			}
		})
	}
}

// An Orca terminal of the person in the same checkout stays, too. A desk whose terminal is not known
// is named, and so is every one when this Orca cannot close a single terminal.
func TestDownOnlyDesksInOrca(t *testing.T) {
	const orca = `case "$*" in
"terminal close --help") echo CAN ;;
"terminal list"*) echo '{"ok":true,"result":{"terminals":[{"handle":"h1","title":"vim"},{"handle":"h4","title":"acme-review-desk"},{"handle":"h5","title":"claude"}]}}' ;;
"terminal show --terminal h5"*) echo '{"ok":true,"result":{"terminal":{"handle":"h5","title":"claude","pid":PID}}}' ;;
"terminal show"*) echo '{"ok":true,"result":{"terminal":{"handle":"h2","title":"x"}}}' ;;
esac
`
	for can, want := range map[string]string{
		"--worktree --all --terminal": "terminal close --terminal h3\nterminal close --terminal h4\nterminal close --terminal h5\n",
		"--worktree --all":            "",
	} {
		t.Run(can, func(t *testing.T) {
			at := t.TempDir()
			desk := startDesk(t, &Cell{Name: "acme", Dir: at}, "verify-desk")
			c, calls := cockpitStub(t, "orca", strings.NewReplacer("CAN", can, "PID", fmt.Sprint(desk)).Replace(orca))
			c.Dir = at // where the desk without a receipt says that it belongs
			for live := map[string]int{}; live["verify-desk"] == 0; time.Sleep(20 * time.Millisecond) {
				live, _ = c.markedRoles()
			}
			receipt(t, c, "orca", "the-desk", "h2") // where the command runs
			receipt(t, c, "orca", "worker-desk", "h3")
			t.Setenv("ORCA_TERMINAL_HANDLE", "h2")
			var all bool
			said := captureStdout(t, func() { all, _ = c.closeDeskWindows("orca") })
			if got := calls(); got != want || all || !strings.Contains(said, "acme-intake-desk\n") || strings.Contains(said, "acme-worker-desk") != (want == "") {
				t.Errorf("all %t, closed:\n%swant:\n%ssaid: %s", all, got, want, said)
			}
		})
	}
}

// A label is whatever a program in the tab put there.
func TestDownOnlyDesksShowsNoControlCharacters(t *testing.T) {
	c, _ := cockpitStub(t, "herdr", `case "$1 $2" in
"workspace list") echo '{"result":{"workspaces":[{"workspace_id":"w1","tokens":{"cellctl_owner":"ours"}}]}}' ;;
"tab list") printf '%s' '{"result":{"tabs":[{"tab_id":"w1:t2","label":"a\u001b[2Jb"}]}}' ;;
"tab close") exit 1 ;;
esac
`)
	receipt(t, c, "herdr", "worker-desk", "w1:t2")
	if _, err := c.closeDeskWindows("herdr"); err == nil || strings.Contains(err.Error(), "\x1b") || !strings.Contains(err.Error(), `a\x1b[2Jb`) {
		t.Errorf("%q", err)
	}
}
