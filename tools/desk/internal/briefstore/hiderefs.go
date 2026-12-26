package briefstore

import (
	"bytes"
	"os"
	"path"
	"path/filepath"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Visibility reads whether a repository is public.
type Visibility func(deskkit.ForgeRepo) (string, error)

// HideReferences returns the stored event raw as repository register may hold it, and the name
// of its file, which follows from its bytes.
func HideReferences(raw []byte, register string, see Visibility) ([]byte, string, error) {
	out, err := deskkit.HideReferences(raw, register, see)
	if err != nil {
		return nil, "", err
	}
	e, err := fact.DecodeEvent(out)
	if err != nil {
		return nil, "", deskkit.Refused("refused: the record does not read: " + err.Error())
	}
	return out, e.FileName(), nil
}

// HideReferencesIn does it to a new record in the checkout at root, before it is committed, and
// returns where the record is now. Any other file is left alone.
func HideReferencesIn(root, rel, register string, see Visibility) (string, error) {
	if _, ok := RecordOf(rel); !ok {
		return rel, nil
	}
	file := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", deskkit.Unverifiable("cannot read the new record "+rel, err)
	}
	if out, err := deskkit.HideReferences(raw, register, see); err != nil || bytes.Equal(out, raw) {
		return rel, err
	}
	out, name, err := HideReferences(raw, register, see)
	if err != nil {
		return "", err
	}
	now := path.Join(path.Dir(rel), name)
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(now)), out, 0o644); err != nil {
		return "", deskkit.Unverifiable("cannot write the record "+now, err)
	}
	if err := os.Remove(file); err != nil {
		return "", deskkit.Unverifiable("cannot remove "+rel+", which names a hidden repository", err)
	}
	return now, nil
}
