package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pg27Descriptor = "Verification-Table: delivery=" + pg27Delivery + " base=" + pg27Original + " original=" + pg27Original +
	"\nAcceptance-Transition: link=1 amendment=" + pg27Link1 + " approval=https://github.com/medici-finance/assay/issues/9395#issuecomment-7875177664" +
	"\nAcceptance-Transition: link=2 amendment=" + pg27Link2 + " approval=https://github.com/medici-finance/assay/issues/9395#issuecomment-7894856636" +
	"\nAcceptance-Transition: link=3 amendment=" + pg27Link3 + " approval=https://github.com/medici-finance/assay/issues/9395#issuecomment-8012554962"

// pg27Fixture is a synthetic pinned comparison after a base run. Row 9 has
// exit 127 and no log, because the script is absent. Row 10a has exit 2 with
// the delivery refusal. Every other row is red with a retained log. Rows 3
// and 6 carry link 3's Command cells: at the real base the overlay build
// fails first, so they exit non-zero under the generic rule. Static data only.
func pg27Fixture(t *testing.T) (hostBaseline, map[string]failFirst, map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", pg27Brief))
	if err != nil {
		t.Fatal(err)
	}
	table, _ := briefSectionsOf(string(raw))
	if acceptanceSHA([]byte(table)) != pg27VerifySHA {
		t.Fatal("unexpected table revision")
	}
	check, err := json.Marshal(map[string]any{"Binding": map[string]any{"Version": 1, "Brief": pg27Brief, "Source": strings.Repeat("b", 40), "Repo": "medici-finance/assay", "Tier": "strong"}})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "base")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	logs := &baseOutputLog{dir: root, rows: map[string]baseOutputRecord{}}
	ff, risky := map[string]failFirst{}, map[string]bool{}
	rows, _ := numberedVerifyRows(table)
	for _, r := range rows {
		risky[r.ID] = true
		if r.ID == "9" {
			ff[r.ID] = failFirst{Base: ffShort(pg27Parent), State: baseUnproven, Exit: 127}
			continue
		}
		out, exit := "base output\n", 1
		if r.ID == "10a" {
			out, exit = pg27Refusal+"\n", 2
		}
		name := fmt.Sprintf("row-%06d.log", len(logs.rows)+1)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
		digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(out)))
		logs.rows[r.ID] = baseOutputRecord{name: name, digest: digest}
		ff[r.ID] = failFirst{Base: ffShort(pg27Parent), State: baseRed, Exit: exit, OutputDigest: digest, LogName: name}
	}
	plan := protectedPlan{Delivery: pg27Delivery, DeliveryParent: pg27Parent, Original: pg27Original, Verify: table,
		Changes: "3=Command,6=Command,9=Command,10a=Command", Revisions: map[string]string{"3": pg27Link3, "6": pg27Link3, "9": pg27Link2, "10a": pg27Link1}}
	prevHeld := pathHeldAt
	pathHeldAt = func(_, rev, rel string) bool { return rel == pg27Script && rev == pg27Delivery }
	t.Cleanup(func() { pathHeldAt = prevHeld })
	return hostBaseline{root: dir, check: check, descriptor: pg27Descriptor + "\n", plan: plan, logs: logs}, ff, risky
}

