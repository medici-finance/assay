package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// cmdInboxSetup is separate from the normal deskd launch. It never mints
// as the desk role, auto-starts from up, or forwards a role's credentials.
func cmdInboxSetup(name string) {
	c := loadCell(name)
	if !isTTY(os.Stdin) && c.Env.GetOr("CELL_ATTENDED", "0") != "1" {
		die("inbox setup is attended only")
	}
	if c.Forge != "github" || c.GitHubHost != "github.com" || c.ForgeAPIBase != "https://api.github.com" {
		die("inbox setup requires github.com")
	}
	if c.Kind == "container" || c.Kind == "scrubbed" || c.Kind == "peer" || c.Env.Get("CELL_KUBERNETES_CONFIG") != "" {
		die("this profile does not permit a host inbox using the operator's CLI")
	}
	harness := c.Harness
	policy, _, err := c.cellModelPolicy()
	if err != nil {
		die("inbox model policy: %v", err)
	}
	if policy != nil {
		res, err := policy.Resolve("the-desk", c.Env.Get("CELL_PROVIDER"), "", policyHarnessRequest(harness, ""))
		if err != nil {
			die("inbox harness: %v", err)
		}
		harness = res.Harness
	}
	bin := filepath.Join(c.Dir, "bin", "deskd")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if !isExecFile(bin) {
		die("install the matching deskd binary at %s", bin)
	}
	if !isRegular(c.CellsCfg) {
		die("inbox needs the cell repository list at %s", c.CellsCfg)
	}
	args, env := c.inboxLaunch(bin, harness)
	fmt.Printf("[inbox] %s · GitHub setup · http://%s/\n", c.Name, c.DeskdAddr)
	runForeground(args, env, c.Dir)
}

func (c *Cell) inboxLaunch(bin, harness string) ([]string, []string) {
	args := []string{bin, "--setup-cell", c.Name, "--config", c.CellsCfg, "--addr", c.DeskdAddr, "--inbox-roster", filepath.Join(c.Config, "roster.env"), "--inbox-dir", filepath.Join(c.Dir, "inbox"), "--terminal-attach=off"}
	env := []string{"KUBECONFIG=" + os.DevNull, "CELL_HARNESS=" + harness}
	// Forward only the host's process plumbing, never a cell.env override.
	for _, pair := range os.Environ() {
		k, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(k) {
		case "HOME", "USERPROFILE", "PATH", "SYSTEMROOT", "TMPDIR", "TEMP", "TMP", "APPDATA", "LOCALAPPDATA", "GH_CONFIG_DIR", "XDG_CONFIG_HOME", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR":
			env = append(env, pair)
		}
	}
	return args, env
}
