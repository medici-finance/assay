package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// fragmentBrief declares one deliverable, the per-PR fragment directory, and one
// fragment by its own literal path (absent at Source).
const fragmentBrief = "## Context\nfiles:\n- `foo/bar.go`\n- `changelog/`\n- `changelog/planned.md`\n"

// fragmentSource commits the observed Source: the brief, its deliverable, the
// fragment register and one fragment already landed. It returns the receipt.
func fragmentSource(t *testing.T, root string) deskkit.VerifierReceipt {
	t.Helper()
	rvGitIn(t, root, "init", "-q", "-b", "main")
	rvWriteAndAdd(t, root, receiptBriefPath, fragmentBrief)
	rvWriteAndAdd(t, root, "foo/bar.go", "observed failure")
	rvWriteAndAdd(t, root, "changelog/README.md", "register")
	rvWriteAndAdd(t, root, "changelog/landed.md", "- landed")
	rvGitIn(t, root, "commit", "-qm", "observed source")
	return deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Brief: receiptBriefPath, Source: rvGitIn(t, root, "rev-parse", "HEAD")}}
}

// Other PRs' fragments landing in a declared changelog directory between Source
// and Evidence are not a change to this brief's deliverables.
// regression: #9442
func TestNewFragmentsAccepted(t *testing.T) {
	root := t.TempDir()
	receipt := fragmentSource(t, root)
	rvWriteAndAdd(t, root, "changelog/feat-other-1.md", "- one")
	rvWriteAndAdd(t, root, "changelog/statusgen-hold.md", "- two")
	rvWriteAndAdd(t, root, receiptBriefPath, fragmentBrief+"\n## Evidence\nlanded\n")
	rvGitIn(t, root, "commit", "-qm", "unrelated fragments land, then Evidence")
	if err := validateOutcomeInputShape(root, receipt, rvGitIn(t, root, "rev-parse", "HEAD")); err != nil {
		t.Fatalf("unrelated fragments refused the outcome: %v", err)
	}
}

// Everything that is not a new flat fragment still needs a fresh admission: a
// fragment observed at Source removed, a directly named path appearing or changing
// kind, and a new member the release aggregator would not read as a fragment.
// regression: #9442
func TestFragmentShapeRefused(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(t *testing.T, root string)
	}{
		{"observed-fragment-removed", func(t *testing.T, root string) {
			rvGitIn(t, root, "rm", "-q", "changelog/landed.md")
		}},
		{"named-fragment-appears", func(t *testing.T, root string) {
			rvWriteAndAdd(t, root, "changelog/planned.md", "- planned")
		}},
		{"named-file-becomes-dir", func(t *testing.T, root string) {
			rvGitIn(t, root, "rm", "-q", "foo/bar.go")
			rvWriteAndAdd(t, root, "foo/bar.go/inner.go", "now a directory")
		}},
		{"fragment-becomes-dir", func(t *testing.T, root string) {
			rvGitIn(t, root, "rm", "-q", "changelog/landed.md")
			rvWriteAndAdd(t, root, "changelog/landed.md/inner.md", "- nested")
		}},
		{"nested-member-added", func(t *testing.T, root string) {
			rvWriteAndAdd(t, root, "changelog/feat/x.md", "- nested")
		}},
		{"non-md-member-added", func(t *testing.T, root string) {
			rvWriteAndAdd(t, root, "changelog/notes.txt", "not a fragment")
		}},
		{"dot-member-added", func(t *testing.T, root string) {
			rvWriteAndAdd(t, root, "changelog/.hidden.md", "- hidden")
		}},
		{"symlink-fragment-added", func(t *testing.T, root string) {
			if err := os.Symlink("../foo/bar.go", filepath.Join(root, "changelog/x.md")); err != nil {
				t.Fatal(err)
			}
			rvGitIn(t, root, "add", "changelog/x.md")
		}},
		{"gitlink-fragment-added", func(t *testing.T, root string) {
			head := rvGitIn(t, root, "rev-parse", "HEAD")
			rvGitIn(t, root, "update-index", "--add", "--cacheinfo", "160000,"+head+",changelog/sub.md")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			receipt := fragmentSource(t, root)
			tc.mutate(t, root)
			rvGitIn(t, root, "commit", "-qm", tc.name)
			err := validateOutcomeInputShape(root, receipt, rvGitIn(t, root, "rev-parse", "HEAD"))
			if deskkit.ExitCodeOf(err) != deskkit.ExitRefused || !strings.Contains(err.Error(), "fresh independent verification") {
				t.Fatalf("%s reused the old admission: %v", tc.name, err)
			}
		})
	}
}

