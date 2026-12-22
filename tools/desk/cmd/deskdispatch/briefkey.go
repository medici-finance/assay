package main

// A brief-shaped item names one record under --root, then --claim-root.
// Without --brief the key supplies the gate input (#6173). With --brief,
// admission also checks the explicit file against that record (#8844).
// The prompt and deliverable keep the caller's explicit specification.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// keyBriefFn is the seam the gate resolves the key-named brief through; tests whose fixture
// checkouts carry no board relax it (briefkey_test.go).
var keyBriefFn = briefFromItemKey

// briefFromItemKey resolves the brief o.item names. It returns ("", "", nil) when the key is not
// brief-shaped. path is absolute; shown is the --root-relative spelling when the file is under
// --root, else the absolute path (the briefShown rule resolveBrief applies).
func briefFromItemKey(o dispatchOpts) (path, shown string, err error) {
	id := briefIDFromItem(o.item)
	if id == "" {
		return "", "", nil
	}
	stream, num, serr := deskkit.SplitBriefKey(id)
	if serr != nil {
		return "", "", nil
	}
	rel := filepath.Join("docs", "streams", stream)
	prefix := "brief-" + num + "-"
	var tried []string
	seen := map[string]bool{}
	for _, base := range []string{o.root, o.claimRoot} {
		if strings.TrimSpace(base) == "" {
			continue
		}
		if abs, aerr := filepath.Abs(base); aerr == nil {
			base = abs
		}
		if seen[base] {
			continue
		}
		seen[base] = true
		dir := filepath.Join(base, rel)
		tried = append(tried, filepath.Join(dir, prefix+"*.md"))
		entries, derr := os.ReadDir(dir)
		if derr != nil && !errors.Is(derr, fs.ErrNotExist) {
			// An unreadable stream directory is could-not-check, never "no match": falling through
			// to --claim-root would let a second copy decide a gate the first may hold.
			return "", "", briefKeyRefusal(o.item, fmt.Sprintf("%s cannot be read (%v)", dir, derr))
		}
		var matches []string
		for _, e := range entries {
			if n := e.Name(); !e.IsDir() && strings.HasPrefix(n, prefix) && strings.HasSuffix(n, ".md") {
				matches = append(matches, filepath.Join(dir, n))
			}
		}
		switch len(matches) {
		case 0:
			continue
		case 1:
		default:
			return "", "", briefKeyRefusal(o.item, fmt.Sprintf("more than one brief matches (%s)", strings.Join(matches, ", ")))
		}
		p := matches[0]
		// The key names a file IN the stream directory. A symlink there could point the gate at a
		// file outside the checkout, so it is refused rather than followed.
		if fi, lerr := os.Lstat(p); lerr == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return "", "", briefKeyRefusal(o.item, fmt.Sprintf("%s is a symlink; the key-named brief must be a regular file", p))
		}
		if _, rerr := os.ReadFile(p); rerr != nil {
			return "", "", briefKeyRefusal(o.item, fmt.Sprintf("%s cannot be read (%v)", p, rerr))
		}
		shown = p
		if base == absOr(o.root) {
			shown = filepath.ToSlash(filepath.Join(rel, filepath.Base(p)))
		}
		return p, shown, nil
	}
	return "", "", briefKeyRefusal(o.item, "no file matches; tried "+strings.Join(tried, ", then "))
}

// briefKeyRefusal is the pre-claim refusal for a brief-shaped key whose brief cannot be read.
func briefKeyRefusal(item, why string) error {
	return deskkit.Refused(fmt.Sprintf(
		"step %s: could-not-check: item key %q names a brief but none resolved (%s); the human gate was not "+
			"read, so nothing is dispatched on it. Nothing was claimed. Check the item key and its stream directory.",
		stepClaimAcquire, item, why))
}

// absOr returns p made absolute, or p unchanged when that fails.
func absOr(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// gateOpts selects the canonical record for the human gate.
func (p dispatchPlan) gateOpts(o dispatchOpts) dispatchOpts {
	if p.keyBrief != "" {
		o.brief, o.briefShown = p.keyBrief, p.keyBriefShown
	}
	return o
}

// sourceOpts keeps pickup and delivery checks tied to the actual input.
// In particular, OpenShell must verify the enrolled path, even for a copy
// whose gate and tier agree with the canonical brief.
func (p dispatchPlan) sourceOpts(o dispatchOpts) dispatchOpts {
	if o.brief != "" {
		return o
	}
	return p.gateOpts(o)
}
