//go:build darwin || linux

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	kc "github.com/medici-finance/assay/tools/desk/internal/kubecompat"
	"github.com/medici-finance/assay/tools/desk/internal/kubecompat/testfixture"
	core "k8s.io/api/core/v1"
)

// regression: #4772
func TestKubeCompatWorkerDemo(t *testing.T) {
	if os.Getenv("ASSAY_WORKER_DEMO") != "1" {
		t.Skip("opt-in offline worker demo")
	}
	t.Run("worker-desk", func(t *testing.T) { runInteraction(t, "worker-desk", "", true) })
}

func checkWorkerPlan(t *testing.T, w *cliWorld, s *testfixture.Server) {
	t.Helper()
	check := w.run(t, nil, "check", "example")
	plan := w.run(t, nil, "up", "example", "--role", "worker-desk", "--plan", "--json")
	var p cellop.Plan
	if check.Code != 0 || plan.Code != 0 || s.ContactCount() != 0 || json.Unmarshal([]byte(plan.Stdout), &p) != nil ||
		p.Verify() != nil || len(p.Actions) != 1 || p.Actions[0].ID != "up-worker-desk" {
		t.Fatal("expected offline single-worker plan", check, plan)
	}
}

type workerDemoStop struct{ requested atomic.Bool }

// Only the final attach carries the stop frame. Relay the launcher's actual
// termination message through the simulated Pod status. Never synthesize an ACK.
func (d *workerDemoStop) bridge(f *interactionFixture, s *testfixture.Server) testfixture.TerminalHandler {
	return func(ctx context.Context, role string, in io.Reader, out io.Writer, resize io.Reader) error {
		stop := d.requested.Load()
		if err := f.terminal(ctx, role, in, out, resize); err != nil || !stop {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		exit, err := f.docker(ctx, "wait", f.name)
		if err != nil || exit != "0" {
			return fmt.Errorf("worker exit %q: %v", exit, err)
		}
		message, err := f.readOutput("termination-log")
		if err != nil || len(message) == 0 {
			return fmt.Errorf("worker termination record missing: %v", err)
		}
		s.Change(role, func(r *testfixture.RoleState) {
			r.Ready = false
			r.Termination = &core.ContainerStateTerminated{ContainerID: r.ContainerID, Message: string(message), ExitCode: 0}
		})
		return nil
	}
}

func (d *workerDemoStop) finish(t *testing.T, w *cliWorld, before kc.Identity, runtimeID string, f *interactionFixture) string {
	t.Helper()
	status := w.run(t, nil, "status", "example")
	if status.Code != 0 || strings.Count(status.Stdout, "agent execution observed") != 1 {
		t.Fatal("expected one active execution", status)
	}
	d.requested.Store(true)
	if code, out := kubeTTY(t, w, 20*time.Second, "down", "example", "worker-desk"); code != 0 {
		t.Fatal("worker stop", code, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := f.docker(ctx, "inspect", "--format", "{{.Id}} {{.State.Status}} {{.State.ExitCode}}", f.name)
	if err != nil || got != runtimeID+" exited 0" {
		t.Fatal("worker runtime termination mismatch", got, err)
	}
	receipt, err := kc.ReadReceipt(filepath.Join(w.cellDir, "run", "kubecompat", "worker-desk.json"))
	if err != nil || receipt.State != "clean-stopped" || receipt.Identity != before {
		t.Fatal("worker stop receipt mismatch", receipt, err)
	}
	return receipt.State
}
