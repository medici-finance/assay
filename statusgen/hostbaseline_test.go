package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the actual CLI on local Git history and synthetic admission and approval.
func hostComparison(t *testing.T, pattern string) (transitionFixture, []string, string) {
	t.Helper()
	isolateGit(t)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	c := newContainerFixture(t)
	f := contextFixture(t, nil, func(stage, body string) string {
		switch stage {
		case "original":
			body = strings.Replace(body, "`true`", "`grep -q '"+pattern+"' "+vfBriefRel+"`", 1)
		case "delivery":
			body = strings.Replace(body, "## Verify", "live delivery\n\n## Verify", 1)
			body = strings.Replace(body, "| 3 | `printf supplemental` | exit 0 |\n", "", 1)
		}
		return body
	})
	vfGit(t, f.root, vfMailVerifier, "config", "user.name", vfRunner)
	vfGit(t, f.root, vfMailVerifier, "config", "user.email", vfMailVerifier)
	vfGit(t, f.root, vfMailVerifier, "update-ref", "refs/remotes/origin/main", f.amendment)
	putFile(t, c.check, strings.Replace(checkJSON(1, fixtureRun, f.amendment, vfBriefRel, "m"), "example-org/one", rlRepo, 1))
	t.Setenv("DESK_LOOP", "verify-desk")
	record := filepath.Join(t.TempDir(), "record")
	putFile(t, record, f.descriptor+"\n")
	log := filepath.Join(canonicalPath(t.TempDir()), "base")
	return f, []string{"--root", f.root, "--brief", f.path, "--acceptance-record", record, "--acceptance-forge", "--fail-first", "--delivering-commit", f.delivery, "--base", f.base, "--base-log", log}, log
}

// regression: #9386
func TestProtectedHostBaseline(t *testing.T) {
	f, args, log := hostComparison(t, "^live delivery$")
	result, diag := captureVerifyrunOut(t, args)
	if result.code != 0 {
		t.Fatalf("exit %d: %s", result.code, diag)
	}
	body := getFile(t, f.path)
	for _, want := range []string{f.history, f.descriptor, "base=" + ffShort(f.base) + " red", "delivering=" + ffShort(f.delivery), "output=sha256:", "log=row-000001.log", "sh check.sh --no-pull", "head=" + f.amendment} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if _, err := os.Stat(filepath.Join(log, "row-000001.log")); err != nil {
		t.Fatal(err)
	}
}

func TestProtectedHostBaselineRefusals(t *testing.T) {
	f, args, log := hostComparison(t, "^live delivery$")
	before := getFile(t, f.path)
	for _, tc := range []struct{ name, flag, value, want string }{
		{"partial", "--rows", "1", "complete approved transition"},
		{"wrong delivery", "--delivering-commit", f.amendment, "exact first parent"},
		{"wrong base", "--base", f.delivery, "exact first parent"},
		{"no logs", "--base-log", "", "--base-log"},
		{"log in checkout", "--base-log", filepath.Join(f.root, "logs"), "--base-log"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := append([]string{}, args...)
			a = append(a, tc.flag, tc.value)
			result, diag := captureVerifyrunOut(t, a)
			if result.code == 0 || !strings.Contains(diag, tc.want) {
				t.Fatalf("exit %d: %s", result.code, diag)
			}
			if _, err := os.Stat(log); !os.IsNotExist(err) || getFile(t, f.path) != before {
				t.Fatal("run produced evidence")
			}
		})
	}
	check := os.Getenv("FAKE_DD_RECEIPT")
	raw := getFile(t, check)
	for _, pair := range [][2]string{{f.amendment, f.delivery}, {rlRepo, "example-org/wrong"}, {vfBriefRel, "other.md"}, {"strong", "weak"}} {
		if err := hostBaselineSource(f.root, f.path, []byte(strings.Replace(raw, pair[0], pair[1], 1))); err == nil {
			t.Errorf("accepted changed %s", pair[0])
		}
	}
	putFile(t, filepath.Join(f.root, "untracked"), "dirty")
	if err := hostBaselineSource(f.root, f.path, []byte(raw)); err == nil {
		t.Error("accepted dirty source")
	}
}

func TestProtectedHostBaselineBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name string
		read int
		want string
	}{
		{"removed log directory", 3, "baseline log directory"},
		{"approval lost after base", 2, "plan or approval changed"},
		{"approval lost after head", 3, "plan or approval changed"},
		{"changed output", 3, "baseline output changed"},
		{"missing output", 3, "lost its private baseline log"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, args, log := hostComparison(t, "^live delivery$")
			before := getFile(t, f.path)
			original := transitionClient
			reads := 0
			refused := (&rlForge{commentStatus: 404, issueStatus: 404}).client(t)
			transitionClient = func() *ghClient {
				reads++
				if reads == tc.read {
					file := filepath.Join(log, "row-000001.log")
					switch tc.name {
					case "removed log directory":
						if err := os.Rename(log, log+"-moved"); err != nil {
							t.Fatal(err)
						}
					case "changed output":
						putFile(t, file, "changed")
					case "missing output":
						if err := os.Remove(file); err != nil {
							t.Fatal(err)
						}
					default:
						return refused
					}
				}
				return original()
			}
			result, diag := captureVerifyrunOut(t, args)
			if result.code != verifyrunExitCouldNot || !strings.Contains(diag, tc.want) || getFile(t, f.path) != before {
				t.Fatalf("exit %d after %d reads: %s", result.code, reads, diag)
			}
		})
	}
}

func TestProtectedHostBaselineGreen(t *testing.T) {
	_, args, _ := hostComparison(t, "live")
	result, diag := captureVerifyrunOut(t, args)
	if result.code != verifyrunExitFail || !strings.Contains(diag, "non-discriminating") {
		t.Fatalf("exit %d: %s", result.code, diag)
	}
}

func TestProtectedHostBaselineTable(t *testing.T) {
	p := protectedPlan{Delivery: strings.Repeat("a", 40), DeliveryParent: strings.Repeat("b", 40), Verify: vfVerify}
	rows, n := numberedVerifyRows(p.Verify)
	if err := hostBaselinePlan(p, p.Delivery, p.DeliveryParent, rows, n); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*verifyRow){
		func(r *verifyRow) { r.ID = rows[0].ID },
		func(r *verifyRow) { r.CommandCell = "`cmd: echo one` and `cmd: echo two`" },
		func(r *verifyRow) { r.Command = "" },
		func(r *verifyRow) { r.Class = classCheckCluster },
	} {
		changed := append([]verifyRow{}, rows...)
		edit(&changed[1])
		if err := hostBaselinePlan(p, p.Delivery, p.DeliveryParent, changed, n); err == nil {
			t.Errorf("accepted %+v", changed[1])
		}
	}
}
