package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An admitted verifier gets no answer from the test database of this machine (DR-verifyrun-pg-lane, D3).
// Whoever needs no admission still runs such a check here, and any other service still answers.
func TestTheTestDatabaseOfAnAdmittedRunStandsInAPod(t *testing.T) {
	r := newRepo(t)
	path := "docs/streams/alpha/brief-01-one.md"
	r.write(path, strings.Replace(r.read(path), "checks:\n", `checks:
  - {id: db, class: service, env: "service:disposable-postgres:ASSAY_TEST_POSTGRES_DSN", run: "test -n \"$ASSAY_TEST_POSTGRES_DSN\"", expect: [{kind: exit, value: "0"}]}
`, 1))
	at := r.commit(worker, "ask for it")
	jobRoster(t)
	r.identity(checker)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(filepath.ListSeparator)+os.Getenv("PATH"))
	repo{T: t, dir: bin}.write("deskdispatch", fmt.Sprintf("#!/bin/sh\necho '{\"Issue\":7,\"Binding\":{\"Version\":1,\"Run\":\"r\",\"Source\":%q,\"Model\":\"m\",\"Tier\":\"any\",\"Brief\":%q}}'\n", at, path))
	if err := os.Chmod(filepath.Join(bin, "deskdispatch"), 0o755); err != nil { //nolint:gosec // it is a program
		t.Fatal(err)
	}
	t.Setenv("ASSAY_SERVICE_TARGET", "disposable-postgres")
	for loop, want := range map[string]string{"DESK_LOOP=verify": "db: held needs disposable-postgres, which for an admitted verifier stands only in a pod", "DESK_LOOP=worker": "db: pass"} {
		_, out, errs := r.runIn([]string{loop, "ASSAY_TEST_POSTGRES_DSN=here"}, "verifyrun", "alpha/01", "--sandbox", "none", "--grant", "ASSAY_TEST_POSTGRES_DSN", "--dry-run")
		if !strings.Contains(out+errs, want) {
			t.Errorf("%s: %s%s", loop, out, errs)
		}
	}
}