// regression: #9468
func TestPG27PinnedExact(t *testing.T) {
	h, _, _ := pg27Fixture(t)
	if !pg27Pinned(h) {
		t.Fatal("exact desk-containers/27 comparison refused")
	}
	for name, mutate := range map[string]func(*hostBaseline){
		"repo": func(h *hostBaseline) {
			h.check = []byte(strings.Replace(string(h.check), "medici-finance/assay", "medici-finance/other", 1))
		},
		"brief": func(h *hostBaseline) { h.check = []byte(strings.Replace(string(h.check), "brief-27", "brief-28", 1)) },
		"tier":  func(h *hostBaseline) { h.check = []byte(strings.Replace(string(h.check), "strong", "any", 1)) },
		"cross": func(h *hostBaseline) {
			h.check = []byte(strings.Replace(string(h.check), `"Version":1`, `"Version":2`, 1))
		},
		"target change": func(h *hostBaseline) {
			h.check = []byte(strings.Replace(string(h.check), `"Version":1`, `"TargetChange":9469,"Version":1`, 1))
		},
		"target head": func(h *hostBaseline) {
			h.check = []byte(strings.Replace(string(h.check), `"Version":1`, `"TargetHead":"`+strings.Repeat("b", 40)+`","Version":1`, 1))
		},
		"link":     func(h *hostBaseline) { h.descriptor = strings.Replace(h.descriptor, "link=1", "link=3", 1) },
		"record":   func(h *hostBaseline) { h.descriptor = strings.Replace(h.descriptor, "7875177664", "7875177665", 1) },
		"delivery": func(h *hostBaseline) { h.plan.Delivery = pg27Link1 },
		"parent":   func(h *hostBaseline) { h.plan.DeliveryParent = pg27Original },
		"original": func(h *hostBaseline) { h.plan.Original = pg27Parent },
		"link1": func(h *hostBaseline) {
			h.plan.Revisions = map[string]string{"3": pg27Link3, "6": pg27Link3, "9": pg27Link2, "10a": pg27Link2}
		},
		"link2": func(h *hostBaseline) {
			h.plan.Revisions = map[string]string{"3": pg27Link3, "6": pg27Link3, "9": pg27Link1, "10a": pg27Link1}
		},
		"link3": func(h *hostBaseline) {
			h.plan.Revisions = map[string]string{"3": pg27Link2, "6": pg27Link3, "9": pg27Link2, "10a": pg27Link1}
		},
		"no link3": func(h *hostBaseline) {
			h.plan.Revisions = map[string]string{"9": pg27Link2, "10a": pg27Link1}
		},
		"link3 record": func(h *hostBaseline) {
			h.descriptor = strings.Replace(h.descriptor, "8012554962", "7922777931", 1)
		},
		"link3 dropped": func(h *hostBaseline) {
			h.descriptor = h.descriptor[:strings.Index(h.descriptor, "\nAcceptance-Transition: link=3")] + "\n"
		},
		"link3 sha": func(h *hostBaseline) {
			h.descriptor = strings.Replace(h.descriptor, pg27Link3, pg27Link2, 1)
		},
		"extra": func(h *hostBaseline) {
			h.plan.Revisions = map[string]string{"3": pg27Link3, "6": pg27Link3, "9": pg27Link2, "10a": pg27Link1, "8": pg27Link1}
		},
		"changes": func(h *hostBaseline) { h.plan.Changes = "9=Command,10a=Command" },
		"added":   func(h *hostBaseline) { h.plan.Added = []checkFinding{{ID: "11"}} },
		"table":   func(h *hostBaseline) { h.plan.Verify += "\n" },
	} {
		m := h
		m.plan.Revisions = map[string]string{"3": pg27Link3, "6": pg27Link3, "9": pg27Link2, "10a": pg27Link1}
		mutate(&m)
		if pg27Pinned(m) {
			t.Errorf("%s: unpinned comparison accepted", name)
		}
	}
}

// regression: #9468
func TestPG27Row9Absent(t *testing.T) {
	h, ff, risky := pg27Fixture(t)
	h.pg27Base(ff)
	if ff["9"].State != baseAbsent {
		t.Fatalf("row 9 not proven absent: %+v", ff["9"])
	}
	if err := pg27Intact(h, ff, risky); err != nil {
		t.Fatalf("pinned comparison refused: %v", err)
	}
	for name, mutate := range map[string]func(*hostBaseline, *failFirst){
		"exit":      func(_ *hostBaseline, f *failFirst) { f.Exit = 1 },
		"base":      func(_ *hostBaseline, f *failFirst) { f.Base = ffShort(pg27Original) },
		"unpinned":  func(h *hostBaseline, _ *failFirst) { h.plan.Changes = "9=Command" },
		"logged":    func(_ *hostBaseline, f *failFirst) { f.LogName = "row-000099.log" },
		"held":      func(*hostBaseline, *failFirst) { pathHeldAt = func(_, _, _ string) bool { return true } },
		"undeliver": func(*hostBaseline, *failFirst) { pathHeldAt = func(_, _, _ string) bool { return false } },
	} {
		h, ff, _ := pg27Fixture(t)
		f := ff["9"]
		mutate(&h, &f)
		ff["9"] = f
		h.pg27Base(ff)
		if ff["9"].State != baseUnproven {
			t.Errorf("%s: row 9 recorded %s", name, ff["9"].State)
		}
	}
}

