package board

import "strings"

// A run under `--acceptance-record` runs the Verify table as an immutable commit fixed it, and says so above its own.

// fixedTable is the table such a run stands on; its zero value is a run of the brief's own table.
type fixedTable struct {
	record  string // the coordinates, as given
	changed bool   // the record tells of approved changes to the table
	changes string
	plan    acceptancePlan
	extra   map[string]bool // rows added since, which count for nothing
}

func (t fixedTable) rows(verify string) []VerifyRow {
	if t.record == "" {
		return compileRows(verify)
	}
	rows := compileRows(t.plan.Verify)
	for _, r := range compileRows(verify) {
		if t.extra[r.ID] {
			rows = append(rows, r)
		}
	}
	return rows
}

func (t fixedTable) scope() string {
	if t.record == "" {
		return "the Verify table"
	}
	return "the protected run set (original plus author-added rows)"
}

func (t fixedTable) added(id string) bool { return t.extra[id] }

// head goes before the witness table.
func (t fixedTable) head() string {
	if t.record == "" {
		return ""
	}
	head := strings.TrimSpace(t.record) + "\n\n"
	if t.changes != "" {
		head = "Acceptance-Changes: " + t.changes + "\n" + head
	}
	return head
}

func (r *verifyRun) protect() error {
	if r.record != "" {
		gap("verifyrun --acceptance-record")
	}
	return nil
}

func adoptionFile(string) bool { gap("adoption records"); return false }

func (r *verifyRun) hostStep() int     { gap("verifyrun --open-bracket and --close-bracket"); return 2 }
func (r *verifyRun) runInHarness() int { gap("verifyrun --in-container"); return 2 }

func (v *View) audited(bf *BriefFile) (acceptancePlan, string) { return v.acceptance(bf) }
