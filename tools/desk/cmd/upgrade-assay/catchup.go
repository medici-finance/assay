package main

// catchup.go — `--to-installed`: re-pin a repo that lags the desk tools it already runs.
//
// The target is this binary's own release stamp, so nobody names a version or types a
// digest. The run then uses the ordinary re-pin (repinContent, apply) with three rules of
// its own:
//
//  1. The target's composition comes only from attestedFetch.load. A local copy that
//     disagrees with the attested file refuses the run; it never wins.
//  2. Two files are written, .assay-versions and the plugin ref in .claude/settings.json.
//     A migration edits other files, so a span that carries one is refused up front.
//  3. The ref is written first and the pin file last, so a run cut short leaves the old
//     pin and the next run finishes. A run that fails after a write restores both files.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// catchup is one --to-installed run over the adopter at root.
type catchup struct {
	root, relDir   string
	dryRun         bool
	receipt        string // "" writes none
	src            deskkit.CompositionSource
	release        attestedFetch
	stdout, stderr io.Writer
}

func (c catchup) refuse(code int, format string, a ...any) int {
	_, _ = fmt.Fprintf(c.stderr, "upgrade-assay: refusing — "+format+"\n", a...)
	return code
}

// noCatchupTarget says why tag, a release stamp without its `<artifact>/` prefix, is not a
// release to catch up to. "" means that it is one.
func noCatchupTarget(tag string) string {
	switch {
	case tag == "" || tag == "dev":
		return "this upgrade-assay is an unstamped build (dev): it has no release to catch up to. Install a released upgrade-assay and run again."
	case deskkit.IsHotfix(tag): // before the grammar case, which would refuse it with less to say
		return fmt.Sprintf("the installed release %s is a hotfix, and a hotfix is never a re-pin target. Install the release that carries the fix and run again.", tag)
	case !bareUmbrella.MatchString(tag):
		return fmt.Sprintf("the installed release stamp %q is not a release tag (want strict vX.Y.Z): it names no release to catch up to.", tag)
	}
	return ""
}

