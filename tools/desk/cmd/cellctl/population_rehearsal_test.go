package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Proposal #5502. This test-only decoder deliberately accepts a small fixture
// vocabulary. No shipped reader accepts the new key as a population contract.
const rehearsalVar = "DESK_POPULATION_V1"
const rehearsalConfig = rehearsalVar + "=w1:worker-desk:local:running:1,w2:worker-desk:remote:running:1,r1:review-desk:local:paused:-,r2:review-desk:remote:running:-,r3:review-desk:local:running:-,v1:verify-desk:local:stopped:-"

type rehearsalEntry struct {
	role, profile, state string
	limit                int
}

func rehearsalRead(raw string) (map[string]rehearsalEntry, error) {
	env := &Env{vals: map[string]string{}, set: map[string]bool{}}
	lines := strings.Split(raw, "\n")
	seen := map[string]bool{}
	// Reject duplicate declarations and substitutions before values can expand.
	_, err := overlayEnvLines(runtime.GOOS, env, []byte(raw), layerCellEnv, func(n int, k string) error {
		if k != "ROLES" && k != rehearsalVar {
			return fmt.Errorf("unsupported fixture key on line %d", n)
		}
		if len(seen) > 0 || strings.ContainsAny(lines[n-1], "$`;+\\") {
			return fmt.Errorf("ambiguous or indirect population")
		}
		seen[k] = true
		return nil
	}, false)
	if err != nil {
		return nil, err
	}
	out := map[string]rehearsalEntry{}
	if seen["ROLES"] {
		for _, role := range normalizeRoles(strings.Fields(env.Get("ROLES"))) {
			if !slices.Contains(knownRoles, role) {
				return nil, fmt.Errorf("unknown legacy role")
			}
			out[role] = rehearsalEntry{role, "local", "running", 0}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("empty roles")
		}
		return out, nil
	}
	if !seen[rehearsalVar] || strings.TrimSpace(raw) != rehearsalVar+"="+env.Get(rehearsalVar) {
		return nil, fmt.Errorf("expected one literal V1 assignment")
	}
	valid := regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$")
	roles := map[string]bool{}
	for _, record := range strings.Split(env.Get(rehearsalVar), ",") {
		f := strings.Split(record, ":")
		if len(f) != 5 || !valid.MatchString(f[0]) || !slices.Contains(knownRoles, f[1]) {
			return nil, fmt.Errorf("invalid entry")
		}
		key, role := f[0], f[1]
		if _, dup := out[key]; dup || (roles[role] && role != "worker-desk" && role != "review-desk") {
			return nil, fmt.Errorf("duplicate key or singleton")
		}
		if (f[2] != "local" && f[2] != "remote") || !slices.Contains([]string{"running", "paused", "stopped"}, f[3]) {
			return nil, fmt.Errorf("unknown profile or state")
		}
		limit := 0
		if f[4] != "-" {
			limit, err = strconv.Atoi(f[4])
			if err != nil || limit < 1 || limit > 65535 || strconv.Itoa(limit) != f[4] {
				return nil, fmt.Errorf("invalid target")
			}
		}
		roles[role] = true
		out[key] = rehearsalEntry{role, f[2], f[3], limit}
	}
	return out, nil
}

