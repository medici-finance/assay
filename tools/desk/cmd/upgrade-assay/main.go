// Command upgrade-assay is the adopter-facing upgrade verb: it
// moves an adopter from the umbrella version they are on to either the latest
// stable umbrella or a named one, previews the change (dry-run by default in the
// skill workflow), runs whatever migrations the step implies, and shows the
// release notes for the span. It is the one entry point the `assay:upgrade-assay`
// skill drives.
//
// IT DRIVES THE VERSION MARKER AND MIGRATION RUNNER; IT DOES NOT REIMPLEMENT THEM.
// The "what version am I on" question is answered by the version marker
// (deskkit.ReadMarker, the code half of `deskversion`); the migrations are
// selected and run by the migration runner
// (deskkit.{LoadMigrations,SelectMigrations,RunMigrations}, the code half of
// `deskmigrate`). This command composes those existing functions into one flow —
// it never opens a second version resolver, which is exactly the divergence the
// pinned-distribution model exists to remove.
//
// THREE MOVES:
//
//   - move to LATEST STABLE — `--to` omitted: the highest published bare `vX.Y.Z`
//     umbrella release — the highest materialised under `<root>/releases`, or the
//     release the release home marks latest when the network may be consulted.
//   - move to a NAMED umbrella version — `--to vX.Y.Z`: a bare umbrella tag.
//   - CATCH UP to the installed release — `--to-installed`: the release this binary was
//     stamped with. It writes the pin file and the committed plugin ref, nothing else
//     (catchup.go).
//
// WHERE A COMPOSITION COMES FROM (deskkit.CompositionSource). No release publishes
// a `releases/<vX.Y.Z>.yaml` manifest, so requiring one meant no adopter could run
// this verb at all. The composition is now DERIVED from the release's published
// `checksums.txt` whenever a hand-authored manifest is absent: a materialised
// `<releases>/<vX.Y.Z>.checksums.txt` first (offline), else — ONLY under an
// explicit `--fetch` — fetched from the release home for exactly that tag
// (`--release-home` re-points it), the URL printed to stderr before contact. A
// fetched checksums.txt is parsed only after the release workflow's attestation on
// it verified and it was bound to the requested tag (attested.go).
// Without `--fetch` the verb never reaches the network and refuses, naming the
// flag, when neither local source exists. A hand-authored manifest still wins when
// present; a present-but-broken one still refuses. The digests a derived
// composition carries are the per-asset sha256s channel E pins — the same values
// an adopter would copy from checksums.txt by hand.
//
// A per-artifact tag (`statusgen/v0.13.0`) is NOT a resolvable target — the verb
// moves the whole umbrella, never a single artifact — and is refused, not
// silently accommodated: the resolver resolves umbrella versions only.
//
// THREE MARKER STATES ARE THE SPINE. The marker's answer decides everything:
//
//   - could-not-determine → REFUSE (exit 6). Never "assume latest": a migration
//     run against a guessed from-version corrupts state rather than failing.
//     ONE cause has an opt-in way through: a pin file that carries no `assay`
//     umbrella line (what a stock install writes). Under
//     `--adopt-umbrella-from-pins` the verb asks deskkit.InferUmbrellaFromPins
//     for the umbrella. That reader requires every eligible per-artifact line to
//     pin ONE bare tag T and every pinned sha256 to equal the digest T's
//     checksums.txt publishes for that asset. Only then is from = T: the
//     evidence ("N pins verified against <source>") is printed, and the run
//     continues in dry-run and apply alike, with the re-pin writing the missing
//     `assay <target>` line. A digest mismatch refuses with exit 5, and every
//     other failure of that proof refuses with exit 6. Every other
//     could-not-determine cause refuses with the flag too. Without the flag
//     nothing changes, except that the no-umbrella-line refusal names the flag.
//   - known-inconsistent  → REFUSE (exit 5), naming the records that disagree.
//   - known               → proceed.
//
// THERE IS NO ROLLBACK. The platform has no downgrade verb and prunes cached
// prior versions after ~14 days, so "move to an older named version" is a
// re-point and re-resolve, not a rollback — and an artifact older than roughly
// two weeks may simply be unavailable. Nothing this tool prints promises a
// rollback, atomicity, or tamper-proofing the mechanism does not deliver —
// publish the honest weaker claim.
//
// LOCAL-ONLY. It reads and (on apply) writes files under `--root` — the adopter's
// own repository. It NEVER pushes, triggers a workflow, cuts a tag, edits the
// platform install cache, or runs mutating infra. Moving the INSTALLED plugin
// (`/plugin`) is the adopter's own step; this tool PRINTS the command it would run
// and never executes it. `--to-installed` edits the marketplace ref committed in
// `.claude/settings.json`; it never touches the install.
//
// USAGE:
//
//	upgrade-assay --root <adopter-repo> [--to vX.Y.Z] [--dry-run] [--releases <dir>]
//	              [--fetch] [--release-home <owner/repo>]
//	              [--adopt-umbrella-from-pins]
//	upgrade-assay --root <adopter-repo> --to-installed --fetch [--dry-run] [--receipt <file>]
//	upgrade-assay --version
//
// EXIT CODES — each refusal is a first-class outcome with a distinct code, never
// generic error text:
//
//	0  applied, previewed (dry-run), or an idempotent "already at" no-op
//	5  refused: the marker's records are known-inconsistent (they disagree), or
//	            under --adopt-umbrella-from-pins a pinned sha256 differs from the
//	            digest the inferred release publishes. Under --to-installed also: the
//	            committed plugin ref is not a release tag, a local copy of the target's
//	            composition disagrees with the attested one, or the pin check is not
//	            clean after the writes (both files are restored)
//	6  refused: the current umbrella version could not be determined (under
//	            --adopt-umbrella-from-pins: the per-artifact pins do not prove one
//	            umbrella — mixed or legacy tags, an unlisted asset, no eligible
//	            line, or no loadable checksums.txt for their tag)
//	7  refused: the target is not a bare umbrella version (a per-artifact tag,
//	            or a malformed version) — the verb moves the whole umbrella; also a
//	            flag that does not go with the others given
//	8  refused: the target names no published umbrella release (unsupported /
//	            could-not — never a nearest-match guess), or --to-installed was given
//	            without --fetch
//	9  refused: the target resolves but its artifacts are unavailable (an older
//	            release pruned from the cache and no longer fetchable), or its
//	            checksums.txt lists no <artifact>-linux-amd64 asset for a bare pin
//	            line the pin file carries (errBarePinAssetMissing); under --to-installed,
//	            no asset for any pin line that would move
//	10 refused: a local write (.assay-versions; under --to-installed also the
//	            settings file or the receipt) failed (a filesystem refusal in
//	            the adopter's own repo — not an artifacts-availability problem)
//	11 refused: a checksums.txt fetched under --fetch, for the release pinned now or
//	            for the target, carries no attestation that verifies, or is not
//	            bound to the requested tag (attested.go); also --to-installed with a
//	            --release-home other than the default
//	12 refused: --to-installed has no release to catch up to: the running build is
//	            unstamped, a hotfix or not a release, the install is behind the pin, or
//	            the span carries a migration (catchup.go)
//
// APPLY ORDER — migrations first, optional Cursor placement next, re-pin last. apply() runs the in-span migrations
// BEFORE advancing the version marker in .assay-versions, and re-pins only once they
// all succeed. This keeps a mid-migration failure recoverable: the marker stays at
// `from`, so a re-run re-selects and retries the outstanding migrations (they are
// idempotent) rather than reading a marker already advanced to `target` and taking
// the "already at" no-op — which would strand the half-done work permanently. That
// stranding is exactly the "corrupts state rather than failing" outcome this command
// exists to avoid.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/cursorbundle"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"gopkg.in/yaml.v3"
)

