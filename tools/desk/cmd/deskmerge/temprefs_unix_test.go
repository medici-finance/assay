//go:build !windows

package main

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/gitmaintenance"
)

// regression: #2525
func TestFetchNoHookListVerdict(t *testing.T) {
	withScratchTemp(t)
	w := newWorld(t, map[string]string{"pr.txt": "a\n"}, map[string]string{"main.txt": "b\n"})
	w.install(t, defaultPR(), false)
	// Exercise the hook gate without replacing Git on PATH. Only the list
	// operation is unavailable. The hook directory lookup still uses system Git.
	prev := completeTempRef
	t.Cleanup(func() { completeTempRef = prev })
	completeTempRef = func(ref *gitmaintenance.TempRef, ctx context.Context) (gitmaintenance.TempRefResult, error) {
		start := func(ctx context.Context, name string, args ...string) *exec.Cmd {
			if strings.Contains(" "+strings.Join(args, " ")+" ", " hook list ") {
				return exec.CommandContext(ctx, "/bin/sh", "-c", "echo 'error: unknown subcommand: list' >&2; exit 129")
			}
			return exec.CommandContext(ctx, name, args...)
		}
		err := gitmaintenance.CheckHooksWithStart(ctx, w.root, start)
		if err == nil || !strings.Contains(err.Error(), "unknown subcommand: list") {
			t.Fatalf("expected unsupported hook list, got %v", err)
		}
		return gitmaintenance.TempRefResult{Ref: ref.Name}, err
	}
	assertCleanupKeepsVerdict(t, w)
}
