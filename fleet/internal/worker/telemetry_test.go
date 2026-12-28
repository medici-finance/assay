package worker

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// go starts a process of its own that outlives it and writes to HOME, unless that home says no.
func TestGoIsQuietInTheWorkersHome(t *testing.T) {
	dir := t.TempDir()
	w := &worker{repo: filepath.Join(dir, "repo"), home: filepath.Join(dir, "home"), tmp: filepath.Join(dir, "tmp")}
	w.cfg.Dir = dir
	if err := w.emptyDirs(); err != nil {
		t.Fatal(err)
	}
	c := exec.Command("go", "telemetry")
	c.Env = append(w.childEnv(), "XDG_CONFIG_HOME=")
	if out, err := c.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "off" {
		t.Errorf("%s %v", out, err)
	}
}