// upgrade-assay exit codes — the refusal spine, one distinct code per outcome so a
// caller can branch on the process result alone. 0/5/6 reuse the deskkit contract
// (ExitOK / ExitRefused / ExitUnverifiable); 7 to 12 are this verb's own refusal
// kinds, following deskpins' precedent of local validator codes above the shared
// set.
const (
	exitOK               = deskkit.ExitOK           // 0
	exitInconsistent     = deskkit.ExitRefused      // 5  marker known-inconsistent
	exitUndetermined     = deskkit.ExitUnverifiable // 6  marker could-not-determine
	exitWrongVersionKind = 7                        // 7  not a bare umbrella version
	exitUnknownTarget    = 8                        // 8  no such published umbrella
	exitArtifactsGone    = 9                        // 9  target resolves, artifacts unavailable
	exitLocalWriteFailed = 10                       // 10 a local write to .assay-versions failed
	exitUnattested       = 11                       // 11 a fetched checksums.txt is unattested or not bound to its tag
	exitNoCatchupTarget  = 12                       // 12 --to-installed has no release to catch up to
)

const usage = `upgrade-assay — move an adopter to latest-stable or a named umbrella version.

usage:
  upgrade-assay --root <adopter-repo> [--to vX.Y.Z] [--dry-run] [--releases <dir>]
                [--fetch] [--release-home <owner/repo>]
                [--harness cursor] [--forge github|gitlab] [--check]
                [--adopt-umbrella-from-pins]
  upgrade-assay --root <adopter-repo> --to-installed --fetch [--dry-run]
                [--receipt <file>]
  upgrade-assay --version

verbs:
  --to omitted     move to LATEST STABLE (highest umbrella materialised under
                   <releases>, or the release home's latest under --fetch)
  --to vX.Y.Z      move to a NAMED bare umbrella version
  --to-installed   CATCH UP: re-pin to the release this binary was built from. It
                   needs --fetch, reads only the attested checksums.txt of the
                   default release home, and writes two files: .assay-versions and
                   the plugin ref in .claude/settings.json (when one is pinned).
                   It refuses (12) an unstamped, hotfix or non-release build, an
                   install behind the pin, and a span with a migration (use --to).
                   --receipt writes a markdown record of the run for a PR body.

compositions:      <releases>/<vX.Y.Z>.yaml when authored; else DERIVED from the
                   release's checksums.txt — <releases>/<vX.Y.Z>.checksums.txt when
                   materialised (offline), else — only under --fetch — fetched
                   from the release home, the URL printed to stderr first.
                   Without --fetch the verb never reaches the network.
                   A fetched checksums.txt must carry the release workflow's
                   attestation and be bound to the requested tag, or the run
                   refuses (11). v1.0.62 is the first release with one. For an
                   older release, the one pinned now included, save its
                   checksums.txt as <releases>/<vX.Y.Z>.checksums.txt first: a
                   materialised file is NOT verified. Never do that for a
                   file that was fetched and failed the check.

  A per-artifact tag (e.g. statusgen/v0.13.0) is NOT a target: the verb moves the
  whole umbrella, never one artifact. Bare umbrella versions only.

no umbrella line: .assay-versions with per-artifact lines but no "assay vX.Y.Z"
                   line (a stock install) is could-not-determine (exit 6).
  --adopt-umbrella-from-pins  opt in to infer the current umbrella from those
                   lines: every eligible line (not -source, not "same-tag:
                   exempt") must pin ONE bare tag T, and every sha256 must equal
                   the digest T's checksums.txt publishes for that asset (a bare
                   line: <artifact>-linux-amd64). The evidence is printed; the
                   re-pin writes the missing "assay <target>" line. A digest
                   mismatch refuses (5); any other gap refuses (6). Never a guess.

Cursor:           --harness cursor verifies the selected release's bundle digest,
                   internal version and closed manifest, then previews/applies
                   managed files. Unrelated Cursor files and AGENTS.md outside
                   Assay bindings are preserved. Local modifications refuse.
                   --check is read-only and exits 1 for placement/marker drift.
                   Legacy releases without a bundle refuse; no floating source
                   is substituted. Integrity is checked, not build provenance.

exit: 0 ok/dry-run/already-at · 5 inconsistent · 6 undetermined ·
      7 not-a-bare-umbrella · 8 no-such-release · 9 artifacts-unavailable ·
      10 local-write-failed · 11 fetched-checksums-unattested ·
      12 no-catch-up-target

There is no rollback: the platform has no downgrade verb and prunes cached prior
versions after ~14 days. Moving to an older named version re-points and
re-resolves; it is not a rollback, and an artifact older than ~2 weeks may be
unavailable.`

