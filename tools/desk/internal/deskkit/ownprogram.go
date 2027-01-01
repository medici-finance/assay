package deskkit

import (
	"errors"

	"github.com/medici-finance/assay/deskcore/ownprogram"
)

// OwnFolder is the folder the running program is installed in, with links resolved.
func OwnFolder() (string, error) {
	dir, err := ownprogram.Folder()
	return dir, ownRefusal(err)
}

// OwnProgram is ownprogram.Find: another of our programs, from the folder of the running one only.
func OwnProgram(name string) (string, error) {
	p, err := ownprogram.Find(name)
	return p, ownRefusal(err)
}

// ProgramIn is the path of one of our programs in a folder.
func ProgramIn(dir, name, targetOS string) (string, error) {
	p, err := ownprogram.In(dir, name, targetOS)
	return p, ownRefusal(err)
}

func ownRefusal(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ownprogram.ErrNoFolder):
		return Unverifiable(err.Error(), err)
	}
	return Refused(err.Error())
}
