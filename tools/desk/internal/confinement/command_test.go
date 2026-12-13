package confinement

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/confinement/testfixture"
)

// regression: #8682
func TestChildBoundary(t *testing.T) {
	if len(os.Args) > 2 && os.Args[1] == "-test.run=^TestChildBoundary$" {
		inside, outside, stage := os.Args[2], os.Args[3], os.Args[4]
		if os.Getenv("PARENT_FIXTURE") != "" {
			t.Fatal("inherited environment")
		}
		if _, err := os.ReadFile(outside); err == nil {
			t.Fatal("unexpected access outside worktree")
		}
		if _, err := os.ReadFile(inside); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(inside, []byte("checked"), 0600); err != nil {
			t.Fatal(err)
		}
		if stage == "child" {
			args := append([]string{}, os.Args[1:]...)
			args[len(args)-1] = "descendant"
			cmd := exec.Command(os.Args[0], args...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("descendant: %v %s", err, out)
			}
		}
		if os.Getenv("CELL_FIXTURE") == "" {
			if runtime.GOOS == "darwin" {
				// Request a local listener without sending traffic.
				if ln, err := net.Listen("tcp4", "127.0.0.1:0"); err == nil {
					if err := ln.Close(); err != nil {
						t.Fatalf("unexpected network access and listener close failed: %v", err)
					}
					t.Fatal("unexpected network access")
				}
			} else {
				devices, err := net.Interfaces()
				if err != nil {
					t.Fatal(err)
				}
				for _, dev := range devices {
					if dev.Flags&net.FlagLoopback == 0 {
						t.Fatal("unexpected network interface")
					}
				}
			}
		}
		fmt.Println("confined")
		return
	}
	t.Setenv("PARENT_FIXTURE", "private")
	wt := t.TempDir()
	outside := filepath.Join(t.TempDir(), "unrelated")
	inside := filepath.Join(wt, "input")
	for _, p := range []string{inside, outside} {
		if err := os.WriteFile(p, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, cell := range []bool{false, true} {
		s := Scope{Worktree: wt}
		env := OfflineEnv(wt)
		if cell {
			s.CellHome = t.TempDir()
			env = append(env, "CELL_FIXTURE=1")
		}
		argv, err := s.Command([]string{os.Args[0], "-test.run=^TestChildBoundary$", inside, outside, "child"})
		if testfixture.MissingBubblewrap(t) {
			if err == nil || !strings.Contains(err.Error(), linuxSandbox) || len(argv) != 0 {
				t.Fatalf("expected a missing backend refusal, got %v, %v", argv, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = wt
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "confined") {
			t.Fatalf("cell=%v: %v %s", cell, err, out)
		}
	}
}

// regression: #8682
func TestMissingRootRefused(t *testing.T) {
	if _, err := (Scope{Worktree: filepath.Join(t.TempDir(), "missing")}).Command([]string{os.Args[0]}); err == nil {
		t.Fatal("missing worktree accepted")
	}
}
