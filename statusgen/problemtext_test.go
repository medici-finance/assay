package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// scanProblemRef finds a use of a Problems or Notices list: the roster's two lists of text
// that can quote a configured entry.
var scanProblemRef = regexp.MustCompile(`\b(\w+)\.(Problems|Notices)\b`)

// scanProblemRefSafe are the shapes that never print a list element: its length, the masked
// choke point, and building the list. Stripped from a line before scanProblemRef looks again.
var scanProblemRefSafe = regexp.MustCompile(`len\(\s*[\w().]*\.(Problems|Notices)\s*\)` +
	`|\bscanProblemText\(\s*\w+\.Problems\b` +
	`|\b\w+\.(Problems|Notices)\s*=[^=]` +
	`|append\(\s*\w+\.(Problems|Notices)\s*,` +
	`|append\([^()]*\b\w+\.(Problems|Notices)\.\.\.\)`)

// scanProblemSites are the reviewed uses that read list elements. Each key is file|line text.
var scanProblemSites = map[string]string{
	"rosterconfig.go|for _, p := range c.Problems {": "EffectiveConfigLines: printed only through the masked echo",
	"rosterconfig.go|for _, n := range c.Notices {":  "EffectiveConfigLines: printed only through the masked echo",
}

// scanProblemOther are file|receiver pairs whose Problems or Notices are not a roster's.
var scanProblemOther = map[string]string{
	"boardhonesty.go|v":          "a flip verdict's problems name board rows and PRs",
	"boardhonesty.go|h":          "a held row's problems name board rows and PRs",
	"recordowed.go|v":            "a flip verdict's problems name board rows and PRs",
	"reconcile.go|h":             "a held row's problems name board rows and PRs",
	"projectobligations.go|res":  "obligation findings name source revisions",
	"topology.go|rep":            "topology findings name tracked files and refs",
	"transcribescan.go|delta":    "transcription notices name issues",
	"transcribeverdict.go|delta": "transcription notices name issues",
	"eligibilitycli.go|e":        "eligibility notices name graph edges",
	"notice_report.go|Totals":    "a notice report's counts",
	"streamview/bindings.go|rep": "binding findings name tracked files and revisions",
	"cli/lint.go|v":              "a verdict counts the findings of one root: both are numbers",
	"convert/report.go|r":        "counts, by class and brief, of text the conversion did not read as a fact",
	"lifecyclepreflight.go|b":    "a preflight brief's problems name board rows and briefs",
}

// scanRawProblemSites lists file:line of each use that may print a list element outside
// scanProblemText and the reviewed sites.
func scanRawProblemSites(files map[string]string) []string {
	var hits []string
	for name, src := range files {
		for i, l := range strings.Split(src, "\n") {
			if c := strings.Index(l, "//"); c >= 0 {
				l = l[:c]
			}
			if _, ok := scanProblemSites[name+"|"+strings.TrimSpace(l)]; ok {
				continue
			}
			for _, m := range scanProblemRef.FindAllStringSubmatch(scanProblemRefSafe.ReplaceAllString(l, ""), -1) {
				if _, ok := scanProblemOther[name+"|"+m[1]]; !ok {
					hits = append(hits, name+":"+strconv.Itoa(i+1))
					break
				}
			}
		}
	}
	return hits
}

