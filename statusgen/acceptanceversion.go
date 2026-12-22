package main

import (
	"errors"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// errVersionDefinition marks bytes that were read but are not a brief whose
// version this binary can judge.
var errVersionDefinition = errors.New("transition requires a versioned brief-v2 definition")

// acceptanceVersions is the one version reader both acceptance planners use
// (the re-baseline route and the transition route), so they cannot disagree.
// It returns the parsed `version:` of the brief at a revision, 0 when a brief-v1
// file has none. A route that needs a version refuses 0 itself.
//
// The one exception (#9517): a brief delivered without `version:` that a later
// header-only migration gave `version: 1` counts as version 1 from delivery to
// that migration (migratedVersions). delivery is always the ORIGINAL delivery,
// never a re-baselining commit: a Verify edit before the migration must not be
// hidden by starting later.
func acceptanceVersions(path, delivery string, read func(string) (string, error)) func(string) (int, error) {
	var migrated map[string]bool
	return func(rev string) (int, error) {
		v, declared, e := declaredVersion(path, rev)
		if e != nil || declared || v > 0 {
			return v, e
		}
		if migrated == nil {
			migrated = migratedVersions(path, delivery, read)
		}
		if migrated[rev] {
			return 1, nil
		}
		return v, nil
	}
}

// declaredVersion reads the brief's version at rev. declared says the
// frontmatter carries a `version:` key, which tells an absent version from an
// explicit one: a brief-v2 file without the key parses as 1.
func declaredVersion(path, rev string) (v int, declared bool, e error) {
	raw, e := transitionBriefBytes(filepath.Dir(path), filepath.Base(path), rev)
	if e != nil {
		return 0, false, e
	}
	bf, ok, e := parseBriefFileBytes(path, raw)
	if e != nil || !ok {
		return 0, false, errVersionDefinition
	}
	front, _, e := splitFrontmatter(string(raw))
	if e != nil {
		return 0, false, errVersionDefinition
	}
	var keys map[string]any
	if e := yaml.Unmarshal([]byte(front), &keys); e != nil {
		return 0, false, errVersionDefinition
	}
	_, declared = keys["version"]
	return bf.Version, declared, nil
}

// migratedVersions returns the unversioned revisions that count as version 1:
// delivery and each first-parent revision after it, up to the first one that
// declares a version. All of these must hold, or none is returned:
//   - that first declared version is exactly 1;
//   - every revision from delivery through it has the delivered Verify section,
//     byte-identical on what read returns (CRLF to LF, no other trimming).
//
// Anything unreadable returns none, which leaves the callers' own refusals.
func migratedVersions(path, delivery string, read func(string) (string, error)) map[string]bool {
	none := map[string]bool{}
	table, e := read(delivery)
	if e != nil {
		return none
	}
	if _, declared, e := declaredVersion(path, delivery); e != nil || declared {
		return none
	}
	history, e := transitionFirstParents(filepath.Dir(path), delivery)
	if e != nil {
		return none
	}
	run := map[string]bool{delivery: true}
	for _, rev := range strings.Fields(string(history)) {
		if now, e := read(rev); e != nil || now != table {
			return none
		}
		v, declared, e := declaredVersion(path, rev)
		if e != nil {
			return none
		}
		if declared {
			if v != 1 {
				return none
			}
			return run
		}
		run[rev] = true
	}
	return none
}