// A new register file is not a fragment, so its arrival is never hidden. The
// Source here has no register, so only the README.md exclusion can refuse it.
// regression: #9442
func TestNewRegisterRefused(t *testing.T) {
	root := t.TempDir()
	rvGitIn(t, root, "init", "-q", "-b", "main")
	rvWriteAndAdd(t, root, receiptBriefPath, "## Context\nfiles:\n- `changelog/`\n")
	rvWriteAndAdd(t, root, "changelog/landed.md", "- landed")
	rvGitIn(t, root, "commit", "-qm", "observed source")
	receipt := deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Brief: receiptBriefPath, Source: rvGitIn(t, root, "rev-parse", "HEAD")}}
	rvWriteAndAdd(t, root, "changelog/README.md", "register")
	rvGitIn(t, root, "commit", "-qm", "register added")
	err := validateOutcomeInputShape(root, receipt, rvGitIn(t, root, "rev-parse", "HEAD"))
	if deskkit.ExitCodeOf(err) != deskkit.ExitRefused || !strings.Contains(err.Error(), "fresh independent verification") {
		t.Fatalf("new register reused the old admission: %v", err)
	}
}

// Only the bare changelog directory declaration is exempt: a narrower glob over
// fragments names a family the brief owns, so a new match there is still a change,
// including when the brief also declares the whole directory.
// regression: #9442
func TestFragmentGlobRefused(t *testing.T) {
	for name, files := range map[string]string{
		"glob-only":       "files: `changelog/feat-*.md`\n",
		"glob-and-folder": "files:\n- `changelog/`\n- `changelog/feat-*.md`\n",
	} {
		t.Run(name, func(t *testing.T) { fragmentGlobRefused(t, files) })
	}
}

func fragmentGlobRefused(t *testing.T, files string) {
	root := t.TempDir()
	rvGitIn(t, root, "init", "-q", "-b", "main")
	rvWriteAndAdd(t, root, receiptBriefPath, "## Context\n"+files)
	rvWriteAndAdd(t, root, "changelog/feat-a.md", "- a")
	rvGitIn(t, root, "commit", "-qm", "observed source")
	receipt := deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Brief: receiptBriefPath, Source: rvGitIn(t, root, "rev-parse", "HEAD")}}
	rvWriteAndAdd(t, root, "changelog/feat-b.md", "- b")
	rvGitIn(t, root, "commit", "-qm", "matching fragment added")
	err := validateOutcomeInputShape(root, receipt, rvGitIn(t, root, "rev-parse", "HEAD"))
	if deskkit.ExitCodeOf(err) != deskkit.ExitRefused || !strings.Contains(err.Error(), "fresh independent verification") {
		t.Fatalf("glob match reused the old admission: %v", err)
	}
}

// fakeModeTree is an OutcomeTree whose reads fail on demand.
type fakeModeTree struct {
	files   []string
	mode    string
	modeErr error
	kindErr error
}

func (f fakeModeTree) PathKind(string) (string, error)    { return "", f.kindErr }
func (f fakeModeTree) ReadFile(string) ([]byte, error)    { return nil, nil }
func (f fakeModeTree) ListFiles(string) ([]string, error) { return f.files, nil }
func (f fakeModeTree) PathMode(string) (string, error)    { return f.mode, f.modeErr }

// A failed read of a fragment's mode at Evidence or its kind at Source must fail
// the listing, never hide the fragment as if it were new.
// regression: #9442
func TestFragmentReadErrors(t *testing.T) {
	boom := errors.New("read failed")
	files := []string{"changelog/x.md"}
	for name, trees := range map[string][2]fakeModeTree{
		"evidence-mode": {{files: files, modeErr: boom}, {}},
		"source-kind":   {{files: files, mode: "100644"}, {kindErr: boom}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := newFragmentsHidden(trees[0], trees[1]).ListFiles(changelogDir)
			if !errors.Is(err, boom) {
				t.Fatalf("listing = %v, %v; want the read error", got, err)
			}
		})
	}
}

// With no brief key to tell its own records apart (the receipt names a path that
// is not a brief file), the shared record view hides nothing, so a record landing
// in a declared record directory still needs a fresh admission.
// regression: #9442
func TestUnkeyedBriefHidesNone(t *testing.T) {
	root := t.TempDir()
	const plan = "notes/plan.md"
	rvGitIn(t, root, "init", "-q", "-b", "main")
	rvWriteAndAdd(t, root, plan, "## Context\nfiles:\n- `docs/streams/verify-outcomes/`\n")
	rvWriteAndAdd(t, root, sourceRecord, "{}")
	rvGitIn(t, root, "commit", "-qm", "observed source")
	receipt := deskkit.VerifierReceipt{Binding: deskkit.VerifierBinding{Brief: plan, Source: rvGitIn(t, root, "rev-parse", "HEAD")}}
	rvWriteAndAdd(t, root, foreignRecord, "{}")
	rvGitIn(t, root, "commit", "-qm", "record lands")
	err := validateOutcomeInputShape(root, receipt, rvGitIn(t, root, "rev-parse", "HEAD"))
	if deskkit.ExitCodeOf(err) != deskkit.ExitRefused || !strings.Contains(err.Error(), "fresh independent verification") {
		t.Fatalf("unkeyed brief hid a new record: %v", err)
	}
}
