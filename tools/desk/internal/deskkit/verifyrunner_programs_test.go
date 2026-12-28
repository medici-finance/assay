package deskkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The verify-runner image installs deskread and deskgit beside statusgen, and its capability
// probe (check.py) runs each of them. The image is built only on release and the PR runners
// have no Docker daemon, so what the probe expects of the two programs has to be held against
// the programs themselves here: this runs the probe's own lines on a build of both, stamped as
// a release stamps them, with no roster and outside any checkout, as in the image.
func TestVerifyRunnerProbeAcceptsTheInstalledPrograms(t *testing.T) {
	probe, err := os.ReadFile(verifyRunnerCheckPyPath)
	if err != nil {
		t.Fatal(err)
	}
	const from, to = "# statusgen starts deskread and deskgit", "# Row tools ("
	start, end := strings.Index(string(probe), from), strings.Index(string(probe), to)
	if start < 0 || end < start {
		t.Fatalf("check.py no longer holds its lines on the installed programs between %q and %q", from, to)
	}

	// t.TempDir's own parents may be symlinks, and the probe compares resolved folders.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const release = "v0.0.1-probe"
	build := exec.Command("go", "build", "-o", dir+string(filepath.Separator),
		"-ldflags", "-X github.com/medici-finance/assay/tools/desk/internal/deskkit.ReleaseTag="+release,
		"./cmd/deskread", "./cmd/deskgit")
	build.Dir = "../.."
	if out, err := offlineFixtureGo(t, build, "CGO_ENABLED=0").CombinedOutput(); err != nil {
		t.Fatalf("build deskread and deskgit: %v\n%s", err, out)
	}
	// statusgen is another module; the probe reads only the release it prints.
	if err := os.WriteFile(filepath.Join(dir, "statusgen"), []byte("#!/bin/sh\necho "+release+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Who owns the installed files is the image build's matter (its install-mode gate).
	prelude := "import os, shutil, subprocess\nENTRYPOINT_DIR = os.environ['PROBE_DIR']\ntools = {}\n" +
		"def installed(path): os.lstat(path)\n"
	run := exec.Command("python3", "-I", "-B", "-c", prelude+string(probe[start:end])+"print(sorted(tools))\n")
	run.Dir = dir
	run.Env = []string{"PATH=" + dir + ":/usr/local/bin:/usr/bin:/bin", "HOME=" + filepath.Join(dir, "no-home"), "PROBE_DIR=" + dir}
	if python, err := exec.LookPath("python3"); err != nil {
		t.Fatal(err)
	} else {
		run.Path = python
	}
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("the image's probe refuses the programs it installs: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "['deskgit', 'deskread', 'statusgen']" {
		t.Fatalf("the probe ran %s, not deskgit, deskread and statusgen", got)
	}
}
