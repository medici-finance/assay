package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// The program starts nothing without an explicit configuration file.
func TestForgeserveNeedsExplicitConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, c := range []struct {
		name string
		args []string
		code int
		says string
	}{
		{"no flag", nil, 2, "config"},
		{"argument", []string{"--config", "/x", "extra"}, 2, "extra"},
		{"missing file", []string{"--config", filepath.Join(t.TempDir(), "none.json")}, 1, "cannot be opened"},
		{"help", []string{"--help"}, 0, ""},
	} {
		var out, errb bytes.Buffer
		if code := run(context.Background(), c.args, &out, &errb); code != c.code || !strings.Contains(errb.String(), c.says) {
			t.Errorf("%s: exit %d, want %d: %s", c.name, code, c.code, errb.String())
		}
	}
}
