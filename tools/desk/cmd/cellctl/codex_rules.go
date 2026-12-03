package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/cursorbundle"
)

// The Codex resident-rules fragment is a SHIPPED artifact of the Assay plugin, so cellctl reads
// it from the plugin bundle Codex installed, never from the cell's own repository: only the
// Assay repository carries plugins/assay/, and an adopter cell's checkout never does.

const (
	// residentRulesHeading opens the generated fragment; residentRulesTail opens its last line.
	// Together they bound a block an earlier boot appended without delimiters.
	residentRulesHeading = "## Assay resident operating rules"
	residentRulesTail    = "See the assay skill bodies for the full operating manual."
	// residentTransportLine opens the forge line a Cursor placement keeps inside the bindings
	// block after the fragment; a refresh keeps it.
	residentTransportLine = "\n\n**Desk transport for this repo:**"
)

// residentStampRe is the version stamp `harnessgen resident` writes into the fragment.
var residentStampRe = regexp.MustCompile(`RESIDENT OPERATING RULES \(assay plugin v([0-9]+)\.([0-9]+)\.([0-9]+)\)`)

var semverDirRe = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)$`)

// residentStamp returns the X.Y.Z stamp in s, or nil when s carries none.
func residentStamp(s string) []int {
	m := residentStampRe.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	return atoi3(m[1:])
}

func atoi3(parts []string) []int {
	out := make([]int, 3)
	for i, p := range parts {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}

func cmpVersion(a, b []int) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func stampString(v []int) string {
	if v == nil {
		return "unstamped"
	}
	return fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2])
}

// codexLaunchHome is the CODEX_HOME the cell's codex session runs with: the cell home's .codex
// for a scrubbed cell (its composed environment), else the host's own Codex home.
func (c *Cell) codexLaunchHome() (string, error) {
	if c.Kind == "scrubbed" {
		return filepath.Join(c.Home, ".codex"), nil
	}
	return codexHomeFor(runtime.GOOS, c.Env)
}

// codexResidentFragment is the fragment path in the newest Assay plugin bundle installed under
// codexHome (plugins/cache/assay/assay/<X.Y.Z>). With no bundle installed it returns the path
// pattern it searched, so the NOTICE names where the plugin was looked for.
func codexResidentFragment(codexHome string) string {
	cache := filepath.Join(codexHome, "plugins", "cache", "assay", "assay")
	var versions [][]int
	if entries, err := os.ReadDir(cache); err == nil {
		for _, e := range entries {
			if m := semverDirRe.FindStringSubmatch(e.Name()); m != nil && e.IsDir() {
				versions = append(versions, atoi3(m[1:]))
			}
		}
	}
	if len(versions) == 0 {
		return filepath.Join(cache, "<version>", "codex", "AGENTS-assay.md")
	}
	sort.Slice(versions, func(i, j int) bool { return cmpVersion(versions[i], versions[j]) > 0 })
	v := versions[0]
	return filepath.Join(cache, fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]), "codex", "AGENTS-assay.md")
}

// mergeResidentRules returns AGENTS.md with the fragment's block current, and what it did:
// "" when the existing block is already at (or past) the fragment's stamp, "appended", or
// "refreshed <old> -> <new>". Content outside the block is kept byte for byte. The block is
// written inside the shared Assay bindings delimiters. An error means the file was left alone.
func mergeResidentRules(existing, fragment []byte) ([]byte, string, error) {
	frag := strings.TrimRight(string(fragment), "\n")
	if !strings.Contains(frag, residentRulesHeading) {
		return nil, "", fmt.Errorf("the fragment does not open with %q", residentRulesHeading)
	}
	if err := cursorbundle.ValidateBindings(existing); err != nil {
		return nil, "", err
	}
	text := string(existing)
	newVer := residentStamp(frag)
	stale := func(block string) (bool, string, error) {
		oldVer := residentStamp(block)
		if newVer == nil {
			return false, "", fmt.Errorf("the fragment carries no version stamp, so the existing block cannot be compared")
		}
		if oldVer != nil && cmpVersion(oldVer, newVer) >= 0 {
			return false, "", nil
		}
		return true, "refreshed " + stampString(oldVer) + " -> " + stampString(newVer), nil
	}

	if bi := strings.Index(text, cursorbundle.BindingsBegin); bi >= 0 {
		ei := strings.Index(text, cursorbundle.BindingsEnd)
		inner := text[bi+len(cursorbundle.BindingsBegin) : ei]
		if !strings.Contains(inner, residentRulesHeading) {
			return nil, "", fmt.Errorf("the Assay bindings block carries no %q heading", residentRulesHeading)
		}
		replace, action, err := stale(inner)
		if err != nil || !replace {
			return nil, "", err
		}
		block := frag
		if i := strings.Index(inner, residentTransportLine); i >= 0 {
			block += strings.TrimRight(inner[i:], "\n")
		}
		return cursorbundle.MergeAgentsBindings(existing, block), action, nil
	}

	if hs := strings.Index(text, residentRulesHeading); hs >= 0 {
		rel := strings.Index(text[hs:], residentRulesTail)
		if rel < 0 {
			return nil, "", fmt.Errorf("a %q block with no %q line has no bound to replace", residentRulesHeading, residentRulesTail)
		}
		end := hs + rel
		if nl := strings.IndexByte(text[end:], '\n'); nl >= 0 {
			end += nl
		} else {
			end = len(text)
		}
		replace, action, err := stale(text[hs:end])
		if err != nil || !replace {
			return nil, "", err
		}
		block := cursorbundle.BindingsBegin + "\n" + frag + "\n" + cursorbundle.BindingsEnd
		return []byte(text[:hs] + block + text[end:]), action, nil
	}

	return cursorbundle.MergeAgentsBindings(existing, frag), "appended", nil
}
