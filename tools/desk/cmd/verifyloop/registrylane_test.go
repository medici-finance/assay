package main

// registrylane_test.go — FAIL-FIRST coverage for #8874: a Verify row whose command needs a
// container registry (`crane`, `docker pull`, `docker push`, `docker login`, a registry digest
// read) cannot run offline, so it must derive the `online` lane. Before the fix
// onlineLanePhrases listed only cluster and pod-lane wording, so such rows were treated as
// offline-runnable and the brief kept being re-dispatched. A container runtime alone is not
// network access: `docker run --network none` on a locally built image runs offline, so a bare
// `docker run` row stays offline-runnable.

import "testing"

// registryRows are Verify Command cells that each need a container registry.
var registryRows = []string{
	"`crane digest ghcr.io/example/app:v1`",
	"`docker pull ghcr.io/example/app:v1`",
	"`docker push ghcr.io/example/app:v1`",
	"`docker login ghcr.io` then read the tag list",
	"read the image digest from the registry and compare it with the pin",
	"`skopeo inspect` the registry digest for `example/app:v1`",
	"compare the registry manifest for `example/app:v1` with the pin",
}

// regression: #8874
func TestRegLane_RowOnline(t *testing.T) {
	for _, cell := range registryRows {
		if got := deriveOnlineLane(cell); got != "online" {
			t.Errorf("deriveOnlineLane(%q) = %q; want online", cell, got)
		}
	}
}

// regression: #8874
func TestRegLane_BriefBuckets(t *testing.T) {
	rows := ""
	for i, cell := range registryRows {
		rows += "| " + string(rune('1'+i)) + " | " + cell + " | matches |\n"
	}
	disp, reason := classifyFixture(t, fixtureBrief("", rows))
	if disp != dispAwaitingOnlineLane {
		t.Fatalf("all-registry brief classified %v (%q); want awaiting-online-lane", disp, reason)
	}
	if reason != "online" {
		t.Fatalf("awaiting-online-lane reason = %q; want online", reason)
	}
}

// offlineRows are Verify Command cells that an offline verifier can run: registry prose, a
// local container run with the network off, and words that merely start with a docker phrase.
var offlineRows = []string{
	"`grep -n 'example' docs/registry.md` — the plugin registry lists the entry",
	"check the registry file names every skill",
	"`git diff --exit-code Dockerfile` — no docker change; the crane-free build stays offline",
	"`docker run --rm --network none example/app:dev --version`",
	"`docker run --rm --pull never example/app:dev --version`",
	"no docker runtime is needed for this row",
	"the docker pullthrough cache config parses",
	"the count of docker logins in the audit log is 0",
}

// regression: F-docker-run-overbroad
func TestRegLane_ProseOffline(t *testing.T) {
	for _, cell := range offlineRows {
		if got := deriveOnlineLane(cell); got != "" {
			t.Errorf("deriveOnlineLane(%q) = %q; want offline (empty)", cell, got)
		}
	}
	rows := ""
	for i, cell := range offlineRows {
		rows += "| " + string(rune('1'+i)) + " | " + cell + " | ok |\n"
	}
	if disp, reason := classifyFixture(t, fixtureBrief("", rows)); disp != dispDispatch {
		t.Fatalf("offline-rows brief classified %v (%q); want dispatch", disp, reason)
	}
}
