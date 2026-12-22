package deskkit

import (
	"strings"
	"testing"
)

func TestPublishedReleasePinBoundaries(t *testing.T) {
	p := publishedReleasePins[0]
	url := p.binding + "_URL=" + p.url
	sum := p.binding + "_SHA=" + p.sha256
	if !matchesReleasePin([]releaseAssetPin{p}, url, p.binding+"_", p.sha256) {
		t.Fatal("published record did not match")
	}
	for _, records := range [][]releaseAssetPin{nil, {p, p}} {
		if matchesReleasePin(records, url, p.binding+"_", p.sha256) {
			t.Fatal("absent or ambiguous record matched")
		}
	}
	unseen := benignRand("unpublished-checksum", benignLowerHex, 64)
	for name, text := range map[string]string{
		"unpublished digest":                url + "\n" + p.binding + "_SHA=" + unseen,
		"wrong version":                     strings.Replace(url, "v1.21.3", "v1.21.4", 1) + "\n" + sum,
		"different artifact":                url + ".other\n" + sum,
		"wrong binding":                     url + "\nOTHER_CERT_SHA=" + p.sha256,
		"intervening line":                  url + "\n# another binding\n" + sum,
		"unrelated credential on next line": url + "\n" + sum + "\nSIGNING_SECRET_SHA=" + unseen,
		"extra shell text":                  url + "\n" + sum + "; echo changed",
	} {
		t.Run(name, func(t *testing.T) {
			if got := scanRule(text, benignShapes); got != "high-entropy-run" {
				t.Fatalf("wanted a refusal, got %q", got)
			}
		})
	}
}

func TestPublishedReleasePinSource(t *testing.T) {
	p := publishedReleasePins[0]
	text := p.binding + "_URL=" + p.url + "\n" + p.binding + "_SHA=" + p.sha256
	a := DiffLineRef{Path: "pins.sh", Side: DiffSideAdded, FileLine: 21}
	b := DiffLineRef{Path: "pins.sh", Side: DiffSideAdded, FileLine: 22}
	for _, tc := range []struct {
		name  string
		refs  []DiffLineRef
		clean bool
	}{
		{"adjacent additions", []DiffLineRef{a, b}, true},
		{"context and addition", []DiffLineRef{{Path: a.Path, Side: DiffSideContext, FileLine: a.FileLine}, b}, true},
		{"removed URL", []DiffLineRef{{Path: a.Path, Side: DiffSideRemoved, FileLine: a.FileLine}, b}, false},
		{"different path", []DiffLineRef{{Path: "other.sh", Side: a.Side, FileLine: a.FileLine}, b}, false},
		{"gap", []DiffLineRef{a, {Path: b.Path, Side: b.Side, FileLine: 25}}, false},
		{"unplaced", []DiffLineRef{a, {}}, false},
		{"missing index", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clean := ScanDiffSecrets("branch", []byte(text), tc.refs) == nil
			if clean != tc.clean {
				t.Fatalf("clean=%t, want %t", clean, tc.clean)
			}
		})
	}
	for _, tc := range []struct {
		name, source string
		clean        bool
	}{
		{"matching head", text, true},
		{"unavailable head", "", false},
		{"misplaced additions", "# preceding line\n" + text, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := OutboundWrite{Kind: OutboundKindFile, FileSources: map[string]string{"pins.sh": tc.source}}
			findings, _ := outboundScanField(w, OutboundField{Name: "pins.sh", Text: text}, false)
			if (len(findings) == 0) != tc.clean {
				t.Fatalf("findings=%v, want clean=%t", findings, tc.clean)
			}
		})
	}
}

func TestChangedChecksumUsesUnchangedSourceURL(t *testing.T) {
	p := publishedReleasePins[0]
	url := p.binding + "_URL=" + p.url
	sum := p.binding + "_SHA=" + p.sha256
	diff := "diff --git a/pins.sh b/pins.sh\n--- a/pins.sh\n+++ b/pins.sh\n@@ -1,2 +1,2 @@\n " + url + "\n-# old value\n+" + sum + "\n"
	raw, refs := DiffLineIndex(diff)
	if err := ScanDiffSecrets("branch", []byte(raw), refs); err != nil {
		t.Fatal(err)
	}
	file := AddedLinesByFile(diff)[0]
	for _, tc := range []struct {
		name, head string
		clean      bool
	}{
		{"attested head", url + "\n" + sum, true},
		{"unknown URL", "OTHER_URL=x\n" + sum, false},
		{"missing head", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := OutboundWrite{Kind: OutboundKindFile, FileSources: map[string]string{file.Path: tc.head}}
			findings, _ := outboundScanField(w, OutboundField{Name: file.Path, Text: file.Text}, false)
			if (len(findings) == 0) != tc.clean {
				t.Fatalf("findings=%v, want clean=%t", findings, tc.clean)
			}
		})
	}
}
