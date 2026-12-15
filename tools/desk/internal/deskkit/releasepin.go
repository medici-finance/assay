package deskkit

import "strings"

// These records belong to the released scanner. The scanner never reads a
// catalog from the candidate checkout or contacts an address on a scan surface.
type releaseAssetPin struct {
	binding, url, sha256 string
}

var publishedReleasePins = []releaseAssetPin{
	// GitHub release asset 670268685. Its published digest and a separate
	// download were checked on 2026-11-30; see DR-scan-admission.
	{"CERT_MANAGER", "https://github.com/cert-manager/cert-manager/releases/download/v1.21.3/cert-manager.yaml",
		"c04a51295adda2b1a775146751f973e787190778c7f35180861d9678876e5c74"},
}

func isPublishedReleasePin(raw string, start, end int, previous sourcePair) bool {
	const prefix = "SHA="
	if end-start != len(prefix)+64 || !strings.HasPrefix(raw[start:end], prefix) {
		return false
	}
	if end < len(raw) && raw[end] != '\n' {
		return false
	}
	line := strings.LastIndexByte(raw[:start], '\n') + 1
	var urlLine string
	if previous != nil {
		urlLine = previous(raw, start)
	} else if line > 0 {
		prev := strings.LastIndexByte(raw[:line-1], '\n') + 1
		urlLine = raw[prev : line-1]
	}
	return matchesReleasePin(publishedReleasePins, urlLine, raw[line:start], raw[start+len(prefix):end])
}

func matchesReleasePin(records []releaseAssetPin, urlLine, binding, digest string) bool {
	// A duplicate binding and URL is ambiguous even when one digest matches.
	count, matched := 0, false
	for _, p := range records {
		if binding == p.binding+"_" && urlLine == p.binding+"_URL="+p.url {
			count++
			matched = digest == p.sha256
		}
	}
	return count == 1 && matched && reSHA256Hex.MatchString(digest)
}

// sourcePair corroborates adjacent lines on assembled surfaces. A nil function
// denotes ordinary contiguous text.
type sourcePair func(raw string, at int) string

// The scanner visits candidate runs in order. Count only bytes crossed since
// the last match, even when a file contains many copies of the same record.
func atSourceLine(check func(line int, raw string) string) sourcePair {
	line, cursor := 0, 0
	return func(raw string, at int) string {
		line += strings.Count(raw[cursor:at], "\n")
		cursor = at
		return check(line, raw)
	}
}

// ScanDiffSecrets scans DiffLineIndex output. That reader retains both sides:
// an added checksum cannot acquire provenance from a removed URL.
func ScanDiffSecrets(surface string, content []byte, refs []DiffLineRef) error {
	return scanSourceSurface(surface, content, false, benignShapes, diffSourcePair(refs), refs)
}

func diffSourcePair(refs []DiffLineRef) sourcePair {
	var lines []string
	return atSourceLine(func(i int, raw string) string {
		if i <= 0 || i >= len(refs) {
			return ""
		}
		b := refs[i]
		if b.Path == "" || b.FileLine < 2 || (b.Side != DiffSideAdded && b.Side != DiffSideContext && b.Side != DiffSideRemoved) {
			return ""
		}
		if lines == nil {
			lines = strings.Split(raw, "\n")
		}
		for j := i - 1; j >= 0; j-- {
			a := refs[j]
			if a.Path != b.Path || a.FileLine < 1 || a.Side == "" {
				break // a file or hunk boundary, or an unplaced line
			}
			if b.Side != DiffSideRemoved && a.Side == DiffSideRemoved {
				continue // the removed bytes do not exist on the head side
			}
			if b.Side == DiffSideRemoved && a.Side != DiffSideRemoved {
				break // context carries a head-side line number only
			}
			if (a.Side == DiffSideAdded || a.Side == DiffSideContext || a.Side == DiffSideRemoved) && a.FileLine+1 == b.FileLine {
				return lines[j]
			}
			break
		}
		return ""
	})
}

func mayContainReleasePin(text string) bool {
	for _, p := range publishedReleasePins {
		if strings.Contains(text, p.binding+"_SHA="+p.sha256) {
			return true
		}
	}
	return false
}

// AddedLinesByFile pads absent file lines and may compact very large line
// numbers. Corroborate its candidate lines against the immutable head blob.
func fileReleasePair(source string) sourcePair {
	var file, added []string
	return atSourceLine(func(i int, raw string) string {
		if source == "" {
			return ""
		}
		if file == nil {
			file, added = strings.Split(source, "\n"), strings.Split(raw, "\n")
		}
		if i > 0 && i < len(file) && i < len(added) && file[i] == added[i] {
			return file[i-1]
		}
		return ""
	})
}
