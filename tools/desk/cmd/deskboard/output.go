package main

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/publication"
)

const (
	scratchPrefix  = "deskboard-"
	scratchIDBytes = 16
)

var scratchEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func validScratchID(id string) bool {
	if len(id) != scratchEncoding.EncodedLen(scratchIDBytes) {
		return false
	}
	raw, err := scratchEncoding.DecodeString(id)
	return err == nil && len(raw) == scratchIDBytes && scratchEncoding.EncodeToString(raw) == id
}

func boardScratch() (string, error) {
	state, err := deskkit.StateDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		return "", err
	}
	var raw [scratchIDBytes]byte
	rand.Read(raw[:])
	path := filepath.Join(state, scratchPrefix+scratchEncoding.EncodeToString(raw[:]))
	if err := createScratch(path); err != nil {
		return "", err
	}
	return path, nil
}

// Both report formats and both monitor artifacts use the same root and
// no-replace publication. Open only a direct child of the trusted state path.
func publishBoard(path string, data []byte) (err error) {
	state, err := deskkit.StateDir()
	if err != nil {
		return err
	}
	parent, name := filepath.Dir(path), filepath.Base(path)
	scratch := filepath.Base(parent)
	id, ok := strings.CutPrefix(scratch, scratchPrefix)
	if !ok || !validScratchID(id) || filepath.Dir(parent) != state || filepath.Join(parent, name) != path {
		return fmt.Errorf("choose a fresh file in the directory returned by deskboard scratch")
	}
	root, err := os.OpenRoot(state)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	dir, err := publication.Child(root, scratch)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	if err := verifyScratch(dir); err != nil {
		return err
	}
	return publication.Create(dir, name, data)
}
