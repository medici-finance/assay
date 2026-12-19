package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Build a genuine two-parent delivery and five mainline edits, then the
// declaration record and final command. No coordinates come from the host.
func controlHistoryFixture(t *testing.T) (adoptE2E, controlPins) {
	t.Helper()
	return scriptedControls(t, false)
}
func scriptedControls(t *testing.T, withInputs bool) (adoptE2E, controlPins) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := adoptE2E{root: root, path: filepath.Join(root, adoptPath)}
	git := func(args ...string) { vfGit(t, root, vfMailHuman, args...) }
	git("init", "-q")
	git("remote", "add", "origin", "https://github.com/"+adoptRepo+".git")
	putFile(t, filepath.Join(root, "README.md"), "base\n")
	vfCommit(t, root, vfMailHuman)
	parent := vfRev(t, root, "HEAD")
	if err := os.MkdirAll(filepath.Dir(e.path), 0755); err != nil {
		t.Fatal(err)
	}
	git("checkout", "-qb", "delivery")
	if withInputs {
		src, _, inputs := controlFixture(t)
		old := controlsInputs
		controlsInputs = inputs
		t.Cleanup(func() { controlsInputs = old })
		for _, in := range inputs {
			dest := filepath.Join(root, in.Path)
			if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				t.Fatal(err)
			}
			putFile(t, dest, getFile(t, filepath.Join(src, in.Path)))
		}
		putFile(t, filepath.Join(filepath.Dir(e.path), "README.md"), adoptReadme)
	}
	table := "\n| # | Class | Command | Expect |\n|---|---|---|---|\n"
	for i := 1; i <= 12; i++ {
		table += fmt.Sprintf("| %d | check:ci | `echo %d` | exit 0 |\n", i, i)
	}
	raw := adoptBriefText(strings.TrimPrefix(table, "\n"), "untouched\n")
	putFile(t, e.path, raw)
	vfCommit(t, root, vfMailHuman)
	git("checkout", "-q", "main")
	git("merge", "--no-ff", "-qm", "delivery", "delivery")
	adoptBindCoords(t, vfRev(t, root, "HEAD"), parent, vfRev(t, root, "HEAD:"+adoptPath), "")
	resetReadMemo()
	t.Cleanup(resetReadMemo)
	e.d.original = table
	e.d.pinned = strings.Replace(table, "`echo 10`", "`"+adoptAudit+"`", 1)
	e.d.final = strings.Replace(table, "`echo 10`", "`"+adoptControl+"`", 1)
	pins := controlPins{original: verifyTableSHA256(table), pinned: verifyTableSHA256(e.d.pinned)}
	for i := range pins.changes {
		if i == 3 {
			raw = strings.Replace(raw, table, e.d.pinned, 1)
		} else {
			raw += fmt.Sprintf("\nappend %d\n", i)
		}
		putFile(t, e.path, raw)
		vfCommit(t, root, vfMailHuman)
		pins.changes[i] = vfRev(t, root, "HEAD")
	}
	adoptBindCoords(t, adoptDelivery, adoptParent, adoptBlob, pins.changes[3])
	e.a.image = "sha256:" + strings.Repeat("1", 64)
	record := filepath.Join(root, adoptRecordPath)
	if err := os.MkdirAll(filepath.Dir(record), 0755); err != nil {
		t.Fatal(err)
	}
	git("checkout", "-qb", "record")
	putFile(t, record, e.d.recordText(e.a.image))
	vfCommit(t, root, vfMailHuman)
	git("checkout", "-q", "main")
	git("merge", "--no-ff", "-qm", "record", "record")
	e.a.record = vfRev(t, root, "HEAD")
	git("checkout", "-qb", "control")
	if withInputs {
		putFile(t, filepath.Join(root, controlCoordinator), "package refresh\n type Coordinator struct {\n}\n")
		putFile(t, filepath.Join(root, controlGate), "package refresh\n type Gate interface {\n}\n")
	}
	raw = strings.Replace(raw, e.d.pinned, e.d.final, 1)
	putFile(t, e.path, raw)
	vfCommit(t, root, vfMailHuman)
	git("checkout", "-q", "main")
	git("merge", "--no-ff", "-qm", "control", "control")
	e.a.control = vfRev(t, root, "HEAD")
	_, e.full = briefSectionsOf(raw)
	resetReadMemo()
	return e, pins
}