// bareUmbrella is the grammar of a resolvable target: a STRICT bare vMAJOR.MINOR.PATCH
// (no leading zeros), with no `<component>/` prefix. The prefix is what separates a
// per-artifact tag (refused) from an umbrella version (resolvable).
var bareUmbrella = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func main() {
	os.Exit(deskkit.PerfRun("upgrade-assay", nil, os.Args[1:], func([]string) int {
		return run(os.Args[1:], os.Stdout, os.Stderr)
	}))
}

// deps is what a run takes from outside the process. Tests change the fetchers and
// the trusted root; the verified fetch between them (attested.go) is never replaced.
type deps struct {
	fetch       deskkit.Fetcher
	cursorFetch deskkit.Fetcher
	root        releaseattest.Root
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWith(args, stdout, stderr, deps{
		fetch:       deskkit.HTTPFetch,
		cursorFetch: deskkit.HTTPFetchCursorBundle,
		root:        releaseattest.Embedded(),
	})
}

// versionLine is the --version answer, which a catch-up receipt repeats.
func versionLine() string {
	sha, built := deskkit.Version()
	return fmt.Sprintf("upgrade-assay sourceSHA=%s builtAt=%s releaseTag=%s", sha, built, deskkit.ReleaseTagOrDev())
}

func runWith(args []string, stdout, stderr io.Writer, d deps) int {
	fs := flag.NewFlagSet("upgrade-assay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		root     = fs.String("root", ".", "adopter repo root holding .assay-versions")
		to       = fs.String("to", "", "target bare umbrella version vX.Y.Z (omit for latest stable)")
		dryRun   = fs.Bool("dry-run", false, "preview only; write nothing")
		releases = fs.String("releases", "", "materialised composition-manifest / checksums dir (default <root>/releases)")
		home     = fs.String("release-home", deskkit.DefaultReleaseHome, "release home <owner>/<repo> whose checksums.txt derives a composition")
		fetch    = fs.Bool("fetch", false, "allow fetching checksums.txt / latest from the release home (default: local files only)")
		version  = fs.Bool("version", false, "print version and exit")
		harness  = fs.String("harness", "", "cursor to upgrade generated Cursor placement alongside the selected umbrella")
		forge    = fs.String("forge", "github", "Cursor bindings transport: github or gitlab")
		check    = fs.Bool("check", false, "read-only selected-version Cursor placement check; requires --harness cursor")
		adopt    = fs.Bool("adopt-umbrella-from-pins", false, "when .assay-versions has no `assay` umbrella line, infer it from the per-artifact pins after verifying every digest against that release's checksums.txt")

		installed = fs.Bool("to-installed", false, "catch up: re-pin to the release this binary was built from; requires --fetch")
		receipt   = fs.String("receipt", "", "with --to-installed: write a markdown record of the applied catch-up to this file")
	)
	fs.Usage = func() { _, _ = fmt.Fprintln(stderr, usage) }
	if err := fs.Parse(args); err != nil {
		return exitWrongVersionKind
	}

	if *version {
		_, _ = fmt.Fprintln(stdout, versionLine())
		return exitOK
	}

	if (*harness != "" && *harness != "cursor") || (*check && *harness != "cursor") || (*check && *dryRun) || (*harness == "cursor" && *forge != "github" && *forge != "gitlab") {
		_, _ = fmt.Fprintln(stderr, "upgrade-assay: choose --harness cursor with --forge github|gitlab and at most one of --dry-run or --check")
		return exitWrongVersionKind
	}

	relDir := *releases
	if relDir == "" {
		relDir = filepath.Join(*root, deskkit.ReleasesDir)
	}
	src := deskkit.CompositionSource{ReleasesDir: relDir, ReleaseHome: *home, Announce: stderr}
	if *fetch {
		src.Fetch = attestedFetch{home: *home, fetch: d.fetch, root: d.root, announce: stderr}.fetchURL
		src.CursorFetch = d.cursorFetch
	}

	if *receipt != "" && (!*installed || *dryRun) {
		_, _ = fmt.Fprintln(stderr, "upgrade-assay: refusing — --receipt records an applied catch-up; it goes only with --to-installed, and not with --dry-run.")
		return exitWrongVersionKind
	}
	if *installed {
		if *to != "" || *adopt || *harness != "" {
			_, _ = fmt.Fprintln(stderr, "upgrade-assay: refusing — --to-installed takes its target from the installed release and writes two files only; it does not go with --to, --adopt-umbrella-from-pins or --harness.")
			return exitWrongVersionKind
		}
		if !*fetch {
			_, _ = fmt.Fprintln(stderr, "upgrade-assay: refusing — --to-installed reads its digests only from the release home's attested checksums.txt; pass --fetch.")
			return exitUnknownTarget
		}
		return catchup{
			root: *root, relDir: relDir, dryRun: *dryRun, receipt: *receipt, src: src,
			release: attestedFetch{home: *home, fetch: d.fetch, root: d.root, announce: stderr},
			stdout:  stdout, stderr: stderr,
		}.run(deskkit.ReleaseTag)
	}

	// ── 1. Target KIND — checked BEFORE the marker, so a per-artifact tag or a
	// malformed version is refused as a wrong-kind input regardless of what state
	// the adopter's records happen to be in. (If the marker ran first, a repo whose
	// records are inconsistent would mask this refusal behind exit 5.)
	target := *to
	if target != "" {
		if strings.Contains(target, "/") {
			_, _ = fmt.Fprintf(stderr,
				"upgrade-assay: refusing — %q is a per-artifact tag, not an umbrella version.\n"+
					"This verb moves the whole umbrella, never a single artifact. Name a bare\n"+
					"umbrella version instead, e.g. `--to v0.13.0`.\n", target)
			return exitWrongVersionKind
		}
		if !bareUmbrella.MatchString(target) {
			_, _ = fmt.Fprintf(stderr,
				"upgrade-assay: refusing — %q is not a bare umbrella version (want strict vX.Y.Z,\n"+
					"e.g. `--to v0.13.0`). Only bare umbrella versions resolve.\n", target)
			return exitWrongVersionKind
		}
	}

	// ── 2. Discover the published umbrella set the adopter has materialised — a
	// composition manifest or a checksums.txt under <releases>. This is the offline
	// stand-in for "what the release home has published"; when fetching is allowed
	// the release home itself is asked about a named target (step 3).
	published, err := discoverPublished(src)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — cannot read release manifests under %s: %v\n", relDir, err)
		return exitUnknownTarget
	}

	// ── 3. Resolve the target: latest stable, or the named one — and prove it is a
	// published umbrella. An unpublished bare version is an explicit unsupported /
	// could-not state, NEVER a nearest-match guess.
	if target == "" {
		if homeLatest, ok, lerr := src.LatestReleaseTag(); lerr != nil {
			_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — %v\n", lerr)
			return exitUnknownTarget
		} else if ok && bareUmbrella.MatchString(homeLatest) {
			if _, found, lerr := src.Load(homeLatest); refusedUnattested(stderr, *root, relDir, false, lerr) {
				return exitUnattested
			} else if lerr != nil {
				_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — %v\n", lerr)
				return exitUnknownTarget
			} else if found {
				published[homeLatest] = true
			}
		}
		latest, ok := latestOf(published)
		if !ok {
			_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — no published umbrella release is materialised under %s to resolve as latest stable (pass --fetch to ask the release home, or materialise releases/<tag>.checksums.txt).\n", relDir)
			return exitUnknownTarget
		}
		target = latest
	} else if !published[target] {
		_, found, lerr := src.Load(target)
		if refusedUnattested(stderr, *root, relDir, false, lerr) {
			return exitUnattested
		}
		if lerr != nil {
			_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — %s: %v\n", target, lerr)
			return exitUnknownTarget
		}
		if !found {
			_, _ = fmt.Fprintf(stderr,
				"upgrade-assay: refusing — %s names no published umbrella release (looked in: %s).\n"+
					"This is unsupported / could-not-resolve: the tool refuses rather than guessing\n"+
					"a neighbouring version. Name a published umbrella version.\n", target, src.Describe(target))
			return exitUnknownTarget
		}
	}

	// ── 4. Resolve FROM via the version marker — the three-state spine. deskkit.ReadMarker
	// IS the version marker (the code half of `deskversion`); this drives it,
	// never a second resolver.
	marker := deskkit.ReadMarkerFrom(*root, src)
	from := marker.Umbrella
	// adopted is true when FROM came from the verified per-artifact pins rather
	// than an umbrella line, so the re-pin writes the line even when from == target.
	adopted := false
	var adoptedComp deskkit.Composition
	switch marker.State {
	case deskkit.MarkerCouldNotDetermine:
		// An attestation refusal is a finding about the fetched file, not a gap in the
		// adopter's records, so it keeps its own code.
		if refusedUnattested(stderr, *root, relDir, true, marker.Err) {
			return exitUnattested
		}
		if !*adopt || !marker.NoUmbrellaLine {
			_, _ = fmt.Fprint(stdout, marker.Report())
			_, _ = fmt.Fprintln(stderr, "upgrade-assay: refusing — the current umbrella version could not be determined; not moving anything (no version is guessed).")
			switch {
			case marker.NoUmbrellaLine:
				_, _ = fmt.Fprintf(stderr, "upgrade-assay: %s carries no `assay` umbrella line. If its per-artifact lines all pin one bare release, re-run with --adopt-umbrella-from-pins: it adopts that release only after every pinned sha256 matches the release's published checksums.txt, and refuses otherwise.\n", deskkit.AssayVersionsFile)
			case *adopt:
				_, _ = fmt.Fprintln(stderr, "upgrade-assay: --adopt-umbrella-from-pins applies only when the pin file is readable and carries no `assay` umbrella line; this cause is not that one.")
			}
			return exitUndetermined
		}
		inf, ierr := deskkit.InferUmbrellaFromPins(*root, src)
		if refusedUnattested(stderr, *root, relDir, true, ierr) {
			return exitUnattested
		}
		if ierr != nil {
			_, _ = fmt.Fprint(stdout, marker.Report())
			_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — --adopt-umbrella-from-pins could not prove one umbrella from the pins: %v; not moving anything (no version is guessed).\n", ierr)
			return deskkit.ExitCodeOf(ierr) // 5 on a digest mismatch, 6 otherwise
		}
		_, _ = fmt.Fprint(stdout, inf.Evidence())
		from, adopted, adoptedComp = inf.Umbrella, true, inf.Composition
	case deskkit.MarkerInconsistent:
		_, _ = fmt.Fprint(stdout, marker.Report())
		_, _ = fmt.Fprintln(stderr, "upgrade-assay: refusing — the adopter's records are inconsistent (named above); resolve the disagreement before upgrading.")
		return exitInconsistent
	default:
		if *adopt {
			_, _ = fmt.Fprintf(stderr, "upgrade-assay: note — --adopt-umbrella-from-pins has no effect: %s already carries the umbrella line (%s).\n", deskkit.AssayVersionsFile, from)
		}
	}

	// ── 5. Idempotent no-op: already at the target. An adopted umbrella is never a
	// no-op: the umbrella line is still missing, and the re-pin writes it.
	if from == target && *harness != "cursor" && !adopted {
		_, _ = fmt.Fprintf(stdout, "upgrade-assay: already at %s — nothing to do (no migrations re-run, nothing re-pinned).\n", target)
		return exitOK
	}

	// Load the two compositions (both are published; the marker already proved the
	// `from` composition readable). deskkit.CompositionSource is the shared reader —
	// the authoritative artifact/tag list, not a reimplementation.
	fromComp, found, err := adoptedComp, true, error(nil)
	if !adopted { // an adopted umbrella's composition is already loaded (and verified)
		fromComp, found, err = src.Load(from)
	}
	if refusedUnattested(stderr, *root, relDir, true, err) {
		return exitUnattested
	}
	if err != nil || !found {
		_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — cannot read the current composition for %s: %v\n", from, err)
		return exitUndetermined
	}
	toComp, found, err := src.Load(target)
	if refusedUnattested(stderr, *root, relDir, false, err) {
		return exitUnattested
	}
	if err != nil || !found {
		_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — cannot read the target composition for %s: %v\n", target, err)
		return exitArtifactsGone
	}
	if toComp.Origin != "" {
		_, _ = fmt.Fprintf(stdout, "target composition derived from %s\n", toComp.Origin)
	}

	var cursorPlan *cursorbundle.Plan
	if *harness == "cursor" {
		if toComp.Umbrella != target {
			_, _ = fmt.Fprintln(stderr, "upgrade-assay: selected Cursor composition version mismatch")
			return exitArtifactsGone
		}
		bundle, cleanup, err := cursorbundle.Acquire(src, toComp)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "upgrade-assay: refusing Cursor upgrade:", err)
			return exitArtifactsGone
		}
		defer cleanup()
		opts := cursorbundle.Options{BundleDir: bundle, RepoRoot: *root, Forge: *forge}
		// The copy-skills inventory names the release its payload came from (#4775).
		if installed, err := cursorbundle.InstalledVersion(*root); err == nil && installed != "" {
			_, _ = fmt.Fprintf(stdout, "Cursor inventory records plugin v%s; selected %s\n", installed, target)
		}
		if *check {
			findings, err := cursorbundle.Check(opts)
			if err != nil {
				_, _ = fmt.Fprintln(stderr, "upgrade-assay: could-not-check Cursor placement:", err)
				return exitArtifactsGone
			}
			for _, finding := range findings {
				_, _ = fmt.Fprintln(stdout, finding)
			}
			if from != target {
				_, _ = fmt.Fprintf(stdout, "umbrella marker differs: %s, selected %s\n", from, target)
			}
			// The host's Cursor CLI attribution is reported, never edited, and never changes
			// the --check verdict, which is about the placement and the marker alone.
			if len(findings) > 0 || from != target {
				cursorbundle.CheckAttribution().Write(stdout, stderr)
				return 1
			}
			_, _ = fmt.Fprintf(stdout, "Cursor placement and umbrella marker match %s (integrity verified; provenance not asserted)\n", target)
			cursorbundle.CheckAttribution().Write(stdout, stderr)
			return exitOK
		}
		cursorPlan, err = cursorbundle.Prepare(opts)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "upgrade-assay: refusing Cursor update before migration:", err)
			return exitArtifactsGone
		}
		_, _ = fmt.Fprintf(stdout, "Cursor bundle %s: published SHA-256, internal version and closed manifest verified (integrity, not provenance)\n", target)
		cursorbundle.CheckAttribution().Write(stdout, stderr)
	}

	// Direction: forward (from < target) runs migrations; a move to an OLDER umbrella
	// is a re-point + re-resolve, honestly NOT a rollback — no forward migration is
	// reversed.
	// A current tag with no release order counts as forward, so that SelectMigrations
	// judges it: read as "not forward" it would skip the span's migrations unsaid.
	order, ordered := deskkit.CompareReleaseTags(from, target)
	forward := !ordered || order < 0

	deltas := artifactDeltas(*root, fromComp, toComp)

	var selected []deskkit.Migration
	if forward {
		migs, err := deskkit.LoadMigrations(filepath.Join(*root, deskkit.MigrationsDir))
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return deskkit.ExitCodeOf(err)
		}
		selected, err = deskkit.SelectMigrations(migs, from, target)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return deskkit.ExitCodeOf(err)
		}
	}

	// Compute the re-pin up front (writing nothing) so a target whose checksums.txt
	// cannot digest a bare CI-facing line refuses BEFORE any migration runs — in a
	// dry-run and an apply alike — rather than after the migrations have committed.
	// The probe passes io.Discard: apply's real re-pin prints the carry-forward warnings
	// once, and a dry-run (which writes nothing) prints none.
	if _, _, err := repinContent(*root, relDir, target, toComp, io.Discard); errors.Is(err, errBarePinAssetMissing) {
		_, _ = fmt.Fprintf(stderr, "upgrade-assay: refusing — %v; nothing was migrated or re-pinned.\n", err)
		return exitArtifactsGone
	}

	if *dryRun {
		if cursorPlan != nil {
			cursorPlan.Report(stdout)
		}
		code := dryRunReport(stdout, *root, from, target, forward, deltas, selected, cursorPlan != nil)
		if adopted && code == exitOK {
			_, _ = fmt.Fprintf(stdout, "would add the umbrella line `%s %s` to %s (it has none today).\n", deskkit.UmbrellaArtifact, target, deskkit.AssayVersionsFile)
		}
		return code
	}
	return apply(stdout, stderr, *root, relDir, from, target, forward, deltas, selected, toComp, cursorPlan)
}

