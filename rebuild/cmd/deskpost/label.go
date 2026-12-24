package main

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	surfaceFile = ".assay-surfaces"
	surfaceMark = "<!-- assay:surface-tier -->"
)

// labels are the advisory ones that every verdict sets anew. They gate nothing.
var labels = map[string]forge.LabelSpec{
	"surface:core": {Name: "surface:core", Color: "b60205", Description: "Advisory: diff touches a declared risk surface (.assay-surfaces)"},
	"surface:std":  {Name: "surface:std", Color: "0e8a16", Description: "Advisory: diff touches no declared risk surface"},
}

// generated paths do not count towards the size of a change.
var generated = []string{"vendor/**", "**/vendor/**", "**/*.pb.go", "**/go.sum", "**/package-lock.json", "**/yarn.lock", "**/pnpm-lock.yaml",
	"**/*.min.js", "**/*.min.css", "**/*_generated.go", "**/zz_generated.*", "**/generated/**"}

func sizeLabel(files []forge.ChangedFile) forge.LabelSpec {
	lines, size := 0, "L"
	for _, f := range files {
		if !slices.ContainsFunc(generated, func(glob string) bool { return change.MatchGlob(glob, f.Filename) }) {
			lines += max(0, f.Lines)
		}
	}
	if lines < 100 {
		size = "S"
	} else if lines < 400 {
		size = "M"
	}
	return forge.LabelSpec{Name: "size:" + size, Color: "c5def5", Description: "Advisory diff-size class (changed lines, generated files excluded)"}
}

// label sets the size and surface labels and says what it did, or "".
func (a *act) label(reportedFiles int) (string, error) {
	skip := func(why string) string { return "skipped: " + why }
	if a.forge.github == nil {
		return skip(fmt.Sprintf("verdict-time size/surface labels not applied on the %s backend (advisory; gates nothing)", a.forge.kind)), nil
	}
	files, err := a.forge.ListChangedFiles(a.target, a.number)
	if err != nil {
		return "", fmt.Errorf("listing changed files for size/surface labels: %w", err)
	}
	if reportedFiles > 0 && len(files) < reportedFiles {
		return skip(fmt.Sprintf("read %d changed files but GitHub reports %d — size+surface labels not applied (could-not-check)",
			len(files), reportedFiles)), nil
	}
	set := forge.LabelChange{Target: forge.TargetChange, Add: []forge.LabelSpec{sizeLabel(files)}, RemoveFamilies: []string{"size:"}}
	wanted := []string{set.Add[0].Name}
	var notes, matched []string
	switch globs, found, err := a.forge.github.surfaces(); {
	case err != nil:
		notes = append(notes, skip("could not read "+surfaceFile+" — no surface label ("+err.Error()+")"))
	case !found:
		notes = append(notes, skip("no "+surfaceFile+" in repo — size label only (absent-config)"))
	default:
		tier := "surface:std"
		if matched = change.CoreSurfaces(globs, pathsOf(files)); len(matched) > 0 {
			tier = "surface:core"
		}
		set.Add, wanted = append(set.Add, labels[tier]), append(wanted, tier)
		set.RemoveFamilies = append(set.RemoveFamilies, "surface:")
	}
	f, err := open(a.target)
	if err != nil {
		return "", fmt.Errorf("resolving the forge for the verdict labels: %w", err)
	}
	did, err := f.ApplyLabels(a.target, a.number, set)
	if err != nil {
		return "", fmt.Errorf("applying labels %v: %w", wanted, err)
	}
	if len(matched) > 0 {
		if err := a.explainCore(matched); err != nil {
			return "", fmt.Errorf("posting surface:core comment: %w", err)
		}
	}
	var parts []string
	if did != nil && len(did.Added) > 0 {
		parts = append(parts, "applied "+strings.Join(did.Added, "+"))
	}
	if did != nil && len(did.Removed) > 0 {
		parts = append(parts, "removed "+strings.Join(did.Removed, "+"))
	}
	return strings.Join(append(parts, notes...), "; "), nil
}

func (g *gitHub) surfaces() (globs []string, found bool, err error) {
	var w contentFile
	if err := g.get(&w, "/contents/%s", surfaceFile); err != nil {
		if hasStatus(err, 404) {
			err = nil
		}
		return nil, false, err
	}
	if w.Encoding != "base64" {
		return nil, true, kit.Unverifiablef(nil, "unexpected content encoding %q for %s", w.Encoding, surfaceFile)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(w.Content, "\n", ""))
	if err != nil {
		return nil, true, kit.Unverifiable("cannot base64-decode "+surfaceFile, err)
	}
	return change.ParseSurfaces(raw), true, nil
}

// explainCore posts which patterns matched, unless one of the first hundred comments does already.
func (a *act) explainCore(matched []string) error {
	var first []issueCommentBody
	if err := a.forge.github.get(&first, "/issues/%d/comments?per_page=100&page=1", a.number); err != nil {
		return err
	}
	for _, c := range first {
		if strings.Contains(c.Body, surfaceMark) {
			return nil
		}
	}
	slices.Sort(matched)
	matched = slices.Compact(matched)
	_, err := a.forge.PostCommentTyped(a.target, a.number, forge.TargetChange, surfaceMark+"\n"+
		"`surface:core` — this PR's diff touches a declared risk surface. Matched surface glob(s): `"+strings.Join(matched, "`, `")+"`.\n\n"+
		"This is a mechanical, advisory label for merge-queue triage (derived from `.assay-surfaces` "+
		"by glob match); it gates nothing.")
	return err
}