// run catches root up to the release named by stamp. Everything it can refuse without the
// network is refused before the first fetch, and everything it can refuse at all before
// the first write.
func (c catchup) run(stamp string) int {
	target := stamp
	if _, bare, prefixed := strings.Cut(stamp, "/"); prefixed {
		target = bare
	}
	if why := noCatchupTarget(target); why != "" {
		return c.refuse(exitNoCatchupTarget, "%s", why)
	}

	pinned, present, err := deskkit.UmbrellaPin(c.root)
	if err != nil {
		return c.refuse(exitUndetermined, "%v", err)
	}
	if !present {
		return c.refuse(exitUndetermined, "%s carries no `assay` umbrella line, so there is no pin to compare %s with. Adopt one through the ordinary upgrade: `--to %s --fetch --adopt-umbrella-from-pins`.", deskkit.AssayVersionsFile, target, target)
	}
	from := pinned[strings.LastIndex(pinned, "/")+1:]
	order, ok := deskkit.CompareReleaseTags(target, from)
	if !ok {
		return c.refuse(exitUndetermined, "the umbrella pin %q is not a release tag, so it cannot be ordered against the installed %s.", pinned, target)
	}
	if order < 0 {
		return c.refuse(exitNoCatchupTarget, "the installed release %s is behind this repo's pin %s. Install the pinned release; --to-installed never re-pins down.", target, from)
	}
	migs, err := deskkit.LoadMigrations(filepath.Join(c.root, deskkit.MigrationsDir))
	if err != nil {
		return c.refuse(deskkit.ExitCodeOf(err), "%v", err)
	}
	span, err := deskkit.SelectMigrations(migs, from, target)
	if err != nil {
		return c.refuse(deskkit.ExitCodeOf(err), "%v", err)
	}
	if len(span) > 0 {
		var names []string
		for _, m := range span {
			names = append(names, fmt.Sprintf("%s (%s -> %s)", m.ID, m.From, m.To))
		}
		return c.refuse(exitNoCatchupTarget, "%s -> %s carries %d migration(s): %s. A migration edits files that a catch-up does not write. Nothing was written. Run the ordinary upgrade instead: `upgrade-assay --root %s --to %s --fetch`.",
			from, target, len(span), strings.Join(names, ", "), deskkit.ShellQuote(c.root), target)
	}
	if home := c.release.home; home != deskkit.DefaultReleaseHome {
		return c.refuse(exitUnattested, "--to-installed reads only the default release home %s, not %q. A mirror stays available to the ordinary `--to` upgrade.", deskkit.DefaultReleaseHome, home)
	}

	plugin, perr := readPluginRef(c.root)
	if order == 0 {
		_, _ = fmt.Fprintf(c.stdout, "upgrade-assay: already at %s — nothing to do (nothing written).\n", target)
		if perr != nil {
			_, _ = fmt.Fprintf(c.stderr, "upgrade-assay: note — could not check the plugin ref: %v\n", perr)
		} else if plugin.pinned && plugin.ref != target {
			_, _ = fmt.Fprintf(c.stdout, "note: %s pins the plugin at %q, but the umbrella pin is %s; a catch-up does not move a plugin ref on its own.\n", settingsFile, plugin.ref, target)
		}
		return exitOK
	}
	if perr != nil {
		return c.refuse(exitInconsistent, "%v", perr)
	}
	if plugin.pinned && !bareUmbrella.MatchString(plugin.ref) {
		return c.refuse(exitInconsistent, "%s pins the plugin at %s = %q, which is not a release tag; --to-installed replaces only a bare vX.Y.Z ref.", settingsFile, strings.Join(pluginRefKey, "."), plugin.ref)
	}
	if c.receipt != "" && (sameFile(c.receipt, filepath.Join(c.root, deskkit.AssayVersionsFile)) || sameFile(c.receipt, plugin.path)) {
		return c.refuse(exitWrongVersionKind, "--receipt names a file that the catch-up itself writes.")
	}

	rel, err := c.release.load(target)
	if refusedUnattested(c.stderr, c.root, c.relDir, false, err) {
		return exitUnattested
	}
	if errors.Is(err, deskkit.ErrNotFound) {
		return c.refuse(exitUnknownTarget, "%s publishes no release %s: %v", deskkit.DefaultReleaseHome, target, err)
	}
	if err != nil {
		return c.refuse(exitArtifactsGone, "cannot read the checksums.txt of %s: %v", target, err)
	}
	if err := localDisagreement(c.relDir, target, rel); err != nil {
		return c.refuse(exitInconsistent, "%v. The attested file is the only source of a catch-up's digests: remove or correct the local file.", err)
	}

	// The release pinned now keeps the ordinary path's rule: a materialised file is the
	// adopter's own act, and a fetched one is verified.
	marker := deskkit.ReadMarkerFrom(c.root, c.src)
	if refusedUnattested(c.stderr, c.root, c.relDir, true, marker.Err) {
		return exitUnattested
	}
	if marker.State != deskkit.MarkerKnown {
		_, _ = fmt.Fprint(c.stdout, marker.Report())
		code := exitUndetermined
		if marker.State == deskkit.MarkerInconsistent {
			code = exitInconsistent
		}
		return c.refuse(code, "the current pins do not name one release (see above).")
	}
	fromComp, found, err := c.src.Load(marker.Umbrella)
	if refusedUnattested(c.stderr, c.root, c.relDir, true, err) {
		return exitUnattested
	}
	if err != nil || !found {
		return c.refuse(exitUndetermined, "cannot read the current composition for %s: %v", from, err)
	}

	pinPath := filepath.Join(c.root, deskkit.AssayVersionsFile)
	oldPins, err := os.ReadFile(pinPath)
	if err != nil {
		return c.refuse(exitUndetermined, "%v", err)
	}
	// repinContent warns when it carries an old digest forward. That digest would sit under
	// the new tag without being in the attested file, so here the warning is a refusal.
	var carried bytes.Buffer
	_, newPins, err := repinContent(c.root, c.relDir, target, rel.Composition, &carried)
	if err != nil {
		return c.refuse(exitArtifactsGone, "%v; nothing was re-pinned.", err)
	}
	if carried.Len() > 0 {
		return c.refuse(exitArtifactsGone, "the attested checksums.txt of %s lists no digest for a pin line that would move; nothing was re-pinned.\n%s", target, strings.TrimSpace(carried.String()))
	}

	_, _ = fmt.Fprintf(c.stdout, "target composition derived from %s\n", rel.Composition.Origin)
	deltas := artifactDeltas(c.root, fromComp, rel.Composition)
	if c.dryRun {
		_, _ = fmt.Fprintf(c.stdout, "plugin ref: %s\n", plugin.change(target))
		return dryRunReport(c.stdout, c.root, from, target, true, deltas, nil, false)
	}

	undo := func() {
		errs := []error{os.WriteFile(pinPath, oldPins, 0o644)}
		if plugin.pinned {
			errs = append(errs, os.WriteFile(plugin.path, plugin.raw, 0o644))
		}
		if err := errors.Join(errs...); err != nil {
			_, _ = fmt.Fprintf(c.stderr, "upgrade-assay: could NOT restore the files; restore them from version control: %v\n", err)
			return
		}
		_, _ = fmt.Fprintf(c.stderr, "upgrade-assay: restored %s and the plugin ref as they were.\n", deskkit.AssayVersionsFile)
	}
	if plugin.pinned && plugin.ref != target {
		if err := os.WriteFile(plugin.path, plugin.replace(target), 0o644); err != nil {
			undo()
			return c.refuse(exitLocalWriteFailed, "the local write to %s failed: %v", settingsFile, err)
		}
	}
	_, _ = fmt.Fprintf(c.stdout, "plugin ref: %s\n", plugin.change(target))
	if code := apply(c.stdout, c.stderr, c.root, c.relDir, from, target, true, deltas, nil, rel.Composition, nil); code != exitOK {
		undo()
		return code
	}
	check := deskkit.CheckPins(c.root)
	if check.State != deskkit.PinCheckedClean {
		undo()
		return c.refuse(exitInconsistent, "the re-pinned %s does not pass the pin check: %s\n  %s", deskkit.AssayVersionsFile, check.State, strings.Join(check.Reasons, "\n  "))
	}
	if c.receipt != "" {
		body := c.receiptBody(stamp, pinned, target, rel, plugin, changedPins(oldPins, newPins), check)
		if err := os.WriteFile(c.receipt, []byte(body), 0o644); err != nil {
			undo() // a second run would find the pin already moved and could write no receipt
			return c.refuse(exitLocalWriteFailed, "the receipt could not be written: %v", err)
		}
	}
	return exitOK
}

