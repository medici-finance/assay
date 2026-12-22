package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const verifierAuthor = "assay-verifier-app[bot]"

// writeRole names the role whose credential carried the one write the verb made.
func writeRole(t *testing.T, rec *forgeRecorder) string {
	t.Helper()
	role := ""
	for _, r := range rec.requests {
		if strings.Contains(r.Auth, "fake-reviewer-") {
			t.Fatalf("%s presented the reviewer credential", r)
		}
		if r.Method == "GET" || (r.Path == "/graphql" && !strings.Contains(r.Body, "updateIssueComment")) {
			continue
		}
		if role != "" {
			t.Fatalf("more than one write: %v", rec.writes())
		}
		_, rest, _ := strings.Cut(r.Auth, "fake-")
		role, _, _ = strings.Cut(rest, "-installation-token-for-")
	}
	return role
}

func overrideRows(t *testing.T) int {
	t.Helper()
	entries, err := deskkit.LoadEntries()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if e.Tool == "desktoken" && strings.Contains(e.Detail, "cross-role override") {
			n++
		}
	}
	return n
}

// The verifier App speaks only for its own loop on its own PR; every other pairing keeps the
// worker App and its audited override.
// regression: #9515
func TestReplyIdentityPairing(t *testing.T) {
	for _, tc := range []struct {
		name, loop, author, role string
		overrides                int
	}{
		{"verifier on its own PR", "verify-desk", verifierAuthor, "verifier", 0},
		{"verifier on a worker PR", "verify-desk", "assay-worker-app[bot]", "worker", 1},
		{"verifier on a human look-alike", "verify-desk", "assay-verifier-app", "worker", 1},
		{"verifier on a reviewer PR", "verify-desk", "assay-reviewer-app[bot]", "worker", 1},
		{"worker on a verifier PR", "worker-desk", verifierAuthor, "worker", 0},
		{"intake on a verifier PR", "intake-desk", verifierAuthor, "worker", 1},
		{"reviewer on a verifier PR", "review-desk", verifierAuthor, "worker", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work := newBaseFixture(t)
			withEnv(t, work)
			t.Setenv("DESK_LOOP", tc.loop)
			t.Setenv("FAKEGH_PR_AUTHOR", tc.author)
			if rc := run([]string{"example-org/tracker", "7", "--body-file", bodyFileWith(t, "a reply")}); rc != deskkit.ExitOK {
				t.Fatalf("rc = %d, want 0", rc)
			}
			if got := writeRole(t, forgeRec(t)); got != tc.role {
				t.Errorf("posted as %q, want %q", got, tc.role)
			}
			if got := overrideRows(t); got != tc.overrides {
				t.Errorf("%d override rows, want %d", got, tc.overrides)
			}
		})
	}
}

// Under the verifier loop an identity that cannot be read is a refusal, never the worker App.
// regression: #9515
func TestReplyIdentityUnreadable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T)
	}{
		{"no PR author", func(t *testing.T) { t.Setenv("FAKEGH_PR_AUTHOR", "") }},
		{"verifier role unbound", func(t *testing.T) {
			t.Setenv("FAKEGH_PR_AUTHOR", verifierAuthor)
			home := t.TempDir()
			t.Setenv("HOME", home)
			plantFixtureRoster(t, home)
			roster := strings.Replace(fixtureRoster, "verifier=assay-verifier-app:300000005,", "", 1)
			if err := os.WriteFile(filepath.Join(home, ".config", "assay", "roster.env"), []byte(roster), 0o600); err != nil {
				t.Fatal(err)
			}
			deskkit.ReloadConfig()
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work := newBaseFixture(t)
			withEnv(t, work)
			t.Setenv("DESK_LOOP", "verify-desk")
			tc.setup(t)
			if rc := run([]string{"example-org/tracker", "7", "--body-file", bodyFileWith(t, "a reply")}); rc != deskkit.ExitUnverifiable {
				t.Errorf("rc = %d, want 6", rc)
			}
			assertNoComment(t, forgeRec(t))
		})
	}
}

// The workpad edited is the posting identity's own, not the worker's on the same PR.
// regression: #9515
func TestWorkpadVerifierIdentity(t *testing.T) {
	work := newBaseFixture(t)
	withEnv(t, work)
	t.Setenv("DESK_LOOP", "verify-desk")
	t.Setenv("FAKEGH_PR_AUTHOR", verifierAuthor)
	body := workpadBody("example@abc1234", "- a step")
	rec := forgeRec(t)
	for i, login := range []string{"assay-verifier-app", "assay-worker-app"} {
		rec.comments = append(rec.comments, map[string]any{"id": "IC_" + login, "databaseId": i + 1,
			"body": body, "isMinimized": false,
			"author": map[string]any{"login": login, "__typename": "Bot"}})
	}
	if rc := run([]string{"example-org/tracker", "7", "--workpad", "--body-file", bodyFileWith(t, body)}); rc != deskkit.ExitOK {
		t.Fatalf("rc = %d, want 0", rc)
	}
	if got := writeRole(t, rec); got != "verifier" {
		t.Errorf("edited as %q, want verifier", got)
	}
	for _, r := range rec.writes() {
		if strings.Contains(r.Body, "updateIssueComment") && !strings.Contains(r.Body, "IC_assay-verifier-app") {
			t.Errorf("edited another identity's workpad: %s", r.Body)
		}
	}
	if !rec.edited() {
		t.Error("no workpad edit")
	}
}
