package main

// offline.go is `pairedversions offline`: the four offline assertions over the tree as
// committed, ported from plugins/assay/scripts/check-paired-versions.sh (desktools-v2/49).
// That script is now a thin adapter that builds this tool and runs this verb, so the
// assertions, their regular expressions, their messages, their streams (ok lines on
// stdout, FAIL lines on stderr) and their exit codes are kept exactly as the script had
// them:
//
//	A  PAIRING          `plugin:` in paired-versions.yaml == `version` in plugin.json.
//	B  SINGLE TAG       every section `tag:` and every per-platform pin line names ONE tag.
//	C  HASH SHAPE       every pin line is `<platform>: <artifact> <tag> <sha256>` and every
//	                    sha256 is 64 lowercase hex.
//	D  IMAGE AGREEMENT  containers/base/Dockerfile's DESK_TOOLS_IMAGE default names the
//	                    harness section's image:tag@digest exactly.
//
// No network, no token. Whether the pinned tag is current needs the network: that is the
// online root check's assertion (d). THREE-STATE: could-not-check is a FAILURE, never a
// quiet pass; exit 0 = OK, 1 = a failure or a could-not-check, 2 = usage.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	offlinePairedPath   = "plugins/assay/paired-versions.yaml"
	offlineManifestPath = "plugins/assay/.claude-plugin/plugin.json"
	offlineDockerfile   = "containers/base/Dockerfile"
)

var (
	reOffPlugin     = regexp.MustCompile(`^plugin:[[:space:]]*"?([^"[:space:]]*)"?[[:space:]]*$`)
	reOffVersion    = regexp.MustCompile(`.*"version"[[:space:]]*:[[:space:]]*"([^"]*)".*`)
	reOffComment    = regexp.MustCompile(`[[:space:]]*#.*$`)
	reOffTag        = regexp.MustCompile(`^[[:space:]]*tag:[[:space:]]*([^[:space:]]*)[[:space:]]*$`)
	reOffPinLine    = regexp.MustCompile(`^[[:space:]]+[a-z0-9-]+:[[:space:]]+[A-Za-z0-9._-]+[[:space:]]+v[0-9]`)
	reOffSHA        = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reOffHarness    = regexp.MustCompile(`^harness:`)
	reOffUnindented = regexp.MustCompile(`^[^[:space:]]`)
	reOffImage      = regexp.MustCompile(`^[[:space:]]*image:[[:space:]]*([^[:space:]]*)[[:space:]]*$`)
	reOffDigest     = regexp.MustCompile(`^[[:space:]]*digest:[[:space:]]*([^[:space:]]*)[[:space:]]*$`)
	reOffDockerArg  = regexp.MustCompile(`^ARG[[:space:]]+DESK_TOOLS_IMAGE=([^[:space:]]*)[[:space:]]*$`)
)

