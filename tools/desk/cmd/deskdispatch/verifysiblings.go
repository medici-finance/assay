package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// verifierSiblings reads the sibling repositories a brief declares (`../<repo>/<path>` in its
// declared files), sorted and unique. An unreadable or absent brief declares none; a brief
// whose declarations do not parse is an error, so the dispatch refuses before its claim.
func verifierSiblings(briefPath string) ([]string, error) {
	if briefPath == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(briefPath)
	if err != nil {
		return nil, nil
	}
	decls, err := deskkit.BriefDeclaredFiles(string(raw))
	if err != nil {
		return nil, err
	}
	_, sibDecls := deskkit.SplitSiblingDeclarations(decls)
	seen := map[string]bool{}
	var out []string
	for _, d := range sibDecls {
		if name, _, ok := deskkit.SiblingDeclaration(d); ok && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// writeVerifyParentLine names, for a verifier whose home sits in a per-run parent
// (`verify-<key>/`), the read-only sibling snapshots and the per-run module cache.
func writeVerifyParentLine(b *strings.Builder, home string, siblings []string) {
	parent := filepath.Dir(home)
	if !strings.HasPrefix(filepath.Base(parent), "verify-") {
		return
	}
	cache := filepath.Join(parent, ".modcache")
	if len(siblings) > 0 {
		names := make([]string, 0, len(siblings))
		for _, s := range siblings {
			names = append(names, fmt.Sprintf("`../%s` → `%s`", s, filepath.Join(parent, s)))
		}
		fmt.Fprintf(b, "- **Sibling snapshots:** %s — READ-ONLY git checkouts of each declared sibling repository's merged "+
			"main (HEAD detached at the commit `refs/remotes/origin/main` names), owned by this run alone, so a "+
			"Verify row's `git -C ../<repo>` reads that commit. Never write there; never read a sibling's "+
			"shared working tree instead.\n", strings.Join(names, ", "))
	}
	// The common clause C7 binds every dispatched agent to the INHERITED GOCACHE and
	// GOMODCACHE, so this line never tells the verifier to point either one elsewhere: the
	// per-run cache is named only for a run that inherited no module cache at all.
	fmt.Fprintf(b, "- **Module cache:** `%s` — this run's own, empty at start, removed with your home. "+
		"Keep passing the inherited `GOCACHE` and `GOMODCACHE` on every Go command (common clause C7); "+
		"only when this run inherited no `GOMODCACHE` at all, use `GOMODCACHE=%s` with `GOPROXY=off`.\n", cache, deskkit.ShellQuote(cache))
}
