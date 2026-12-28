package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A container witness ends its table with the pipe-less trailer lines verifyrun writes
// directly under it: Tree-Digest, Container-Image, Module-Cache, Verification-Attestation and
// Admission-Bracket. The attestation line names the brief's path, and a brief can be named for
// the on-behalf-of annotation itself. The path is a field the run writes, not attribution text,
// so it must not refuse the landing; every other way of showing the marker under the table
// still must.

// witnessBriefPath is a brief path holding the on-behalf-of marker text.
const witnessBriefPath = "docs/streams/desktools-v2/brief-73-make-deskevidence-own-the-on-behalf-of-principal.md"

// witnessTrailer returns the trailer lines a container witness carries under its table, with
// attest as its Verification-Attestation line.
func witnessTrailer(attest string) string {
	digest := strings.Repeat("a", 64)
	return "Tree-Digest: sha256:" + digest + "\n" +
		"Container-Image: sha256:" + strings.Repeat("b", 64) + "\n" +
		"Module-Cache: sha256:" + strings.Repeat("c", 64) + "\n" +
		attest + "\n" +
		"Admission-Bracket: run=r1 source=" + strings.Repeat("d", 40) + " tree=sha256:" + digest +
		" witness=sha256:" + strings.Repeat("e", 64) + " opened=2026-12-17T00:00:00Z closed=2026-12-17T00:05:00Z" +
		" before=receipt after=check-verifier\n"
}

// witnessAttest is a version-1 attestation line naming brief.
func witnessAttest(brief string) string {
	return "Verification-Attestation: example/repo#73 run=r1 source=" + strings.Repeat("d", 40) +
		" brief=" + brief + " model=claude-opus tier=strong"
}

// regression: #9159
// TestStampWitnessBriefPath: a witness whose attestation names a brief path holding the
// on-behalf-of marker lands, in both attestation versions, with an App-run row stamped.
func TestStampWitnessBriefPath(t *testing.T) {
	v2 := "Verification-Attestation: example/track#73 run=r1 source-repo=example/repo source=" +
		strings.Repeat("d", 40) + " tracking-source=" + strings.Repeat("f", 40) + " brief=" + witnessBriefPath +
		" model=claude-opus tier=strong"
	for _, tc := range []struct{ name, attest string }{
		{"v1", witnessAttest(witnessBriefPath)},
		{"v2", v2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupStamp(t, true)
			content := restampHead + renderHuman + restampRow("2026-12-17", renderApp) + witnessTrailer(tc.attest)
			if code := landRendered(t, f, restampHead+renderHuman, content); code != deskkit.ExitOK {
				t.Fatalf("exit = %d, want 0: %q", code, lastAudit(t).Detail)
			}
			if !strings.Contains(f.putContent, renderApp+" (on-behalf-of human:operator)") {
				t.Fatalf("the App-run row was not stamped:\n%s", f.putContent)
			}
			if !strings.Contains(f.putContent, tc.attest+"\n") {
				t.Fatalf("the attestation line was not landed as written:\n%s", f.putContent)
			}
		})
	}
}

// regression: #9159
// TestStampWitnessForgeries: the marker shown anywhere under the table other than as the
// attestation's plain brief path is still refused, and so is a forged annotation in the
// Runner cell of a row landed with a legitimate witness.
func TestStampWitnessForgeries(t *testing.T) {
	const closes = "closes a table without a blank line"
	base := restampHead + renderHuman
	for _, tc := range []struct{ name, added string }{
		{"annotation-after-attestation", witnessTrailer(witnessAttest(witnessBriefPath) + " (on-behalf-of human:colleague)")},
		{"marker-in-model-field", witnessTrailer(strings.Replace(witnessAttest("b.md"), "model=claude-opus", "model=on-behalf-of", 1))},
		{"marker-in-run-field", witnessTrailer(strings.Replace(witnessAttest("b.md"), "run=r1", "run=on-behalf-of", 1))},
		{"brief-with-markup", witnessTrailer(witnessAttest("x/<b>on-behalf-of</b>.md"))},
		{"brief-with-emphasis", witnessTrailer(witnessAttest("x/*on-behalf-of*human:colleague"))},
		{"brief-with-bot-tag", witnessTrailer(witnessAttest("example-app[bot]"))},
		{"marker-in-other-trailer", "Tree-Digest: sha256:" + strings.Repeat("a", 64) + " (on-behalf-of human:colleague)\n"},
		{"lookalike-prefix", "Verification-Attestations: example/repo#73 run=r1 source=s brief=" + witnessBriefPath + " model=m tier=t\n"},
		{"plain-note", "(on-behalf-of human:colleague)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupStamp(t, true)
			code := landRendered(t, f, base, base+tc.added)
			wantRenderRefusal(t, f, code, closes)
		})
	}
	t.Run("forged-runner-cell", func(t *testing.T) {
		f := setupStamp(t, true)
		content := base + restampRow("2026-12-17", renderOther) + witnessTrailer(witnessAttest(witnessBriefPath))
		code := landRendered(t, f, base, content)
		wantRenderRefusal(t, f, code, "names a different recognised roster human", "line 8")
	})
}