// TestScanProblemChokePoint pins the class behind #8360 across statusgen: a roster problem or
// notice can quote the configured entry it is about, so every use that reads a list element
// goes through scanProblemText (masked in CI) or is a reviewed site above. A join, an index,
// a range loop or any format verb elsewhere fails here.
//
// regression: #8360
func TestScanProblemChokePoint(t *testing.T) {
	// Positive controls: each way a list element reaches text must be flagged.
	for _, plant := range []string{
		"\treturn fmt.Errorf(\"refused (%s)\", strings.Join(cfg.Problems, \"; \"))\n",
		"\treturn fmt.Errorf(\"refused: %v\", cfg.Problems)\n",
		"\treturn fmt.Errorf(\"first: %s\", cfg.Problems[0])\n",
		"\tfor _, p := range cfg.Problems {\n",
		"\tfmt.Fprintf(w, \"%q\", c.Notices)\n",
		"\tlog.Println(len(cfg.Problems), cfg.Problems)\n",
		"\tlog.Println(cfg.Problems...)\n",
	} {
		if len(scanRawProblemSites(map[string]string{"planted.go": plant})) != 1 {
			t.Errorf("control: the guard does not flag the planted use %q", plant)
		}
	}
	for _, safe := range []string{
		"\tif len(scanEffectiveConfig().Problems) > 0 {\n",
		"\tdetail := scanProblemText(c.Problems, \"; \")\n",
		"\tcfg.Notices = notices\n",
		"\tall := append(problems, cfg.Problems...)\n",
	} {
		if hits := scanRawProblemSites(map[string]string{"planted.go": safe}); len(hits) != 0 {
			t.Errorf("control: the guard flags the safe use %q", safe)
		}
	}
	files := map[string]string{}
	err := filepath.WalkDir(".", func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) && p != "." {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(p)] = string(b)
		return nil
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("could-not-check: no package sources (%v)", err)
	}
	if hits := scanRawProblemSites(files); len(hits) > 0 {
		t.Errorf("a roster problem or notice reaches text outside scanProblemText (unmasked in CI): %v", hits)
	}
}

// TestEvidenceActorNoticeMasked drives the evidence-actor NOTICE over a roster that does not
// load: in CI it keeps the reason but shows neither the refused entry nor the roster path.
//
// regression: #8360
func TestEvidenceActorNoticeMasked(t *testing.T) {
	scanMaskInTest(t)
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("CI", "")
	home := scanWithRoster(t, map[string]string{scanEnvHumanLoginMap: "probe-name-qx"})
	out := evidenceActorPolicyFromRoster().Unavailable
	if !strings.Contains(out, "probe-name-qx") || !strings.Contains(out, home) {
		t.Fatalf("control: outside CI the NOTICE names the entry and the path: %q", out)
	}
	t.Setenv("CI", "true")
	out = evidenceActorPolicyFromRoster().Unavailable
	if out == "" || strings.Contains(out, "probe-name-qx") || strings.Contains(out, home) {
		t.Fatalf("CI NOTICE must keep the reason and mask the entry and path: %q", out)
	}
}

// scanMaskInTest opts this test into the CI masking a built statusgen does.
func scanMaskInTest(t *testing.T) {
	t.Helper()
	prev := scanMaskCI
	t.Cleanup(func() { scanMaskCI = prev })
	scanMaskCI = true
}

// TestMapPairingMaskedCI: a ruling or stamp check that names a mapped human shows, in CI,
// neither the login a name maps to nor the name a login maps to. Outside CI it names both.
//
// regression: #8360
func TestMapPairingMaskedCI(t *testing.T) {
	scanMaskInTest(t)
	t.Setenv("GITHUB_ACTIONS", "")
	scanWithRoster(t, map[string]string{scanEnvHumanLoginMap: "probe-name-qx:probe-login-qx"})
	logins := map[string]string{"probe-name-qx": "probe-login-qx"}
	rec := decisionRecordStamp{Names: []string{"probe-name-qx"}}
	st := stamp{Name: "probe-name-qx", File: "x.md"}
	wrong := rulingOutcome{Present: true, Reason: rulingOK, Author: "probe-other-qx", Name: "probe-former-qx", Detail: "u"}
	out := func() string {
		_, why := rulingAuthorName(rec, logins, "probe-other-qx")
		var b strings.Builder
		b.WriteString(why + "\n" + rulingStampResult(st, wrong).Evidence + "\n")
		for _, r := range corroborateStamps([]stamp{st}, &ghPRData{}, "o/r", 1, nil) {
			b.WriteString(r.Evidence + "\n")
		}
		return b.String()
	}
	t.Setenv("CI", "")
	if got := out(); !strings.Contains(got, "probe-login-qx") || !strings.Contains(got, "probe-former-qx") {
		t.Fatalf("control: outside CI the checks name the mapping:\n%s", got)
	}
	t.Setenv("CI", "true")
	if got := out(); strings.Contains(got, "probe-login-qx") || strings.Contains(got, "probe-former-qx") ||
		!strings.Contains(got, "human:probe-name-qx") {
		t.Fatalf("CI checks must keep the named stamp and mask the mapped side:\n%s", got)
	}
}