// dryRunReport prints exactly what an apply would do and writes NOTHING. The literal
// tokens "would run" and "release note" appear here so an adopter previews both the
// migrations and the notes for the span before consenting.
func dryRunReport(stdout io.Writer, root, from, target string, forward bool, deltas []delta, selected []deskkit.Migration, cursor bool) int {
	fmt.Fprintf(stdout, "upgrade-assay: DRY-RUN — would move umbrella %s -> %s (writing nothing).\n", from, target)
	if !forward && from != target {
		fmt.Fprintf(stdout, "note: %s is BELOW the current %s — this would re-point and re-resolve, which is NOT a rollback; forward migrations are not reversed.\n", target, from)
	}
	printDeltas(stdout, deltas)

	if len(selected) == 0 {
		fmt.Fprintln(stdout, "migrations that would run: none for this span (a clean no-op).")
	} else {
		fmt.Fprintf(stdout, "migrations that would run (%d):\n", len(selected))
		actions, _ := deskkit.RunMigrations(root, selected, true)
		for _, m := range selected {
			fmt.Fprintf(stdout, "  - %s (%s -> %s)\n", m.ID, m.From, m.To)
		}
		for _, a := range actions {
			fmt.Fprintf(stdout, "    [%s] %s\n", a.Migration, a.Desc)
		}
	}

	printReleaseNotes(stdout, from, target, selected)
	if !cursor {
		printReresolve(stdout, target)
	}
	return exitOK
}

