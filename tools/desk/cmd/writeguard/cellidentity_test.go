package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// envWith returns base with each KEY=VALUE in kv set (replacing any earlier value) and each
// bare KEY in kv removed.
func envWith(base []string, kv ...string) []string {
	out := append([]string(nil), base...)
	for _, e := range kv {
		k, _, hasValue := strings.Cut(e, "=")
		keep := out[:0]
		for _, o := range out {
			if ok, _, _ := strings.Cut(o, "="); ok != k {
				keep = append(keep, o)
			}
		}
		out = keep
		if hasValue {
			out = append(out, e)
		}
	}
	return out
}

// TestWriteguardFailsClosedOnCellIdentityRefusal runs the real hook binary under a fixture
// operator HOME, as a peer cell's harness runs it, and asserts exit code and output together.
// regression: #5877
func TestWriteguardFailsClosedOnCellIdentityRefusal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX callout fixtures")
	}
	pinHookBuildCaches(t)
	bin := buildHook(t)
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	shared := filepath.Join(base, "shared")
	owned := filepath.Join(base, "owned")
	if err := os.Mkdir(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, shared, "init", "-q")
	fixtureGit(t, shared, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "commit", "--allow-empty", "-qm", "fixture")
	fixtureGit(t, shared, "worktree", "add", "-q", "--detach", owned, "HEAD")

	// The operator's config home and the peer cell's, each with its own roster and its own
	// callout, so a decision shows which roster the hook read.
	opHome := filepath.Join(base, "operator")
	opConfig := filepath.Join(opHome, ".config", "assay")
	cellDir := filepath.Join(base, "cells", "peer1")
	cellConfig := filepath.Join(cellDir, "home", ".config", "assay")
	for _, d := range []string{opConfig, cellConfig} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	opCallout := writeCallout(t, "echo block operator-roster-callout")
	cellCallout := writeCallout(t, "echo block cell-roster-callout")
	roster := func(dir, callout string) {
		body := "ASSAY_BLESS_LOGIN=fixture:2001\nASSAY_TRUSTED_LOGINS=fixture:2001\nASSAY_WRITEGUARD_CALLOUT=" + callout + "\n"
		if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	roster(opConfig, opCallout)
	roster(cellConfig, cellCallout)

	baseEnv := envWith(os.Environ(),
		"HOME="+opHome, "XDG_CONFIG_HOME", "CLAUDE_PROJECT_DIR="+owned,
		"WRITEGUARD_SHARED_OK_FILE="+filepath.Join(base, "claim"), "WRITEGUARD_SHARED_OK", "WRITEGUARD_SHARED_OK_TTL",
		"ASSAY_CONFIG_HOME", "ASSAY_CELL_IDENTITY_HOME", "ASSAY_WRITEGUARD_CALLOUT", "DESK_LOOP", "DESK_SESSION")
	peerEnv := envWith(baseEnv, "ASSAY_CONFIG_HOME="+cellConfig, "ASSAY_CELL_IDENTITY_HOME="+cellConfig)

	payloadAt := func(cwd, tool, target string) []byte {
		field := "file_path"
		if tool == "Bash" {
			field = "command"
		}
		b, _ := json.Marshal(map[string]any{"cwd": cwd, "tool_name": tool, "tool_input": map[string]string{field: target}})
		return b
	}
	payload := func(tool, target string) []byte { return payloadAt(owned, tool, target) }
	decode := func(t *testing.T, stdout []byte) (decision, reason string) {
		t.Helper()
		if len(stdout) == 0 {
			return "", ""
		}
		var out hookOutput
		if err := json.Unmarshal(stdout, &out); err != nil {
			t.Fatalf("stdout is not a decision envelope: %q", stdout)
		}
		return out.HookSpecificOutput.PermissionDecision, out.HookSpecificOutput.PermissionDecisionReason
	}
	ordinary := payload("Write", filepath.Join(owned, "new-file"))
	// The callout is consulted for a command run from the shared tree (as in TestWriteHookParity).
	callout := payloadAt(shared, "Bash", "frobnicate")

	t.Run("allow: a passing peer cell under the operator's HOME", func(t *testing.T) {
		stdout, stderr, code := hookBytes(t, bin, owned, peerEnv, ordinary)
		if code != 0 || len(stdout) != 0 {
			t.Fatalf("ordinary write in the role worktree: exit %d stdout %q stderr %s", code, stdout, stderr)
		}
		// The callout comes from the CELL's roster, never the operator fixture's.
		stdout, stderr, code = hookBytes(t, bin, owned, peerEnv, callout)
		d, reason := decode(t, stdout)
		if code != 0 || d != "deny" || !strings.Contains(reason, "cell-roster-callout") || strings.Contains(reason, "operator-roster-callout") {
			t.Fatalf("callout source: exit %d decision %q reason %q stderr %s", code, d, reason, stderr)
		}
	})

	// The deny shapes, each with the activation check passing and then failing.
	outside := filepath.Join(base, "elsewhere", "home", ".config", "assay")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	linkedCell := filepath.Join(base, "cells", "peer2")
	if err := os.MkdirAll(filepath.Join(linkedCell, "home", ".config"), 0o700); err != nil {
		t.Fatal(err)
	}
	linkedConfig := filepath.Join(linkedCell, "home", ".config", "assay")
	if err := os.Symlink(outside, linkedConfig); err != nil {
		t.Fatal(err)
	}
	brokenActivation := filepath.Join(base, "broken")
	if err := os.MkdirAll(brokenActivation, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenActivation, ".git"), []byte("invalid fixture gitdir"), 0o600); err != nil {
		t.Fatal(err)
	}
	denies := []struct {
		name string
		env  []string
	}{
		{"marker linked outside the cell", envWith(baseEnv, "ASSAY_CONFIG_HOME="+linkedConfig, "ASSAY_CELL_IDENTITY_HOME="+linkedConfig)},
		{"ASSAY_CONFIG_HOME not the marker", envWith(baseEnv, "ASSAY_CONFIG_HOME="+opConfig, "ASSAY_CELL_IDENTITY_HOME="+cellConfig)},
		{"ASSAY_CONFIG_HOME unset", envWith(baseEnv, "ASSAY_CELL_IDENTITY_HOME="+cellConfig)},
	}
	for _, dc := range denies {
		for _, act := range []struct {
			name, dir string
			env       []string
		}{
			{"activation passes", owned, dc.env},
			{"activation fails", brokenActivation, envWith(dc.env, "CLAUDE_PROJECT_DIR="+brokenActivation)},
		} {
			t.Run("deny: "+dc.name+", "+act.name, func(t *testing.T) {
				for _, in := range [][]byte{ordinary, callout, payload("Read", filepath.Join(owned, "x")), []byte("{")} {
					stdout, stderr, code := hookBytes(t, bin, act.dir, act.env, in)
					if code != 0 {
						t.Fatalf("exit %d (want exactly 0 with a deny) stdout %q stderr %s", code, stdout, stderr)
					}
					d, reason := decode(t, stdout)
					if d != "deny" || !strings.HasPrefix(reason, "refused: cell identity home") {
						t.Fatalf("decision %q reason %q (want a deny beginning with the refusal) stderr %s", d, reason, stderr)
					}
				}
			})
		}
	}

	t.Run("marker unset: decisions are today's", func(t *testing.T) {
		// Operator roster, operator callout, and the activation path as before.
		stdout, stderr, code := hookBytes(t, bin, owned, baseEnv, ordinary)
		if code != 0 || len(stdout) != 0 {
			t.Fatalf("ordinary write: exit %d stdout %q stderr %s", code, stdout, stderr)
		}
		stdout, _, code = hookBytes(t, bin, owned, baseEnv, payload("Write", filepath.Join(shared, "new")))
		if d, _ := decode(t, stdout); code != 0 || d != "deny" {
			t.Fatalf("shared write: exit %d decision %q", code, d)
		}
		stdout, stderr, code = hookBytes(t, bin, owned, baseEnv, callout)
		if d, reason := decode(t, stdout); code != 0 || d != "deny" || !strings.Contains(reason, "operator-roster-callout") {
			t.Fatalf("operator callout: exit %d decision %q reason %q stderr %s", code, d, reason, stderr)
		}
		stdout, stderr, code = hookBytes(t, bin, brokenActivation, envWith(baseEnv, "CLAUDE_PROJECT_DIR="+brokenActivation), []byte("{"))
		if code != 6 || len(stdout) != 0 || !strings.Contains(string(stderr), "could-not-check") {
			t.Fatalf("unset marker activation path changed: %d %q %s", code, stdout, stderr)
		}
	})
}
