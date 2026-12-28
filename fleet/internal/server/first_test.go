package server

import (
	"os"
	"strings"
	"testing"
)

// The two jobs that SETUP.md gives for a first run are taken as they stand: the first only checks, the second is built.
func TestFirstJobsAreTaken(t *testing.T) {
	f := setup(t, 0, "build", Config{OperatorToken: "op"})
	for name, state := range map[string]string{"check": "ready", "build": "queued"} {
		b, err := os.ReadFile("../../deploy/test/first/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if code, out := f.do(t.Context(), "POST", "/api/jobs", "op", strings.NewReader(string(b))); code != 200 || !strings.Contains(out, `"added":1`) {
			t.Errorf("%s: %d %s", name, code, out)
		}
		var got, gate string
		if err := f.db.QueryRow(t.Context(), `SELECT state, gate FROM jobs WHERE built=$1`, name == "check").Scan(&got, &gate); err != nil || got != state || gate != "human" {
			t.Errorf("%s: %q %q %v", name, got, gate, err)
		}
	}
}