// regression: #9468
func TestPG27RecheckRows(t *testing.T) {
	for name, mutate := range map[string]func(h *hostBaseline, ff map[string]failFirst, risky map[string]bool){
		"row 9 unproven": func(_ *hostBaseline, ff map[string]failFirst, _ map[string]bool) {
			f := ff["9"]
			f.State = baseUnproven
			ff["9"] = f
		},
		"row 9 now held": func(*hostBaseline, map[string]failFirst, map[string]bool) {
			pathHeldAt = func(_, _, _ string) bool { return true }
		},
		"row 9 safe": func(_ *hostBaseline, _ map[string]failFirst, risky map[string]bool) { delete(risky, "9") },
		"10a exit": func(_ *hostBaseline, ff map[string]failFirst, _ map[string]bool) {
			f := ff["10a"]
			f.Exit = 1
			ff["10a"] = f
		},
		"10a green": func(_ *hostBaseline, ff map[string]failFirst, _ map[string]bool) {
			f := ff["10a"]
			f.State = baseGreen
			ff["10a"] = f
		},
		"10a base": func(_ *hostBaseline, ff map[string]failFirst, _ map[string]bool) {
			f := ff["10a"]
			f.Base = ffShort(pg27Original)
			ff["10a"] = f
		},
		"10a padded": func(h *hostBaseline, ff map[string]failFirst, _ map[string]bool) {
			out := []byte(" " + pg27Refusal + "\n\n")
			f := ff["10a"]
			if err := os.WriteFile(filepath.Join(h.root, f.LogName), out, 0o600); err != nil {
				t.Fatal(err)
			}
			f.OutputDigest = fmt.Sprintf("sha256:%x", sha256.Sum256(out))
			ff["10a"] = f
			h.logs.rows["10a"] = baseOutputRecord{name: f.LogName, digest: f.OutputDigest}
		},
		"10a content": func(*hostBaseline, map[string]failFirst, map[string]bool) {
			// The base tree holds the delivered script, so the refusal no
			// longer speaks for content missing from the base.
			pathHeldAt = func(string, string, string) bool { return true }
		},
		"10a output": func(h *hostBaseline, ff map[string]failFirst, _ map[string]bool) {
			out := []byte("statusgen: --consumers --delivery: COULD-NOT-CHECK: delivery is not a commit in local history\n")
			f := ff["10a"]
			if err := os.WriteFile(filepath.Join(h.root, f.LogName), out, 0o600); err != nil {
				t.Fatal(err)
			}
			f.OutputDigest = fmt.Sprintf("sha256:%x", sha256.Sum256(out))
			ff["10a"] = f
			h.logs.rows["10a"] = baseOutputRecord{name: f.LogName, digest: f.OutputDigest}
		},
		"row 8 unproven": func(_ *hostBaseline, ff map[string]failFirst, _ map[string]bool) {
			ff["8"] = failFirst{Base: ffShort(pg27Parent), State: baseUnproven, Exit: 127}
		},
	} {
		h, ff, risky := pg27Fixture(t)
		h.pg27Base(ff)
		mutate(&h, ff, risky)
		if err := pg27Intact(h, ff, risky); err == nil {
			t.Errorf("%s: comparison accepted", name)
		}
	}
}

// regression: #9468
func TestPG27RecordTrim(t *testing.T) {
	if acceptanceSHA([]byte(pg27Descriptor)) != pg27RecordSHA {
		t.Fatal("the trimmed record does not hash to the pin")
	}
	if acceptanceSHA([]byte(pg27Descriptor+"\n")) == pg27RecordSHA {
		t.Fatal("the untrimmed record hashes to the pin")
	}
	h, _, _ := pg27Fixture(t)
	for _, d := range []string{pg27Descriptor, pg27Descriptor + "\n"} {
		h.descriptor = d
		if !pg27Record(d) || !pg27Pinned(h) {
			t.Errorf("record %q refused", d[len(d)-8:])
		}
	}
	for name, d := range map[string]string{
		"two LFs": pg27Descriptor + "\n\n",
		"CRLF":    pg27Descriptor + "\r\n",
		"space":   pg27Descriptor + " ",
		"link":    strings.Replace(pg27Descriptor, "link=2", "link=3", 1),
		"base":    strings.Replace(pg27Descriptor, "base="+pg27Original, "base="+pg27Parent, 1),
	} {
		h.descriptor = d
		if pg27Record(d) || pg27Pinned(h) {
			t.Errorf("%s: altered record engaged the contract", name)
		}
	}
}