// apply performs the move for real against the adopter repo: run the migrations,
// then — only once they all succeed — re-pin .assay-versions, and finally print the
// marketplace re-resolve command the adopter runs (this tool never executes it).
//
// ORDER MATTERS: migrations run BEFORE the version marker is advanced. If a migration
// fails part-way (an I/O error mid-append, or a later step of a multi-step span), we
// return non-zero with the marker still at `from`, so a re-run re-selects and retries
// the outstanding work — the ensure-line steps are idempotent, so the completed ones
// no-op. Re-pinning first would advance the marker past `from`; a re-run would then
// read `from == target` and take the "already at … nothing to do" no-op, stranding
// the half-done migration permanently. That is the "corrupts state rather than
// failing" outcome this command exists to avoid.
func apply(stdout, stderr io.Writer, root, relDir, from, target string, forward bool, deltas []delta, selected []deskkit.Migration, toComp deskkit.Composition, cursorPlan *cursorbundle.Plan) int {
	fmt.Fprintf(stdout, "upgrade-assay: moving umbrella %s -> %s.\n", from, target)
	if !forward && from != target {
		fmt.Fprintf(stdout, "note: %s is BELOW the current %s — re-pointing and re-resolving, which is NOT a rollback; forward migrations are not reversed.\n", target, from)
	}
	printDeltas(stdout, deltas)

	// ── Migrations FIRST — the marker stays at `from` until every migration commits,
	// so a mid-migration failure is recoverable by a re-run rather than stranded.
	if len(selected) == 0 {
		fmt.Fprintln(stdout, "migrations: none for this span (a clean no-op).")
	} else {
		actions, err := deskkit.RunMigrations(root, selected, false)
		if err != nil {
			fmt.Fprintln(stderr, err.Error())
			fmt.Fprintf(stderr, "upgrade-assay: refusing — a migration failed before the version marker was advanced; %s still reads %s, so re-running retries the outstanding migrations (nothing was re-pinned).\n", deskkit.AssayVersionsFile, from)
			return deskkit.ExitCodeOf(err)
		}
		fmt.Fprintf(stdout, "migrations applied (%d):\n", len(selected))
		for _, a := range actions {
			fmt.Fprintf(stdout, "  [%s] %s\n", a.Migration, a.Desc)
		}
	}

	if cursorPlan != nil {
		if err := cursorPlan.Apply(stdout); err != nil {
			fmt.Fprintf(stderr, "upgrade-assay: Cursor placement failed; umbrella marker remains %s: %v\n", from, err)
			return exitLocalWriteFailed
		}
	}

	// ── Re-pin LAST — advance the version marker only now that the migrations have
	// all committed.
	if err := repin(root, relDir, target, toComp, stderr); err != nil {
		fmt.Fprintf(stderr, "upgrade-assay: refusing — the migrations applied but the local write to %s failed: %v\n", deskkit.AssayVersionsFile, err)
		return exitLocalWriteFailed
	}
	fmt.Fprintf(stdout, "re-pinned %s to umbrella %s and its artifact tags.\n", deskkit.AssayVersionsFile, target)

	printReleaseNotes(stdout, from, target, selected)
	if cursorPlan == nil {
		printReresolve(stdout, target)
	}
	return exitOK
}

