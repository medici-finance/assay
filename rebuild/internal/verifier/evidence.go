package verifier

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/evidence"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/outcome"
)

// Admitted is a run whose Evidence may land. Upgrade says which release replaced the one the run was prepared with.
type Admitted struct {
	Receipt
	Upgrade string
}

// AdmitEvidence checks that the run prepared in root may land target. The run's own Evidence, and the row of its brief in
// the stream's README, may have changed since.
func AdmitEvidence(root, repo, target string, f forge.Forge) (a Admitted, err error) {
	if f == nil {
		return a, kit.Refused("refused: pre-work admission was reached with no resolved forge — the landing mints the verifier token and " +
			"resolves its forge before admission, and admission never resolves its own")
	}
	if root == "" {
		root = "."
	}
	r, err := load(root)
	if err != nil {
		if file, perr := gitPath(root, recordName); perr != nil || !readable(file) {
			err = kit.Refused("no pre-work verifier attestation at " + root + "; land Evidence with --root naming the dispatched verifier home, " +
				"not the desk checkout, and never dispatch another run to obtain one")
		}
		return a, err
	}
	if r.Binding.Repo != repo {
		return a, kit.Refused("evidence repository differs from attested run")
	}
	if err := r.CheckTarget(target); err != nil {
		return a, err
	}
	r.landing = true
	receipt, err := r.admit(root, r.Binding.Brief, f, true)
	return Admitted{receipt, r.upgrade}, err
}

func readable(file string) bool {
	_, err := os.Stat(file)
	return err == nil
}

var keyed = regexp.MustCompile(`^docs/streams/([^/]+)/brief-([0-9]+)-[^/]+\.md$`)

// key splits the path of the run's brief into its stream and number.
func (b Binding) key() (stream, nn string, ok bool) {
	if m := keyed.FindStringSubmatch(cleanPath(b.Brief)); m != nil {
		return m[1], m[2], true
	}
	return "", "", false
}

// CheckTarget admits the run's brief, its stream's README and the brief's outcome records.
func (r Receipt) CheckTarget(target string) error {
	t, brief := cleanPath(target), cleanPath(r.Binding.Brief)
	if t == "" || brief == "" || strings.HasPrefix(t, "/") || strings.HasPrefix(t, "../") {
		return kit.Refused("Evidence target " + target + " is not bound to the attested brief")
	}
	if t == brief || t == path.Join(path.Dir(brief), "README.md") {
		return nil
	}
	if rest, ok := strings.CutPrefix(t, outcome.Dir+"/"); ok {
		in, file, _ := strings.Cut(rest, "/")
		of, _, _ := strings.Cut(file, "-")
		if stream, nn, ok := r.Binding.key(); ok && in == stream && of == nn && !strings.Contains(file, "/") {
			return nil
		}
	}
	return kit.Refused("Evidence target " + target + " is not bound to the attested brief " + r.Binding.Brief)
}

// CheckContent refuses a brief whose plan changed, and a README on which another row than the run's is to change.
func (r Receipt) CheckContent(target string, content []byte, rows []string) error {
	if r.Binding.Brief == "" {
		return nil
	}
	t, brief := cleanPath(target), cleanPath(r.Binding.Brief)
	if t == brief {
		if err := r.Binding.SamePlan(content); err != nil {
			return err
		}
	}
	if t != path.Join(path.Dir(brief), "README.md") {
		return nil
	}
	_, nn, ok := r.Binding.key()
	if !ok || len(rows) == 0 {
		return kit.Refused("stream-index landing for an attested run must name the attested brief's row")
	}
	for _, row := range rows {
		if strings.TrimSpace(row) != nn {
			return kit.Refused("stream-index row " + row + " is not the attested brief's row " + nn)
		}
	}
	return nil
}

func SameOutsideEvidence(a, b []byte) bool {
	return bytes.Equal(withoutEvidence(a), withoutEvidence(b))
}

// EvidenceRoot is the checkout that holds the brief.
func (r Receipt) EvidenceRoot(root string) string {
	if r.Binding.Version == 2 {
		return r.BriefRoot
	}
	return root
}

// BriefSource is the commit the brief was verified at.
func (r Receipt) BriefSource() string {
	if r.Binding.Version == 2 {
		return r.Binding.TrackingSource
	}
	return r.Binding.Source
}

// ownRowOnly refuses a stream README changed in more than the lifecycle cells of the run's own row.
func (b Binding) ownRowOnly(home, index string, c conversion) error {
	c.source = b.Source
	listed, err := git(home, "ls-tree", "-z", b.Source, "--", index)
	if err != nil || listed == "" {
		return err
	}
	meta, name, _ := strings.Cut(strings.TrimSuffix(listed, "\x00"), "\t")
	f := strings.Fields(meta)
	if len(f) != 3 || name != index {
		return kit.Unverifiable("cannot read attested stream index", fmt.Errorf("malformed entry %q", listed))
	}
	mode, object := f[0], f[2]
	data, err := entryBytes(index, filepath.Join(home, filepath.FromSlash(index)), mode)
	if err != nil {
		return err
	}
	newHash, err := objectHash(home)
	if err != nil {
		return err
	}
	if blobID(newHash, data) == object {
		return nil
	}
	refusal := changed(index + " (beyond the attested brief's own row lifecycle cells)")
	if mode == "120000" {
		return refusal
	}
	_, nn, _ := b.key()
	ownRow := func(base []byte) bool {
		rebased, _, _, err := evidence.RebaseRows(base, data, []string{nn})
		return nn != "" && err == nil && bytes.Equal(rebased, data)
	}
	raw, err := gitBytes(home, "cat-file", "blob", object)
	if err != nil {
		return kit.Unverifiable("cannot read attested stream index", err)
	}
	if ownRow(raw) {
		return nil
	}
	shown, err := render(home, index, object, c)
	if err != nil {
		return err
	}
	if bytes.Equal(shown, data) || ownRow(shown) {
		return nil
	}
	return refusal
}