func TestAdoptControlsDefinition(t *testing.T) {
	t.Run("reverted edit", testControlHistoryRevert)
	e, pins := controlHistoryFixture(t)
	run := func(p controlPins, path, verify, full string) error {
		_, err := p.definition(path, verify, full, e.a)
		return err
	}
	if d, err := pins.definition(e.path, e.d.final, e.full, e.a); err != nil || d != e.d {
		t.Fatalf("valid five-edit history: %v", err)
	}
	if err := run(deliveredControlPins(), e.path, e.d.final, e.full); err == nil {
		t.Fatal("production accepted fixture")
	}
	crlf := strings.ReplaceAll(getFile(t, e.path), "\n", "\r\n")
	if got, _ := briefSectionsOf(crlf); got != e.d.final {
		t.Fatal("section boundaries")
	}
	for i := range pins.changes {
		p := pins
		p.changes[i] = adoptDelivery
		if run(p, e.path, e.d.final, e.full) == nil {
			t.Fatalf("bad historical edit %d", i)
		}
	}
	for _, p := range []controlPins{{pins.pinned, pins.pinned, pins.changes}, {pins.original, pins.original, pins.changes}} {
		if run(p, e.path, e.d.final, e.full) == nil {
			t.Fatal("wrong digest")
		}
	}
	for _, bad := range []string{strings.TrimSpace(e.d.final), e.d.final + "\n", e.d.pinned, strings.Replace(e.d.final, "check:ci", "check", 1), strings.Replace(e.d.final, "exit 0", "exit 1", 1)} {
		if run(pins, e.path, bad, e.full) == nil {
			t.Fatal("table drift")
		}
	}
	if run(pins, e.path+".copy", e.d.final, e.full) == nil || run(pins, e.path, e.d.final, "replaced") == nil {
		t.Fatal("wrong path or replaced evidence")
	}
	for _, kind := range []string{"delivery", "base", "blob", "pin"} {
		t.Run(kind, func(t *testing.T) {
			d, b, id, p := adoptDelivery, adoptParent, adoptBlob, adoptPin
			switch kind {
			case "delivery":
				d = e.a.control
			case "base":
				b = adoptDelivery
			case "blob":
				id = adoptParent
			case "pin":
				p = pins.changes[2]
			}
			adoptBindCoords(t, d, b, id, p)
			if run(pins, e.path, e.d.final, e.full) == nil {
				t.Fatal("bad coordinate")
			}
		})
	}
	raw := getFile(t, e.path)
	for _, bad := range []string{raw + "\n## Evidence\nanother\n", raw + "\n## Verify\n", "bad brief"} {
		if _, err := controlEvidence(bad); err == nil {
			t.Fatal("malformed Evidence accepted")
		}
	}
	putFile(t, e.path, strings.Replace(raw, "untouched\n", "untouched\r\n", 1))
	vfCommit(t, e.root, vfMailHuman)
	resetReadMemo()
	if err := run(pins, e.path, e.d.final, e.full); err == nil || !strings.Contains(err.Error(), "Evidence bytes changed") {
		t.Fatalf("changed Evidence bytes escaped replay: %v", err)
	}
}

func testControlHistoryRevert(t *testing.T) {
	e, pins := controlHistoryFixture(t)
	raw := getFile(t, e.path)
	// The final file is identical. A reader comparing endpoints would miss this.
	putFile(t, e.path, strings.Replace(raw, "exit 0", "exit 2", 1))
	vfCommit(t, e.root, vfMailHuman)
	putFile(t, e.path, raw)
	vfCommit(t, e.root, vfMailHuman)
	resetReadMemo()
	if _, err := pins.definition(e.path, e.d.final, e.full, e.a); err == nil || !strings.Contains(err.Error(), "unexpected table change") {
		t.Fatalf("revert escaped replay: %v", err)
	}
}