// printReleaseNotes surfaces the human "what changed" bodies of the migrations in
// the span — the release notes, sourced from the migration files themselves, never
// synthesised. Absent notes are reported as absent.
func printReleaseNotes(stdout io.Writer, from, target string, selected []deskkit.Migration) {
	fmt.Fprintf(stdout, "release notes for %s -> %s:\n", from, target)
	if len(selected) == 0 {
		fmt.Fprintln(stdout, "  (none recorded for this span — reported as absent, not synthesised.)")
		return
	}
	for _, m := range selected {
		fmt.Fprintf(stdout, "  --- %s (%s -> %s) ---\n", m.ID, m.From, m.To)
		notes := strings.TrimSpace(m.Notes)
		if notes == "" {
			fmt.Fprintln(stdout, "  (this migration records no `what changed` note — reported as absent.)")
			continue
		}
		for _, line := range strings.Split(notes, "\n") {
			fmt.Fprintf(stdout, "  %s\n", line)
		}
	}
}

// printReresolve prints the marketplace re-point command the adopter runs to
// re-resolve the plugin at the target ref. This tool NEVER runs it — re-pointing
// the marketplace is the adopter's own `/plugin` step.
func printReresolve(stdout io.Writer, target string) {
	fmt.Fprintln(stdout, "next (you run this — upgrade-assay never changes the installed plugin for you):")
	fmt.Fprintf(stdout, "  /plugin marketplace add medici-finance/assay@%s\n", target)
	fmt.Fprintln(stdout, "  /plugin update assay@assay")
}

