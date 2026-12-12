package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Evaluate the real step order, substituting a recording provider for the
// token action and stopping on failure as Actions does.
// regression: #8678
func TestBoardToolSetup(t *testing.T) {
	for _, dir := range []string{"../.github/workflows", "../ci/staged-workflows", "../tools/ci-load/activation"} {
		for _, file := range []string{"assay-statusgen.yml", "assay-qualgen.yml", "verify-gate-close.yml", "ci.yml"} {
			if dir == "../ci/staged-workflows" && file == "ci.yml" || dir == "../tools/ci-load/activation" && file == "verify-gate-close.yml" {
				continue
			}
			path := filepath.Join(dir, file)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			wf := parseWorkflow(t, raw, path)
			if len(wf.Env["GO_LINUX_AMD64_SHA256"]) != 64 {
				t.Errorf("%s: missing workflow checksum", path)
			}
			for name, job := range wf.Jobs {
				if name == "reconcile" || name == "corroborate" {
					continue
				} // isolated, inline installers have their own tests
				t.Run(path+"/"+name, func(t *testing.T) {
					writer := name == "regen" || name == "model-autoflip" || name == "close"
					installed, built, requested := false, false, false
					for _, step := range job.Steps {
						if strings.Contains(step.Run, "go.dev/dl/") && !strings.Contains(step.Run, "sha256sum -c -") {
							t.Fatal("unchecked download")
						}
						if writer && !requested && strings.HasPrefix(step.Uses, "actions/checkout@") && step.With["persist-credentials"] != false {
							t.Fatal("setup checkout persists credentials")
						}
						if step.Run == "bash ci/install-go.sh" {
							installed = true
						}
						if strings.Contains(step.Run, "go build -o") && writer {
							if !installed || requested {
								t.Fatal("out-of-order build")
							}
							built = true
						}
						if strings.HasPrefix(step.Uses, "actions/create-github-app-token@") {
							if !built || step.If != "" {
								t.Fatal("credential request is not gated by successful build")
							}
							requested = true
						}
						if step.With["token"] == appTokenExpr && !requested {
							t.Fatal("premature writer checkout")
						}
						if requested && strings.Contains(step.Run, "curl ") {
							t.Fatal("download after credential request")
						}
					}
					if writer && !requested {
						t.Fatal("missing board writer")
					}
					if (name == "render" || name == "lint") && !installed {
						t.Fatal("missing checked installer")
					}
				})
			}
		}
	}
}

// regression: #8678
func TestInstallGoChecksArchive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Linux installer")
	}
	dir := t.TempDir()
	for name, script := range map[string]string{"curl": "printf fixture > \"$4\"", "tar": "touch \"$RUNNER_TEMP/extracted\""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, content := range []string{"different", "fixture"} {
		cmd := exec.Command("bash", "../ci/install-go.sh")
		cmd.Env = []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + dir, "GITHUB_PATH=" + dir + "/path", "GITHUB_ENV=" + dir + "/env", "GO_VERSION=test", fmt.Sprintf("GO_LINUX_AMD64_SHA256=%x", sha256.Sum256([]byte(content)))}
		out, err := cmd.CombinedOutput()
		_, stat := os.Stat(filepath.Join(dir, "extracted"))
		if (err == nil) != (content == "fixture") || (stat == nil) != (content == "fixture") {
			t.Fatalf("%s: err=%v stat=%v %s", content, err, stat, out)
		}
	}
}
