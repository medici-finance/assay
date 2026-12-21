package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// sharedRecordsBrief declares its own deliverable, one record path it plans (absent
// at Source), and the shared verify-outcome record directory, both as a literal
// directory and as a glob over its records.
const sharedRecordsBrief = "## Context\nfiles:\n- `foo/bar.go`\n- `" + plannedRecord + "`\n- `docs/streams/verify-outcomes/`\n- `docs/streams/verify-outcomes/*/*.json`\n"

const (
	sourceRecord  = "docs/streams/verify-outcomes/other-stream/03-20261201T000000Z-0123456789ab.json"
	foreignRecord = "docs/streams/verify-outcomes/other-stream/04-20261202T000000Z-123456789abc.json"
	newStreamRec  = "docs/streams/verify-outcomes/new-stream/01-20261202T000000Z-23456789abcd.json"
	ownRecord     = "docs/streams/verify-outcomes/example-stream/14-20261202T000000Z-3456789abcde.json"
	plannedRecord = "docs/streams/verify-outcomes/other-stream/05-20261203T000000Z-456789abcdef.json"
)

// sharedRecordsSource commits the observed Source: the brief, its deliverable and
// one record another brief landed earlier. It returns the admitted receipt.
func sharedRecordsSource(t *testing.T, root string) deskkit.VerifierReceipt {
	t.Helper()
	rvGitIn(t, root, "init", "-q", "-b", "main")
	rvWriteAndAdd(t, root, receiptBriefPath, sharedRecordsBrief)
	rvWriteAndAdd(t, root, "foo/bar.go", "observed failure")
	rvWriteAndAdd(t, root, "docs/streams/verify-outcomes/README.md", "register")
	rvWriteAndAdd(t, root, sourceRecord, "{}")
	rvGitIn(t, root, "commit", "-qm", "observed source")
	return deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Brief: receiptBriefPath, Source: rvGitIn(t, root, "rev-parse", "HEAD")}}
}

// Another brief's outcome record landing in a declared shared record directory
// between Source and Evidence is not a change to this brief's deliverables.
// regression: #9439
func TestUnrelatedRecordAccepted(t *testing.T) {
	root := t.TempDir()
	receipt := sharedRecordsSource(t, root)
	rvWriteAndAdd(t, root, foreignRecord, "{}")
	rvWriteAndAdd(t, root, newStreamRec, "{}")
	rvWriteAndAdd(t, root, receiptBriefPath, sharedRecordsBrief+"\n## Evidence\nlanded\n")
	rvGitIn(t, root, "commit", "-qm", "unrelated records land, then Evidence")
	if err := validateOutcomeInputShape(root, receipt, rvGitIn(t, root, "rev-parse", "HEAD")); err != nil {
		t.Fatalf("unrelated record refused the outcome: %v", err)
	}
}

// Every change that is this brief's own still needs a fresh admission: a declared
// file's kind (including a declared record path appearing), a record already
// observed at Source, this brief's own record, and a non-record member of the
// shared directory.
// regression: #9439
func TestOwnShapeChangeRefused(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(t *testing.T, root string)
	}{
		{"file-becomes-dir", func(t *testing.T, root string) {
			rvGitIn(t, root, "rm", "-q", "foo/bar.go")
			rvWriteAndAdd(t, root, "foo/bar.go/inner.go", "now a directory")
		}},
		{"file-goes-missing", func(t *testing.T, root string) {
			rvGitIn(t, root, "rm", "-q", "foo/bar.go")
		}},
		{"observed-record-removed", func(t *testing.T, root string) {
			rvGitIn(t, root, "rm", "-q", sourceRecord)
		}},
		{"own-record-added", func(t *testing.T, root string) {
			rvWriteAndAdd(t, root, ownRecord, "{}")
		}},
		{"declared-record-appears", func(t *testing.T, root string) {
			rvWriteAndAdd(t, root, plannedRecord, "{}")
		}},
		{"non-record-member-added", func(t *testing.T, root string) {
			rvWriteAndAdd(t, root, "docs/streams/verify-outcomes/other-stream/notes.md", "not a record")
		}},
		{"unnamed-json-added", func(t *testing.T, root string) {
			rvWriteAndAdd(t, root, "docs/streams/verify-outcomes/other-stream/extra.json", "{}")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			receipt := sharedRecordsSource(t, root)
			tc.mutate(t, root)
			rvGitIn(t, root, "commit", "-qm", tc.name)
			err := validateOutcomeInputShape(root, receipt, rvGitIn(t, root, "rev-parse", "HEAD"))
			if deskkit.ExitCodeOf(err) != deskkit.ExitRefused || !strings.Contains(err.Error(), "fresh independent verification") {
				t.Fatalf("%s reused the old admission: %v", tc.name, err)
			}
		})
	}
}