func controlsFixture(t *testing.T) (controlsRecord, adoptDefinition) {
	a, d := adoptFixture(t)
	return controlsRecord{a, strings.Repeat("d", 40), "30/60", strings.Repeat("e", 40), "40/70", "sha256:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("b", 64), "sha256:" + strings.Repeat("d", 64), rlURL(adoptRepo, rlIssue, rlComment+3)}, d
}

func controlsForge(a controlsRecord, d adoptDefinition, blob string) map[string]fakeResp {
	replies := adoptForge(a.adoptRecord, d)
	when := "2026-01-09T00:00:00Z"
	s := rlCommentJSONWith(rlHuman, "User", adoptRepo, rlIssue, a.payload(d, blob), when, when)
	replies[fmt.Sprintf("/comments/%d", rlComment+3)] = fakeResp{200, strings.Replace(s, strconv.Itoa(rlComment), strconv.Itoa(rlComment+3), 2)}
	return replies
}

func TestAdoptControlsAuthority(t *testing.T) {
	a, d := controlsFixture(t)
	blob := strings.Repeat("1", 40)
	if got, err := parseControls(a.line()); err != nil || got != a {
		t.Fatalf("descriptor: %v", err)
	}
	dates := [4]time.Time{adoptDate(1), adoptDate(5), adoptDate(4), adoptDate(7)}
	resolve := func(replies map[string]fakeResp) error {
		_, err := controlsRulings(newFakeClient(&fakeDoer{responses: replies}), rlLogins, a, d, blob, dates)
		return err
	}
	if err := resolve(controlsForge(a, d, blob)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		id := fmt.Sprintf("/comments/%d", rlComment+i)
		for _, mode := range []string{"missing", "edited", "withdrawn", "stale", "image", "bot", "reordered", "duplicate", "wrong-url", "oversized"} {
			t.Run(fmt.Sprintf("%d/%s", i, mode), func(t *testing.T) {
				f := controlsForge(a, d, blob)
				resp := f[id]
				var c map[string]any
				if err := json.Unmarshal([]byte(resp.body), &c); err != nil {
					t.Fatal(err)
				}
				switch mode {
				case "missing":
					delete(f, id)
				case "withdrawn":
					c["body"] = "withdrawn"
				case "edited":
					c["updated_at"] = "2026-01-12T00:00:00Z"
				case "stale":
					c["created_at"], c["updated_at"] = "2025-01-01T00:00:00Z", "2025-01-01T00:00:00Z"
				case "reordered":
					c["created_at"], c["updated_at"] = "2026-01-05T00:00:00Z", "2026-01-05T00:00:00Z"
					if i == 1 {
						c["created_at"], c["updated_at"] = "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"
					}
				case "duplicate":
					c["id"] = rlComment + (i+1)%4
				case "wrong-url":
					c["html_url"] = fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", adoptRepo, rlIssue+1, rlComment+i)
				case "image":
					c["body"] = strings.Replace(c["body"].(string), a.image, a.release, 1)
				case "bot":
					c["user"].(map[string]any)["type"] = "Bot"
				}
				if mode != "missing" {
					raw, err := json.Marshal(c)
					if err != nil {
						t.Fatal(err)
					}
					resp.body = string(raw)
					if mode == "oversized" {
						resp.body += strings.Repeat(" ", controlsCommentLimit+1-len(resp.body))
					}
					f[id] = resp
				}
				if resolve(f) == nil {
					t.Fatal("accepted invalid approval")
				}
			})
		}
	}
	for _, s := range []string{a.line() + " ", strings.Replace(a.line(), a.fourth, a.approvals[1], 1), strings.Replace(a.line(), a.manifestReview, a.review, 1), strings.ReplaceAll(a.line(), adoptRepo, "other/repo")} {
		if _, err := parseControls(s); err == nil {
			t.Fatal("accepted invalid descriptor")
		}
	}
}