// localDisagreement reports a materialised file for tag that does not say what the attested
// release says. A missing file is no disagreement; one that cannot be read is.
func localDisagreement(relDir, tag string, rel attestedRelease) error {
	name := deskkit.ChecksumsFileName(tag)
	switch raw, err := os.ReadFile(filepath.Join(relDir, name)); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("cannot compare the local %s with the attested checksums.txt: %w", name, err)
	case sha256Hex(raw) != rel.SHA256:
		return fmt.Errorf("the local %s has sha256 %s, but the attested checksums.txt has %s", name, sha256Hex(raw), rel.SHA256)
	}

	name = deskkit.ManifestFileName(tag)
	if _, err := os.Lstat(filepath.Join(relDir, name)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	local, err := deskkit.LoadComposition(relDir, tag)
	if err != nil {
		return fmt.Errorf("cannot compare the local %s with the attested checksums.txt: %w", name, err)
	}
	for _, a := range local.Artifacts {
		if want, ok := rel.Composition.TagFor(a.ArtifactName()); !ok || !deskkit.SameReleaseTag(a.Tag, want) {
			return fmt.Errorf("the local %s names %s at %s, which the attested checksums.txt does not", name, a.ArtifactName(), a.Tag)
		}
	}
	shas, err := readShas(relDir, tag)
	if err != nil {
		return fmt.Errorf("cannot compare the local %s with the attested checksums.txt: %w", name, err)
	}
	for component, sha := range shas {
		listed := false
		for asset, want := range rel.Composition.AssetSHA256 {
			listed = listed || (want == sha && deskkit.ComponentOf(asset) == component)
		}
		if !listed {
			return fmt.Errorf("the local %s gives %s the sha256 %s, which the attested checksums.txt does not list for it", name, component, sha)
		}
	}
	return nil
}

// ── plugin ref ──────────────────────────────────────────────────────────────────

const settingsFile = ".claude/settings.json"

// pluginRefKey is the committed marketplace ref that `cellctl cycle` syncs installs to.
var pluginRefKey = []string{"extraKnownMarketplaces", "assay", "source", "ref"}

// pluginRef is the ref found in the settings file: its value, and the byte range its JSON
// string takes in raw.
type pluginRef struct {
	path       string
	raw        []byte
	pinned     bool // false: no settings file, or no such key in it
	ref        string
	start, end int
}

// replace returns the file with only the ref's value changed. A release tag needs no JSON
// escaping.
func (p pluginRef) replace(tag string) []byte {
	return bytes.Join([][]byte{p.raw[:p.start], p.raw[p.end:]}, []byte(`"`+tag+`"`))
}

func (p pluginRef) change(target string) string {
	switch {
	case !p.pinned:
		return "not pinned here"
	case p.ref == target:
		return "already " + target
	}
	return p.ref + " -> " + target
}