func TestPopulationMigrationPreview(t *testing.T) {
	legacy := "ROLES=\"worker-desk pr-review-desk review-desk verify-desk\""
	old, err := rehearsalRead(legacy)
	if err != nil || len(old) != 3 || old["review-desk"].role != "review-desk" {
		t.Fatal(old, err)
	}
	t.Log("Legacy alias and canonical review role folded into one binding. Three distinct roles.")
	next, err := rehearsalRead(rehearsalConfig)
	if err != nil || len(next) != 6 || next["w2"].profile != "remote" || next["w1"].limit != 1 || next["r1"].state != "paused" || next["v1"].state != "stopped" {
		t.Fatal(next, err)
	}
	// This snapshot represents operator-confirmed legacy bindings. Neither a
	// desired key nor a human name grants authority to adopt an existing desk.
	type binding struct{ id, state, claim string }
	roles := map[string]string{"w1": "worker-desk", "r1": "review-desk", "v1": "verify-desk"}
	before := map[string]binding{
		"w1": {"old-worker", "busy", "item-7"},
		"r1": {"old-review", "paused", ""},
		"v1": {"old-verify", "stopped", ""},
	}
	original := maps.Clone(before)
	plan := func(entries map[string]rehearsalEntry, revision int, capable bool) (map[string]binding, error) {
		if revision != 7 || !capable {
			return nil, fmt.Errorf("stale or incapable reader")
		}
		result := map[string]binding{}
		for key, prior := range before {
			if entry, ok := entries[key]; !ok || entry.role != old[roles[key]].role {
				return nil, fmt.Errorf("unmapped predecessor")
			}
			if prior.claim != "" {
				prior.state = "draining"
				result["prior/"+key] = prior
			} else {
				result[key] = prior
			}
		}
		for key, e := range entries {
			if _, ok := result[key]; !ok {
				result[key] = binding{"new/" + key, e.state, ""}
			}
		}
		return result, nil
	}
	got, err := plan(next, 7, true)
	if err != nil || len(got) != 7 || got["prior/w1"] != (binding{"old-worker", "draining", "item-7"}) || got["w1"] != (binding{"new/w1", "running", ""}) || got["r1"] != before["r1"] || got["v1"] != before["v1"] {
		t.Fatal(got, err)
	}
	replay, err := plan(next, 7, true)
	if err != nil || !reflect.DeepEqual(got, replay) {
		t.Fatal("unstable preview")
	}
	for _, p := range []struct {
		rev     int
		capable bool
	}{{6, true}, {7, false}} {
		if x, err := plan(next, p.rev, p.capable); err == nil || x != nil {
			t.Fatal("unsafe plan")
		}
	}
	wrong := maps.Clone(next)
	wrong["r1"] = next["w2"]
	if x, err := plan(wrong, 7, true); err == nil || x != nil {
		t.Fatal("adopted the wrong role")
	}
	delete(wrong, "r1")
	if x, err := plan(wrong, 7, true); err == nil || x != nil {
		t.Fatal("silently dropped paused desk")
	}
	if !maps.Equal(before, original) {
		t.Fatal("preview mutated original bindings")
	}
	t.Log("Preview only. Six desired entries plus draining old-worker holding item-7. Paused review and stopped verifier preserved. Stale and incompatible plans refused.")
	marker := filepath.Join(t.TempDir(), "marker")
	for _, bad := range []string{
		legacy + "\n" + rehearsalConfig, rehearsalConfig + "\n" + rehearsalConfig,
		"DESK_POPULATION_V2=x", rehearsalConfig + ",w1:worker-desk:local:running:-",
		rehearsalConfig + ",v2:verify-desk:local:running:-",
		rehearsalConfig + ",q:worker-desk:unknown:running:-",
		rehearsalConfig + ",q:worker-desk:local:running:0",
		rehearsalConfig + ",q:worker-desk:local:running:65536",
	} {
		if _, err := rehearsalRead(bad); err == nil {
			t.Fatal("bad population accepted")
		}
	}
	for _, probe := range []string{"$(touch " + marker + ")", "`touch " + marker + "`", ";touch " + marker} {
		for _, base := range []string{legacy, rehearsalConfig} {
			if _, err := rehearsalRead(base + probe); err == nil {
				t.Fatal("indirect value accepted")
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatal("unexpected marker")
			}
		}
	}
	t.Log("Mixed, duplicated, unsupported and indirect declarations refused. Marker absent.")
	// Exercise a file round-trip only on a synthetic snapshot with no live writers.
	file := filepath.Join(t.TempDir(), "cell.env")
	write := func(raw string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(legacy)
	saved, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	write(rehearsalConfig)
	env := &Env{vals: map[string]string{}, set: map[string]bool{}}
	if err := parseCellEnv(env, file); err != nil || env.Get(rehearsalVar) != strings.TrimPrefix(rehearsalConfig, rehearsalVar+"=") {
		t.Fatal("candidate did not survive cell.env reader", err)
	}
	write(string(saved))
	restored, err := os.ReadFile(file)
	if err != nil || string(restored) != legacy {
		t.Fatal("fixture restore failed", err)
	}
	t.Log("Restored original cell.env bytes in the temporary directory. No live cutover.")
}
