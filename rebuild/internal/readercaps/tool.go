// Package readercaps is package readers for the desk commands, which take their release from kit.
package readercaps

import (
	"fmt"
	"io"
	"slices"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/readers"
)

type (
	Operation     = readers.Operation
	Advertisement = readers.Advertisement
	Requirements  = readers.Requirements
	Result        = readers.Result
	State         = readers.State
)

const (
	Supported     = readers.Supported
	Unsupported   = readers.Unsupported
	CouldNotCheck = readers.CouldNotCheck
)

var (
	NewAdvertisement    = readers.NewAdvertisement
	Require             = readers.Require
	DecodeAdvertisement = readers.DecodeAdvertisement
	DecodeRequirements  = readers.DecodeRequirements
	Assess              = readers.Assess
	Diagnostic          = readers.Diagnostic
	Check               = readers.Check
	CheckTree           = readers.CheckTree
	ReadRecord          = readers.ReadRecord
)

// ForTool is what this release of a desk command can read.
func ForTool(tool string) Advertisement {
	schemas := briefdoc.SchemaVersions()
	if kit.BelowV1(kit.ReleaseTagOrDev()) {
		schemas = []string{"brief-v1"}
	}
	return NewAdvertisement(tool, kit.ReleaseTagOrDev(), Operation{Operation: "syntax", Schemas: schemas, Semantics: []string{}},
		Operation{Operation: "preflight", Schemas: []string{readers.RequirementsSchema}, Semantics: []string{"required-semantics-v1"}})
}

// RefuseTree ends a desk command that is too old for a tree it was pointed at with --root, or for this one.
func RefuseTree(tool string, args []string, w io.Writer) error {
	roots := kit.RootsFromArgs(args)
	if r := CheckTree(roots, ForTool(tool)); r.State != Supported {
		fmt.Fprintf(w, "%s: reader capabilities: %s\n", tool, r.Reason)
		if r.State == Unsupported {
			return kit.Exit(kit.ExitRefused)
		}
		return kit.Exit(kit.ExitUnverifiable)
	}
	if version := kit.ReleaseTagOrDev(); kit.BelowV1(version) && slices.ContainsFunc(roots, func(root string) bool { return readers.HoldsSchema(root, "brief-v2") }) {
		fmt.Fprintf(w, "%s: tree is brief-v2; this %s is %s; run assay:upgrade-assay\n", tool, tool, version)
		return kit.Exit(kit.ExitUnverifiable)
	}
	return nil
}
