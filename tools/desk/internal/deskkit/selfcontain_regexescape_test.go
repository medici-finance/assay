package deskkit

import (
	"encoding/json"
	"strings"
	"testing"
)

// regression: #7838
func TestAbsPathSkipsRegexEscape(t *testing.T) {
	bs := `\`
	// Anchors as a mutation spec holds them: the regex, then its JSON encoding, so the
	// doubled backslashes are the ones a real file carries. `@` stands for a backslash in
	// the literals below, so this file's own text never spells the shape under test.
	bsAt := func(s string) string { return strings.ReplaceAll(s, "@", bs) }
	// `%` stands for a forward slash the same way, for the forward-slash spellings.
	fwd := func(s string) string { return strings.ReplaceAll(s, "%", "/") }
	regexes := map[string]string{
		"header_class":  bsAt(`[^"@@@x00-@x20@x7f]+"@]$`),
		"value_class":   bsAt(`[^"@@#;@x00-@x1f@x7f]*$`),
		"unicode_class": bsAt(`[^@u0000-@u001f@u007f]+$`),
		"wide_class":    bsAt(`[^@U00000000-@U0000001f]+$`),
	}
	for name, re := range regexes {
		enc, err := json.Marshal(map[string]string{"anchor": re})
		if err != nil {
			t.Fatal(err)
		}
		for form, text := range map[string]string{
			"raw":  re,
			"json": string(enc),
		} {
			t.Run(name+"/"+form, func(t *testing.T) {
				if loc := findAbsMachinePath(text); loc != nil {
					t.Fatalf("regex escapes read as a machine path %q in %q", text[loc[0]:loc[1]], text)
				}
			})
		}
	}

	// The same bodies must still refuse when a real UNC path sits beside the escapes, and a
	// host that only starts like an escape stays a host. The after-class controls use a class
	// that is itself a UNC candidate (header_class), so the skip runs and the scan must keep
	// going past it to the real path.
	real := bs + bs + `fileserver` + bs + `share` + bs + `team`
	hdr := regexes["header_class"]
	hdrJSON, err := json.Marshal(map[string]string{"anchor": hdr + " see " + real})
	if err != nil {
		t.Fatal(err)
	}
	still := map[string]string{
		"real_unc_after_class":  hdr + ` see ` + real,
		"json_real_after_class": string(hdrJSON),
		"real_unc_before":       real + bsAt(` then [^@x00-@x20]`),
		"escape_like_host":      bs + bs + `x00-files` + bs + `share`,
		"short_hex_host":        bs + bs + `x0` + bs + `share`,
		"long_hex_host":         bs + bs + `x001` + bs + `share`,
		"json_real_unc":         strings.ReplaceAll(real, bs, bs+bs),
		// A real host named like an escape body, in both separator directions.
		"x86_host_real_share": bsAt(`@@x86@builds@out`),
		"x64_host_real_share": bsAt(`@@x64@share@dir`),
		"u_host_real_share":   bsAt(`@@u0041@share`),
		"x86_host_forward":    fwd(`%%x86%builds%out`),
		// Escape bodies only, but written with `/`: an escape never is.
		"escapes_forward": fwd(`%%x00%x20`),
		// An escape run whose greedy tail runs on, undelimited, into a real path.
		"escape_then_real":  bsAt(`@@x00@a@@fileserver@share@team`),
		"escapes_then_real": bsAt(`@@x00-@x20@@fileserver@share`),
	}
	for name, text := range still {
		t.Run("refuses/"+name, func(t *testing.T) {
			if findAbsMachinePath(text) == nil {
				t.Fatalf("UNC path not found in %q", text)
			}
		})
	}
}
