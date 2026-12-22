package deskkit

import (
	"strings"
	"testing"
)

// Tests for the arch-digest-pin entry (#9265): a per-architecture SHA-256 pin line,
// `ARG GH_SHA256_AMD64=<64 hex>`, is exempt from the high-entropy-run rule, and nothing
// one step outside that shape is. Values are generated (benignRand), never literal.

func archHex(name string, n int) string { return benignRand(name, benignLowerHex, n) }

// regression: #9265
func TestArchDigestPinAdmits(t *testing.T) {
	cases := map[string]string{
		"arg-amd64":     "ARG GH_SHA256_AMD64=" + archHex("a-arg-amd64", 64),
		"arg-arm64":     "ARG GH_SHA256_ARM64=" + archHex("a-arg-arm64", 64),
		"env-arm64":     "ENV NODE_SHA256_ARM64=" + archHex("a-env-arm64", 64),
		"plain-amd64":   "GO_SHA256_AMD64=" + archHex("a-plain-amd64", 64),
		"plain-arm64":   "GO_SHA256_ARM64=" + archHex("a-plain-arm64", 64),
		"uname-x86":     "ARG GIT_TARBALL_SHA256_X86_64=" + archHex("a-uname-x86", 64),
		"uname-aarch64": "ARG GIT_TARBALL_SHA256_AARCH64=" + archHex("a-uname-aarch64", 64),
		"indented":      "    GH_SHA256_ARM64=" + archHex("a-indented", 64),
		"trailing-crlf": "ARG GH_SHA256_AMD64=" + archHex("a-trailing-crlf", 64) + " \t\r\n",
		"dockerfile": "ARG GH_VERSION=2.0.0\n" +
			"ARG GH_SHA256_AMD64=" + archHex("a-df-amd64", 64) + "\n" +
			"ARG GH_SHA256_ARM64=" + archHex("a-df-arm64", 64) + "\n" +
			"RUN echo done\n",
	}
	for name, in := range cases {
		if err := ScanSurfaceSecrets("pin test", []byte(in)); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
	}
}

// regression: #9265
func TestArchDigestPinDiff(t *testing.T) {
	diff := "diff --git a/containers/base/Dockerfile b/containers/base/Dockerfile\n" +
		"index 1111111..2222222 100644\n" +
		"--- a/containers/base/Dockerfile\n" +
		"+++ b/containers/base/Dockerfile\n" +
		"@@ -134,3 +134,3 @@\n" +
		" ARG GH_SHA256_AMD64=" + archHex("d-ctx", 64) + "\n" +
		"-ARG GH_SHA256_ARM64=" + archHex("d-old", 64) + "\n" +
		"+ARG GH_SHA256_ARM64=" + archHex("d-new", 64) + "\n"
	stripped, refs := DiffLineIndex(diff)
	if err := ScanDiffSecrets("branch diff", []byte(stripped), refs); err != nil {
		t.Fatalf("diff with pin context, removed and added lines refused: %v", err)
	}
}

// TestArchDigestPinRefuses: every row is one step outside the exempt shape and must keep
// its high-entropy-run refusal. Each row also scans CLEAN with the entry forced open, so the
// refusal is the entry's narrowness at work, not another arm catching the row first.
// The two marker rows are the raw text of a diff line: every diff reader strips the marker
// before it scans (TestArchDigestPinDiff), so the entry does not admit one.
//
// regression: #9265
func TestArchDigestPinRefuses(t *testing.T) {
	pin := func(name string) string { return archHex("r-"+name, 64) }
	cases := map[string]string{
		"other-key":       "ARG GH_CHECKSUM_AMD64=" + pin("other-key"),
		"token-key":       "ARG GH_TOKEN_AMD64=" + pin("token-key"),
		"no-arch":         "ARG GH_SHA256_LINUX=" + pin("no-arch"),
		"glued-arch":      "ARG GH_SHA256AMD64=" + pin("glued-arch"),
		"arch-extra":      "ARG GH_SHA256_AMD64X=" + pin("arch-extra"),
		"hex-63":          "ARG GH_SHA256_AMD64=" + archHex("r-hex-63", 63),
		"hex-65":          "ARG GH_SHA256_AMD64=" + archHex("r-hex-65", 65),
		"upper-hex":       "ARG GH_SHA256_AMD64=" + benignRand("r-upper-hex", benignUpperHex, 64),
		"glued-run":       "ARG GH_SHA256_AMD64=" + pin("glued-run") + benignRand("r-glued", benignBase62, 20),
		"trailing-text":   "ARG GH_SHA256_AMD64=" + pin("trailing-text") + " # pinned",
		"trailing-cont":   "ENV GH_SHA256_AMD64=" + pin("trailing-cont") + " \\",
		"leading-text":    "x ARG GH_SHA256_AMD64=" + pin("leading-text"),
		"plus-marker":     "+ARG GH_SHA256_AMD64=" + pin("plus-marker"),
		"minus-marker":    "-ARG GH_SHA256_AMD64=" + pin("minus-marker"),
		"export-form":     "export GH_SHA256_AMD64=" + pin("export-form"),
		"credential-tool": "ARG SIGNING_SEC" + "RET_SHA256_AMD64=" + pin("credential-tool"),
		"base62-value":    "ARG GH_SHA256_AMD64=" + benignRand("r-base62", benignBase62, 64),
		"secret-same-line": "X=" + benignRand("r-same-line", benignBase62, 40) +
			" GH_SHA256_AMD64=" + pin("secret-same-line"),
		"secret-next-line": "ARG GH_SHA256_AMD64=" + pin("secret-next-line") + "\n" +
			"value " + benignRand("r-next-line", benignBase62, 40),
	}
	open := append([]benignShape(nil), benignShapes...)
	found := false
	for i, e := range open {
		if e.ID == "arch-digest-pin" {
			open[i], found = forcedOpen(e), true
		}
	}
	if !found {
		t.Fatal("no arch-digest-pin entry in the registry")
	}
	for name, in := range cases {
		if r := scanRule(in, benignShapes); r != "high-entropy-run" {
			t.Errorf("%s: scans as %q; want a high-entropy-run refusal", name, r)
		}
		if strings.HasPrefix(name, "secret-") {
			continue // a second, unrelated run refuses whatever the entry admits
		}
		if r := scanRule(in, open); r != "" {
			t.Errorf("%s: still refuses (%s) with the entry forced open; the row does not bound it", name, r)
		}
	}
}
