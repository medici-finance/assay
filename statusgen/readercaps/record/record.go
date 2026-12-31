// Package record adapts existing fenced YAML to the pure readercaps JSON
// contract. It uses the repository's existing YAML codec, with no effects.
package record

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/readercaps"
)

// Requirements returns an explicit empty requirement for a legacy document.
// Only the top-level reader-requirements envelope opts a document in. Body prose
// is never interpreted as a declaration.
func Requirements(raw []byte) (readercaps.Requirements, error) {
	required, _, err := requirements(raw)
	return required, err
}

// requirements is Requirements plus whether the document declares the envelope at all.
func requirements(raw []byte) (required readercaps.Requirements, declared bool, err error) {
	empty := readercaps.Requirements{Schema: readercaps.RequirementsSchema, Required: []readercaps.Operation{}}
	first, _, _ := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if strings.TrimSpace(first) != "---" {
		return empty, false, nil
	}
	block, _, err := briefdoc.Split(string(raw))
	if err != nil {
		return empty, false, fmt.Errorf("unreadable requirements frontmatter: %w", err)
	}
	fields, err := briefdoc.ParseMapping(block)
	if err != nil {
		return empty, false, err
	}
	value, present := fields["reader-requirements"]
	if !present {
		return empty, false, nil
	}
	// A capability check does not reclassify unrelated legacy risk metadata.
	// Once a decoded envelope is present, retain the existing brief owner’s
	// duplicate/document/key and policy validation before assessing it.
	if _, err := briefdoc.ParseFields(block); err != nil {
		return empty, true, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return empty, true, err
	}
	required, err = readercaps.DecodeRequirements(encoded)
	return required, true, err
}

// Check admits the actual supplied record bytes independently of discovery.
func Check(raw []byte, reader readercaps.Advertisement) readercaps.Result {
	result, _ := CheckDeclared(raw, reader)
	return result
}

// CheckDeclared is Check plus whether the record carries a requirements envelope. A supported
// record without one is supported for every reader, so that answer depends on its bytes alone.
func CheckDeclared(raw []byte, reader readercaps.Advertisement) (result readercaps.Result, declared bool) {
	required, declared, err := requirements(raw)
	if err != nil {
		return readercaps.Result{State: readercaps.CouldNotCheck, Reason: readercaps.Diagnostic(err.Error())}, declared
	}
	return readercaps.Assess(required, readercaps.Observation{State: readercaps.Current, Advertisement: reader}), declared
}
