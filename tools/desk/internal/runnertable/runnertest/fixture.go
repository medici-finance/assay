// Package runnertest supplies real executable pins for offline dispatch tests.
package runnertest

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func Entry(t *testing.T, model, version string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"cmd": []string{exe}, "model": model, "pin": "fixture@" + version, "integrity": fmt.Sprintf("sha256:%x", sha256.Sum256(data))})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
