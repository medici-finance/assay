package board

import (
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/strict"
)

var oldPackage = strings.NewReplacer("board.", "main.")

// oldNames keeps a JSON error that spells out a type as it was when all of this was one command. A type that can turn up
// in one has kept its name for the same reason.
func oldNames(err error) error { return strict.Named(err, oldPackage) }