// offlineLines splits text into lines the way sed and awk read them: a final newline
// does not start another line.
func offlineLines(text string) []string {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// firstCapture is `sed -n 's/RE/\1/p' | sed -n 1p`: the capture on the first matching
// line, which may itself be empty.
func firstCapture(re *regexp.Regexp, lines []string) string {
	for _, l := range lines {
		if m := re.FindStringSubmatch(l); m != nil {
			return m[1]
		}
	}
	return ""
}

// allCaptures is `sed -n 's/RE/\1/p'`: the capture on every matching line.
func allCaptures(re *regexp.Regexp, lines []string) []string {
	var out []string
	for _, l := range lines {
		if m := re.FindStringSubmatch(l); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

// awkFields splits a line into fields the way awk's default field separator does.
func awkFields(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
}

// allEmpty reports whether a list printed one per line would be an empty string once
// the shell's command substitution strips the trailing newlines.
func allEmpty(list []string) bool {
	for _, s := range list {
		if s != "" {
			return false
		}
	}
	return true
}

// offlineMain runs the four assertions over root and returns the exit code.
func offlineMain(root string, stdout, stderr io.Writer) int {
	if root == "" {
		_, _ = fmt.Fprintln(stderr, "FAIL --root needs a directory")
		return 2
	}
	fail := false
	bad := func(msg string) { _, _ = fmt.Fprintf(stderr, "FAIL %s\n", msg); fail = true }
	ok := func(msg string) { _, _ = fmt.Fprintf(stdout, "ok   %s\n", msg) }
	read := func(rel string) (string, bool) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		return string(b), err == nil
	}

	paired, pairedOK := read(offlinePairedPath)
	manifest, manifestOK := read(offlineManifestPath)
	for _, f := range []struct {
		rel string
		ok  bool
	}{{offlinePairedPath, pairedOK}, {offlineManifestPath, manifestOK}} {
		if !f.ok {
			bad("could not read " + f.rel + " — could-not-check is a failure, not a pass")
		}
	}
	if fail {
		return 1
	}
	pairedLines := offlineLines(paired)

	// A  PAIRING
	pairedPlugin := firstCapture(reOffPlugin, pairedLines)
	manifestVersion := firstCapture(reOffVersion, offlineLines(manifest))
	switch {
	case pairedPlugin == "":
		bad("paired-versions.yaml has no top-level `plugin:` key")
	case manifestVersion == "":
		bad("plugin.json has no `version` field")
	case pairedPlugin != manifestVersion:
		bad(fmt.Sprintf("pairing drift: paired-versions.yaml plugin=%s but plugin.json version=%s", pairedPlugin, manifestVersion))
	default:
		ok(fmt.Sprintf("pairing: plugin %s == plugin.json version %s", pairedPlugin, manifestVersion))
	}

	// B  SINGLE TAG — comment text is stripped first.
	uncommented := make([]string, len(pairedLines))
	for i, l := range pairedLines {
		uncommented[i] = reOffComment.ReplaceAllString(l, "")
	}
	sectionTags := allCaptures(reOffTag, uncommented)
	var pinLines []string
	for _, l := range uncommented {
		if reOffPinLine.MatchString(l) {
			pinLines = append(pinLines, l)
		}
	}
	var pinTags, hashes []string
	for _, l := range pinLines {
		f := awkFields(l)
		pinTags = append(pinTags, field(f, 3))
		hashes = append(hashes, field(f, 4))
	}
	if allEmpty(sectionTags) {
		bad("paired-versions.yaml declares no `tag:` — could-not-check")
	}
	if len(pinLines) == 0 {
		bad("paired-versions.yaml declares no per-platform pin lines — could-not-check")
	}
	if !fail {
		set := map[string]bool{}
		for _, t := range append(append([]string{}, sectionTags...), pinTags...) {
			if t != "" {
				set[t] = true
			}
		}
		distinct := make([]string, 0, len(set))
		for t := range set {
			distinct = append(distinct, t)
		}
		sort.Strings(distinct)
		if len(distinct) != 1 {
			bad(fmt.Sprintf("pins span %d tags, must be exactly one: %s", len(distinct), strings.Join(distinct, " ")))
		} else {
			ok(fmt.Sprintf("single tag: every section and pin line names %s (%d pin lines)", distinct[0], len(pinLines)))
		}
	}

	// C  HASH SHAPE
	if allEmpty(hashes) {
		bad("no sha256 field on any pin line — could-not-check")
	} else {
		n := 0
		for _, h := range hashes {
			if h == "" {
				continue
			}
			n++
			if !reOffSHA.MatchString(h) {
				bad("sha256 is not 64 lowercase hex: " + h)
			}
		}
		// Every pin line must carry one, and nothing beyond the four fields.
		for _, l := range pinLines {
			if nf := len(awkFields(l)); nf != 4 {
				bad(fmt.Sprintf("pin line has %d fields, expected 4 (<platform>: <artifact> <tag> <sha256>): %s", nf, strings.TrimPrefix(l, " ")))
			}
		}
		if !fail {
			ok(fmt.Sprintf("hash shape: %d sha256 values are 64 lowercase hex", n))
		}
	}

	// D  IMAGE AGREEMENT — the harness section runs from `harness:` to the next
	// unindented line.
	var harness []string
	on := false
	for _, l := range uncommented {
		switch {
		case reOffHarness.MatchString(l):
			on = true
			continue
		case reOffUnindented.MatchString(l):
			on = false
		}
		if on {
			harness = append(harness, l)
		}
	}
	hImage := firstCapture(reOffImage, harness)
	hTag := firstCapture(reOffTag, harness)
	hDigest := firstCapture(reOffDigest, harness)
	if hImage == "" || hTag == "" || hDigest == "" {
		bad("paired-versions.yaml harness section lacks image/tag/digest — could-not-check the Dockerfile pin")
	} else if docker, dockerOK := read(offlineDockerfile); !dockerOK {
		bad("could not read " + offlineDockerfile + " — could-not-check is a failure, not a pass")
	} else {
		want := hImage + ":" + hTag + "@" + hDigest
		got := firstCapture(reOffDockerArg, offlineLines(docker))
		switch {
		case got == "":
			bad("containers/base/Dockerfile has no `ARG DESK_TOOLS_IMAGE=` default — could-not-check")
		case got != want:
			bad(fmt.Sprintf("image drift: containers/base/Dockerfile DESK_TOOLS_IMAGE=%s but the harness pin is %s", got, want))
		default:
			ok(fmt.Sprintf("image agreement: containers/base/Dockerfile DESK_TOOLS_IMAGE == harness %s:%s@<digest>", hImage, hTag))
		}
	}

	if fail {
		_, _ = fmt.Fprintln(stderr, "check-paired-versions: FAILED")
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "check-paired-versions: OK")
	return 0
}

// field is awk's $n: the nth field, or "" past the last one.
func field(f []string, n int) string {
	if n <= len(f) {
		return f[n-1]
	}
	return ""
}
