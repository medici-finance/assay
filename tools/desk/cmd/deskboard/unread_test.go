package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A queue that is empty because the merged pull requests were not read is not an empty queue.
func TestDispatchSaysTheForgeWasNotRead(t *testing.T) {
	exec := func(args ...string) (int, string, string) {
		var out, said strings.Builder
		return run(args, &out, &said), out.String(), said.String()
	}
	installFlowShim(t)
	root := makeRoot(t, "toolkit", true)
	t.Setenv(deskkit.RootsEnv, "medici-finance/assay="+root)
	queue := func(answer string) {
		if err := os.WriteFile(filepath.Join(root, "rows.json"), []byte(answer), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	queue(`{"rows":[],"claimsKnown":true,"mergesReason":"no route to host"}`)
	n, out, said := exec("dispatch")
	var rep dispatchReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("no report: %v\n%s", err, said)
	}
	if n != deskkit.ExitUnverifiable || len(rep.MergesUnread) != 1 || rep.MergesUnread[0].Reason != "no route to host" || !strings.Contains(said, "could not read the forge") {
		t.Errorf("exit %d, %+v, %q", n, rep.MergesUnread, said)
	}
	n, out, _ = exec("dispatch", "--table")
	if n != deskkit.ExitUnverifiable || !strings.Contains(out, "could not read the forge (no route to host)") || strings.Contains(out, "read successfully") {
		t.Errorf("exit %d:\n%s", n, out)
	}

	queue(`{"rows":[],"claimsKnown":true}`)
	if n, out, _ = exec("dispatch", "--table"); n != 0 || !strings.Contains(out, "read successfully") {
		t.Errorf("an empty queue: exit %d:\n%s", n, out)
	}
}