func readPluginRef(root string) (pluginRef, error) {
	p := pluginRef{path: filepath.Join(root, filepath.FromSlash(settingsFile))}
	raw, err := os.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if !json.Valid(raw) {
		return p, fmt.Errorf("%s is not valid JSON", settingsFile)
	}
	p.raw, p.end = raw, len(raw)
	for i, key := range pluginRefKey {
		start, end, found, err := jsonMember(raw[p.start:p.end], key)
		if err != nil {
			return p, fmt.Errorf("%s: %s: %w", settingsFile, strings.Join(pluginRefKey[:i+1], "."), err)
		}
		if !found {
			return p, nil
		}
		p.start, p.end = p.start+start, p.start+end
	}
	if err := json.Unmarshal(raw[p.start:p.end], &p.ref); err != nil || raw[p.start] != '"' {
		return p, fmt.Errorf("%s: %s is %s, not a string", settingsFile, strings.Join(pluginRefKey, "."), raw[p.start:p.end])
	}
	p.pinned = true
	return p, nil
}

// jsonMember locates the value of key in the JSON object obj, as offsets into obj. A value
// that is not an object has no members. A repeated key is an error: which one a reader
// takes is that reader's choice.
func jsonMember(obj []byte, key string) (start, end int, found bool, err error) {
	dec := json.NewDecoder(bytes.NewReader(obj))
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return 0, 0, false, err
	}
	for dec.More() {
		name, err := dec.Token()
		if err != nil {
			return 0, 0, false, err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return 0, 0, false, err
		}
		if name != key {
			continue
		}
		if found {
			return 0, 0, false, errors.New("the key appears twice")
		}
		found, end = true, int(dec.InputOffset())
		start = end - len(value)
	}
	return start, end, found, nil
}

// sameFile reports whether a and b name one file, whether or not it exists yet.
func sameFile(a, b string) bool {
	if fa, err := os.Stat(a); err == nil {
		fb, err := os.Stat(b)
		return err == nil && os.SameFile(fa, fb)
	}
	aa, aerr := filepath.Abs(a)
	ab, berr := filepath.Abs(b)
	return aerr == nil && berr == nil && aa == ab
}

// ── receipt ─────────────────────────────────────────────────────────────────────

// pinChange is one pin line the re-pin rewrote.
type pinChange struct{ artifact, from, to, sha string }

// changedPins pairs the two contents line by line: a re-pin of a file that has an umbrella
// line rewrites lines and adds none.
func changedPins(before, after []byte) []pinChange {
	var out []pinChange
	old := strings.Split(string(before), "\n")
	for i, line := range strings.Split(string(after), "\n") {
		if i >= len(old) || line == old[i] {
			continue
		}
		was, now := strings.Fields(old[i]), strings.Fields(line)
		if len(was) < 2 || len(now) < 2 {
			continue
		}
		ch := pinChange{artifact: now[0], from: was[1], to: now[1]}
		if now[0] != deskkit.UmbrellaArtifact && len(now) > 2 {
			ch.sha = now[2]
		}
		out = append(out, ch)
	}
	return out
}

// receiptBody is the markdown record of an applied catch-up, written to be a PR body. It
// carries no local path, so it names the pin check's state and never its summary.
func (c catchup) receiptBody(stamp, pinned, target string, rel attestedRelease, plugin pluginRef, changes []pinChange, check deskkit.PinCheckResult) string {
	var b strings.Builder
	line := func(format string, a ...any) { _, _ = fmt.Fprintf(&b, format+"\n", a...) }
	line("## Catch-up re-pin to %s", target)
	line("")
	line("- installed release: `%s`; previous umbrella pin: `%s`", stamp, pinned)
	line("- checksums: %s", rel.Composition.Origin)
	line("- checksums sha256: `%s`", rel.SHA256)
	line("- signer: repository `%s`, workflow `%s`, ref `%s`", rel.Signer.Repository, rel.Signer.Workflow, rel.Signer.Ref)
	line("- Rekor log index: %d", rel.Signer.LogIndex)
	if rel.Binding.RecordVersion == "" {
		line("- tag binding: signed at `%s`", rel.Binding.SignerRef)
	} else {
		line("- tag binding: signed at `%s`; `%s` names version `%s`, sha256 `%s`", rel.Binding.SignerRef, recordAsset, rel.Binding.RecordVersion, rel.Binding.RecordSHA256)
	}
	line("- plugin ref: %s", plugin.change(target))
	line("- migrations: none in this span")
	line("- pin check: %s (%d artifact lines)", check.State, check.ArtifactLines)
	line("- `%s`", versionLine())
	line("")
	line("| Pin line | From | To | sha256 (first 12) |")
	line("|---|---|---|---|")
	for _, ch := range changes {
		sha := "none (umbrella line)"
		if ch.sha != "" {
			sha = "`" + ch.sha[:min(12, len(ch.sha))] + "`"
		}
		line("| `%s` | `%s` | `%s` | %s |", ch.artifact, ch.from, ch.to, sha)
	}
	return b.String()
}
