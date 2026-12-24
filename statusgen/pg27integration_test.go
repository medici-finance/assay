package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// regression: #9468
// Use the actual binary and its combined output. This also runs in a
// shallow checkout, with an ordinary two-commit history for the refusal.
func TestPG27RealConsumerOutput(t *testing.T) {
	isolateGit(t)
	bin := sharedStatusgenBinary(t)
	root, _, base, head, _, _ := ffRepo(t)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	cmd := strings.NewReplacer(pg27Delivery, head, pg27Parent, base).Replace(pg27Consumers)
	logs, err := newBaseOutputLog(root, filepath.Join(canonicalPath(t.TempDir()), "logs"))
	if err != nil {
		t.Fatal(err)
	}
	defer logs.close()
	rows := []verifyRow{{ID: "10a", Command: cmd, Expect: "exit 0"}}
	ff, err := runFailFirstBase(resolveShellPlan(), sandboxUnshare, root, base, rows, map[string]bool{"10a": true}, time.Minute, false, logs)
	if err != nil {
		t.Fatal(err)
	}
	f := ff["10a"]
	data, err := logs.dir.ReadFile(f.LogName)
	if err != nil || f.State != baseRed || f.Exit != 2 || !strings.HasPrefix(string(data), "assay-config: ") || !pg27RefusalLog(string(data)) {
		t.Fatalf("row 10a: state=%v exit=%d bytes=%d read=%v", f.State, f.Exit, len(data), err)
	}
}

// regression: #9468
func TestPG27RefusalLog(t *testing.T) {
	const echo = "assay-config: class=read source=fixture\n"
	const refusal = pg27Refusal + "\n"
	for _, bad := range []string{"", echo, echo + "warning\n" + refusal, "warning\n" + echo + refusal,
		"assay-config:missing space\n" + refusal, "assay-config: \n" + refusal, echo + pg27Refusal, echo + refusal + "\n", refusal + echo, refusal + refusal, echo + " " + refusal, echo + "other refusal\n"} {
		if pg27RefusalLog(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}

// regression: #9468
// Exercise the real merged table and all three approvals in a local clone.
// The forge responses, admission and base logs are fixtures. Never fetch
// history or run a drill. The host recheck must enforce the pinned branch.
func TestPG27PlannerAndRecheck(t *testing.T) {
	isolateGit(t)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	if err := vfGitCommand("..", "cat-file", "-e", pg27Link3+"^{commit}").Run(); err != nil {
		t.Skip("requires the full local desk-containers/27 history")
	}
	fixture := newContainerFixture(t)
	t.Setenv("DESK_LOOP", "verify-desk")
	root := canonicalPath(t.TempDir())
	src, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	vfGit(t, root, vfMailWorker, "clone", "--shared", "--no-checkout", "-q", "--", src, ".")
	vfGit(t, root, vfMailWorker, "sparse-checkout", "set", "--no-cone", "/"+pg27Brief)
	vfGit(t, root, vfMailWorker, "checkout", "-q", "--detach", pg27Link3)
	const repo = "medici-finance/assay"
	vfGit(t, root, vfMailWorker, "remote", "set-url", "origin", "https://github.com/"+repo+".git")
	vfGit(t, root, vfMailWorker, "update-ref", "refs/remotes/origin/main", pg27Link3)
	path := filepath.Join(root, pg27Brief)
	record := filepath.Join(t.TempDir(), "record")
	putFile(t, record, pg27Descriptor+"\n")
	fx := chainFixture{issue: fmt.Sprintf(`{"number":9395,"state":"open","body":%q}`, "<!-- acceptance-transition: "+pg27Brief+" -->"), extra: map[int]string{}}
	login, _ := HumanLogin("alex")
	for i, item := range []struct {
		id              int
		prev, sha, rows string
	}{
		{7875177664, pg27Delivery, pg27Link1, "10a:Command"},
		{7894856636, pg27Link1, pg27Link2, "9:CommandMarker"},
		{8012554962, pg27Link2, pg27Link3, "3:Command,6:Command"},
	} {
		payload := fmt.Sprintf("Approve acceptance-transition v2\nrepo=%s\nbrief=%s\ndelivery=%s\nbase=%s\noriginal=%s\nlink=%d\npredecessor=%s\namendment=%s\nrows=%s", repo, pg27Brief, pg27Delivery, pg27Original, pg27Original, i+1, item.prev, item.sha, item.rows)
		reply := rlCommentJSONWith(login, "User", repo, 9395, payload, rlPosted, rlPosted)
		fx.extra[item.id] = strings.ReplaceAll(reply, fmt.Sprint(rlComment), fmt.Sprint(item.id))
	}
	fx.bind(t)
	resetReadMemo()
	defer resetReadMemo()
	verify, evidence, err := briefSections(path)
	if err != nil {
		t.Fatal(err)
	}
	p, desc, transition, why := planAcceptanceRecord(path, verify, evidence, record)
	if why != "" || !transition {
		t.Fatal("real approval chain refused: " + why)
	}
	putFile(t, fixture.check, strings.Replace(checkJSON(1, fixtureRun, pg27Link3, pg27Brief, "m"), "example-org/one", repo, 1))
	line, _, _, staging, check, err := verifierAdmission(root, pg27Brief)
	if err != nil {
		t.Fatal(err)
	}
	realPathHeld := pathHeldAt
	h, ff, risky := pg27Fixture(t)
	pathHeldAt = realPathHeld
	h.root, h.path, h.named, h.staging = root, path, pg27Brief, staging
	h.record, h.descriptor, h.plan, h.line, h.check = record, desc, p, line, check
	h.pg27Base(ff)
	if err := h.recheck(ff, risky); err != nil {
		t.Fatal(err)
	}
	fx.extra[8012554962] = strings.Replace(fx.extra[8012554962], "6:Command\"", "6:Command\\n\"", 1)
	if err := h.recheck(ff, risky); err == nil || !strings.Contains(err.Error(), "link 3") {
		t.Fatalf("malformed approval must refuse at link 3: %v", err)
	}
}
