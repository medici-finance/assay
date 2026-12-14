// pairedversions — front-door consistency guard for the plugin↔statusgen pairing.
//
// `assay:install` resolves the statusgen (and desk-tools) binary an adopter gets
// FROM plugins/assay/paired-versions.yaml, on behalf of the plugin version in
// plugins/assay/.claude-plugin/plugin.json. Those two records are edited by
// different changes at different times, and nothing made them disagree loudly —
// so a plugin bump that skipped the re-pin left every clean adopter installing
// the tool the PREVIOUS plugin was paired with, twelve minors behind the skills
// shipping alongside it. This is the check that reddens on that state.
//
// It asserts four things:
//
//	(a) plugin.json `version` == paired-versions.yaml `plugin` — the manifest is
//	    a pairing for the plugin that is actually shipping.
//	(b) each section's paired `tag` is a PUBLISHED release of the `release_home`
//	    it names — not a draft, not a tag that was never cut.
//	(c) every per-platform `sha256` equals that release's own checksums.txt
//	    entry — the authority the manifest header names, because a locally built
//	    binary lacks the release -ldflags stamp and hashes differently.
//	(d) no newer published release of that release home has gone un-pinned
//	    for longer than a grace window — a pin that passes (a)-(c) can still
//	    be stale, and a stale pin hands every new adopter old tools.
//
// FAIL-CLOSED, three-state. checked-clean is exit 0; a checked disagreement and
// a could-not-check are both non-zero and are reported as themselves. A release
// home that could not be read has cleared nothing and never renders green
// (docs/three-state-instrument-rule.md).
//
// Usage:
//
//	go run . --root ../..     # from tools/pairedversions/
//	pairedversions --root .   # exit 0 = consistent, 1 = not, 2 = usage error
//
// It also asserts (e) and (f) over the compatibility desk candidate
// (candidate.go): its record copy is the published release-images.json of the
// release it names, every consumer agrees with it, and it has not lagged the
// latest release past the same grace window. Re-pin it with the command below;
// the release roll runs it once a maintainer applies the staged release.yml.patch:
//
//	pairedversions stamp-candidate --root DIR --record release-images.json --checksums checksums.txt
//	pairedversions stamp-candidate --paths   # the files a stamp may write
//
// And it runs the four OFFLINE assertions (offline.go) that
// plugins/assay/scripts/check-paired-versions.sh used to carry in shell; the script
// is now a thin adapter that runs `pairedversions offline`:
//
//	pairedversions offline --root DIR      # no network, no credential
//
// Network: reads the GitHub REST API (api.github.com, or $GITHUB_API_URL) for
// (b), (c) and (d). $GH_TOKEN / $GITHUB_TOKEN is used when present.
package main

import (
	"fmt"
	"io"
	"os"
	"time"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr, prodEnv()))
}

// checkMain is the root command: the online consistency check over --root.
// exit 0 = consistent; 1 = a problem or a could-not-check; 2 = usage error.
func checkMain(root string, stdout, stderr io.Writer) int {
	fi, err := os.Stat(root)
	if err != nil || !fi.IsDir() {
		_, _ = fmt.Fprintf(stderr, "pairedversions: --root %q is not a directory\n", root)
		return 2
	}
	if Check(root, newGHAPI(), time.Now(), stdout) {
		return 0
	}
	return 1
}

// stampMain is `pairedversions stamp-candidate`. Offline: it reads only the
// record and checksums.txt it is handed, which the caller downloads from the
// published release. exit 0 = stamped or already newer; 1 = refused; 2 = usage.
func stampMain(o options, stdout, stderr io.Writer) int {
	if o.Paths {
		for _, p := range candidatePaths() {
			_, _ = fmt.Fprintln(stdout, p)
		}
		return 0
	}
	if o.Record == "" || o.Checksums == "" {
		_, _ = fmt.Fprintln(stderr, "stamp-candidate: --record and --checksums are required")
		return 2
	}
	m, err := readManifest(o.Root)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "stamp-candidate: %v\n", err)
		return 1
	}
	rec, err := os.ReadFile(o.Record)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "stamp-candidate: %v\n", err)
		return 1
	}
	cs, err := os.ReadFile(o.Checksums)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "stamp-candidate: %v\n", err)
		return 1
	}
	msg, err := stampCandidate(o.Root, m.Statusgen.ReleaseHome, rec, cs)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "stamp-candidate: refused: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "stamp-candidate: "+msg)
	return 0
}