// delta is one artifact's version change between the from- and to-compositions.
// Pinned records whether the adopter's pin file carries the artifact under any
// line shape: a DERIVED composition names everything the release ships, so a
// component the adopter never installed still appears in the delta — flagged, so
// the preview does not read as if a re-pin will touch it.
type delta struct {
	Artifact string
	FromTag  string
	ToTag    string
	Pinned   bool
}

func artifactDeltas(root string, fromComp, toComp deskkit.Composition) []delta {
	var out []delta
	for _, a := range toComp.Artifacts {
		name := a.ArtifactName()
		if name == "" {
			continue
		}
		fromTag, _ := fromComp.TagFor(name)
		_, pinned, perr := deskkit.ComponentPinTag(root, name)
		out = append(out, delta{Artifact: name, FromTag: fromTag, ToTag: a.Tag, Pinned: pinned && perr == nil})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Artifact < out[j].Artifact })
	return out
}

func printDeltas(stdout io.Writer, deltas []delta) {
	fmt.Fprintln(stdout, "artifact version deltas:")
	for _, d := range deltas {
		fromTag := d.FromTag
		if fromTag == "" {
			fromTag = "(not currently pinned)"
		}
		suffix := ""
		if !d.Pinned {
			suffix = " (not pinned here — no line to re-pin)"
		}
		if d.FromTag == d.ToTag {
			fmt.Fprintf(stdout, "  - %s %s (unchanged)%s\n", d.Artifact, d.ToTag, suffix)
		} else {
			fmt.Fprintf(stdout, "  - %s %s -> %s%s\n", d.Artifact, fromTag, d.ToTag, suffix)
		}
	}
}

// ── target discovery (target selection, NOT a from-resolver) ────────────────────

// discoverPublished returns the set of bare umbrella versions the adopter has
// materialised under the source's releases dir — a composition manifest OR a
// checksums.txt per umbrella. A missing dir is an empty set, not an error (an
// adopter with nothing materialised resolves a target against the release home
// instead, when fetching is allowed).
func discoverPublished(src deskkit.CompositionSource) (map[string]bool, error) {
	return src.LocalUmbrellas(bareUmbrella.MatchString)
}

func latestOf(published map[string]bool) (string, bool) {
	best := ""
	for tag := range published {
		if !bareUmbrella.MatchString(tag) {
			continue
		}
		if order, ok := deskkit.CompareReleaseTags(tag, best); !ok || order > 0 { // !ok: the first one
			best = tag
		}
	}
	return best, best != ""
}

// ── re-pin ──────────────────────────────────────────────────────────────────────

// ciPinPlatform is the platform a BARE pin line (`statusgen <tag> <sha256>`, no
// platform suffix) is the digest of. The bare line is the CI-facing pin: CI's
// download-and-verify step checks it against the linux-amd64 asset (the adopter
// scaffold marks it `# linux-amd64 (CI-built)`), so its digest is always that asset's,
// whatever host the verb happens to run on.
const ciPinPlatform = "linux-amd64"

// errBarePinAssetMissing is the named refusal for a derived composition whose
// checksums.txt lists no `<component>-linux-amd64` asset for a component the pin
// file carries a bare line for. The bare line is never filled from another
// platform's digest — a wrong digest there turns CI red (or, worse, verifies the
// wrong binary), so the verb refuses before it writes anything.
var errBarePinAssetMissing = errors.New("checksums.txt lists no linux-amd64 asset for a bare (CI-facing) pin line")

// repin rewrites <root>/.assay-versions so the umbrella line names target and each
// artifact line the target composition names carries the target's tag. A line is
// matched to a composition component through deskkit.ComponentOf, so a per-platform
// line (`statusgen-darwin-arm64`, `desk-tools-windows-amd64.tar.gz`) moves with its
// component exactly as the bare line does.
//
// The digest (field 3) is sourced, in order: a DERIVED composition's per-asset
// sha256 for that exact pin-line name (the value checksums.txt publishes for that
// asset — the only correct digest for a platform line, since each platform's asset
// hashes differently). A BARE line is the CI-facing pin, so under a derived
// composition it takes the `<component>-linux-amd64` asset's digest, selected by
// NAME — never by position in checksums.txt and never by this host's platform — and
// a checksums.txt without that asset is the errBarePinAssetMissing refusal. Under a
// hand-authored manifest a bare line takes the manifest's per-component `sha256:`.
// When none of those names a digest, the adopter's existing digest is carried
// forward with a warning (the tool never fabricates a digest silently). Comments,
// blank lines and lines the composition does not name are preserved verbatim, and a
// rewritten line keeps its trailing `# …` comment. A file with no umbrella line (an
// adopted umbrella, --adopt-umbrella-from-pins) gains `assay <target>` before its
// first data line.
func repin(root, relDir, target string, toComp deskkit.Composition, warn io.Writer) error {
	path, out, err := repinContent(root, relDir, target, toComp, warn)
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o644)
}

