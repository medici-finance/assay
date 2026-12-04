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
// Network: reads the GitHub REST API (api.github.com, or $GITHUB_API_URL) for
// (b), (c) and (d). $GH_TOKEN / $GITHUB_TOKEN is used when present.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "stamp-candidate" {
		os.Exit(stampMain(os.Args[2:]))
	}
	root := flag.String("root", ".", "path to the repository root to check")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: pairedversions [--root DIR]\n\n")
		fmt.Fprintf(os.Stderr, "Asserts that %s and %s agree, that the paired tag is a\npublished release of its release home, that every pinned sha256 matches that\nrelease's %s, and that no newer release has gone un-pinned past the grace window.\n\n", pluginJSONPath, manifestPath, checksumsAsset)
		fmt.Fprintf(os.Stderr, "exit 0 = consistent; 1 = a problem or a could-not-check; 2 = usage error.\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	fi, err := os.Stat(*root)
	if err != nil || !fi.IsDir() {
		fmt.Fprintf(os.Stderr, "pairedversions: --root %q is not a directory\n", *root)
		os.Exit(2)
	}
	if Check(*root, newGHAPI(), time.Now(), os.Stdout) {
		return
	}
	os.Exit(1)
}

// stampMain is `pairedversions stamp-candidate`. Offline: it reads only the
// record and checksums.txt it is handed, which the caller downloads from the
// published release. exit 0 = stamped or already newer; 1 = refused; 2 = usage.
func stampMain(args []string) int {
	fs := flag.NewFlagSet("stamp-candidate", flag.ContinueOnError)
	root := fs.String("root", ".", "path to the repository root to stamp")
	record := fs.String("record", "", "the release's release-images.json")
	sums := fs.String("checksums", "", "the same release's checksums.txt")
	paths := fs.Bool("paths", false, "print the files a stamp may write, one per line, and exit")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return 2
	}
	if *paths {
		for _, p := range candidatePaths() {
			fmt.Println(p)
		}
		return 0
	}
	if *record == "" || *sums == "" {
		fmt.Fprintln(os.Stderr, "stamp-candidate: --record and --checksums are required")
		return 2
	}
	m, err := readManifest(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stamp-candidate: %v\n", err)
		return 1
	}
	rec, err := os.ReadFile(*record)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stamp-candidate: %v\n", err)
		return 1
	}
	cs, err := os.ReadFile(*sums)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stamp-candidate: %v\n", err)
		return 1
	}
	msg, err := stampCandidate(*root, m.Statusgen.ReleaseHome, rec, cs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stamp-candidate: refused: %v\n", err)
		return 1
	}
	fmt.Println("stamp-candidate: " + msg)
	return 0
}
