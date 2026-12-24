package proctree

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestRunLeavesNothingBehind(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	for script, want := range map[string]int{"echo hi": 0, "exit 7": 7} {
		var out bytes.Buffer
		if code, uncertain, err := Run(t.Context(), []string{"sh", "-c", script}, nil, t.TempDir(), &out, &out); code != want || uncertain {
			t.Errorf("%q: exit %d, uncertain %v, %v", script, code, uncertain, err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	began := time.Now()
	if code, _, _ := Run(ctx, []string{"sh", "-c", "sleep 60 & sleep 60"}, nil, t.TempDir(), nil, nil); code == 0 {
		t.Error("a run cut short reported success")
	}
	if took := time.Since(began); took > 20*time.Second {
		t.Errorf("took %s: the background child was waited for", took)
	}
}