// repinContent computes the re-pinned .assay-versions WITHOUT writing it, so the
// caller can surface a refusal (errBarePinAssetMissing) before any migration runs.
// Carry-forward warnings go to warn; the up-front probe passes io.Discard so each
// warning is printed once, by the real re-pin.
func repinContent(root, relDir, target string, toComp deskkit.Composition, warn io.Writer) (string, []byte, error) {
	path := filepath.Join(root, deskkit.AssayVersionsFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return path, nil, err
	}
	shas, _ := readShas(relDir, target) // best-effort; empty on any read/parse miss

	// Map artifact name -> target tag from the authoritative shared reader.
	tagFor := map[string]string{}
	for _, a := range toComp.Artifacts {
		if n := a.ArtifactName(); n != "" {
			tagFor[n] = a.Tag
		}
	}

	lines := strings.Split(string(raw), "\n")
	umbrellaSeen := false
	firstData := -1 // index of the first data line: where a missing umbrella line goes
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		data, comment := splitTrailingComment(trimmed)
		fields := strings.Fields(data)
		if len(fields) == 0 {
			continue
		}
		if firstData < 0 {
			firstData = i
		}
		name := fields[0]
		if name == deskkit.UmbrellaArtifact {
			lines[i] = deskkit.UmbrellaArtifact + " " + target + comment
			umbrellaSeen = true
			continue
		}
		if strings.HasSuffix(name, "-source") {
			continue // a source pin moves with its own channel-D lane, never a release digest
		}
		component := deskkit.ComponentOf(name)
		newTag, ok := tagFor[component]
		if !ok {
			continue // artifact not part of this umbrella — leave untouched
		}
		sha := ""
		if len(fields) >= 3 {
			sha = fields[2]
		}
		s, derr := digestFor(name, component, toComp, shas)
		if derr != nil {
			return path, nil, derr
		}
		if s != "" {
			sha = s
		} else {
			fmt.Fprintf(warn, "upgrade-assay: warning — target composition names no sha256 for %s; carrying the existing digest forward (refresh it from the release home's published sha256).\n", name)
		}
		lines[i] = fmt.Sprintf("%s %s %s", name, newTag, sha) + comment
	}
	if !umbrellaSeen {
		// No umbrella line (the --adopt-umbrella-from-pins path): write one, in the
		// conventional place — after the header comments, before the first artifact
		// line — or at the end of a file with no data line.
		umbrella := deskkit.UmbrellaArtifact + " " + target
		at := firstData
		if at < 0 {
			at = len(lines)
			if at > 0 && lines[at-1] == "" {
				at-- // keep the file's trailing newline last
			}
		}
		lines = append(lines[:at], append([]string{umbrella}, lines[at:]...)...)
	}
	return path, []byte(strings.Join(lines, "\n")), nil
}

// splitTrailingComment splits a pin line into its data part and its trailing
// `# …` comment. The comment is returned WITH the whitespace that separated it
// from the data, so a rewritten line keeps the adopter's spacing; a line with no
// comment returns ("line", ""). A `#` counts only at the start of a whitespace-
// separated field — a `#` inside a field is data, not a comment.
func splitTrailingComment(line string) (data, comment string) {
	for i := 0; i < len(line); i++ {
		if line[i] != '#' || (i > 0 && line[i-1] != ' ' && line[i-1] != '\t') {
			continue
		}
		j := i
		for j > 0 && (line[j-1] == ' ' || line[j-1] == '\t') {
			j--
		}
		return line[:j], line[j:]
	}
	return line, ""
}

// digestFor picks the digest a re-pinned line carries (see repin for the order).
// A per-platform line takes ONLY its own asset's derived digest — a component-level
// `sha256:` from a hand-authored manifest is some one platform's digest and would be
// wrong for every other platform's line. A bare line under a derived composition
// takes ONLY the `<component>-linux-amd64` asset's digest, by name; its absence is
// errBarePinAssetMissing, never a fall-back to another platform's digest.
func digestFor(name, component string, toComp deskkit.Composition, manifestShas map[string]string) (string, error) {
	if name != component {
		return toComp.AssetSHA256[name], nil // a platform line: its own asset, or carry forward
	}
	if toComp.Derived {
		ciAsset := component + "-" + ciPinPlatform
		if s := toComp.AssetSHA256[ciAsset]; s != "" {
			return s, nil
		}
		return "", fmt.Errorf("%w: the bare `%s` line needs %s, which the %s checksums.txt does not list", errBarePinAssetMissing, component, ciAsset, toComp.Umbrella)
	}
	return manifestShas[component], nil
}

// compForShas is a supplementary read of the composition manifest for its per-artifact
// `sha256:` digests — the one field deskkit.LoadComposition (which yields the
// authoritative tags) does not surface. It is a detail read, not a second resolver.
type compForShas struct {
	Artifacts []struct {
		Artifact string `yaml:"artifact"`
		Tag      string `yaml:"tag"`
		SHA256   string `yaml:"sha256"`
	} `yaml:"artifacts"`
}

func readShas(releasesDir, umbrellaTag string) (map[string]string, error) {
	name := strings.ReplaceAll(umbrellaTag, "/", "-") + ".yaml"
	raw, err := os.ReadFile(filepath.Join(releasesDir, name))
	if err != nil {
		return nil, err
	}
	var c compForShas
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, a := range c.Artifacts {
		n := a.Artifact
		if n == "" && strings.Contains(a.Tag, "/") {
			n = a.Tag[:strings.IndexByte(a.Tag, '/')]
		}
		if n != "" && a.SHA256 != "" {
			out[n] = a.SHA256
		}
	}
	return out, nil
}
