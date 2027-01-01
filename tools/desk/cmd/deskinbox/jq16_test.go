package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Two things a newer jq accepts and jq 1.6 (Debian 12) does not: a variable named like a
// keyword, and scan with flags as a second argument. The keyword label is left out, because
// $label is also a shell variable of the script.
var (
	jqKeywordVar = regexp.MustCompile(`\$(?:and|as|catch|def|elif|else|end|foreach|if|import|include|module|or|reduce|then|try)\b`)
	jqScanFlags  = regexp.MustCompile(`\bscan\([^()";]*(?:"(?:[^"\\]|\\.)*"[^()";]*)?;`)
)

func jq16Fault(line string) bool {
	return !strings.HasPrefix(strings.TrimSpace(line), "#") &&
		(jqKeywordVar.MatchString(line) || jqScanFlags.MatchString(line))
}

// TestInboxScriptKeepsToJQ16 reads the script instead of running it, because the parity
// tests only meet these faults on a machine whose jq is 1.6, and CI's is newer.
//
// regression: #6547
func TestInboxScriptKeepsToJQ16(t *testing.T) {
	for line, want := range map[string]bool{
		`| (if $f == null then null else 1 end) as $end`: true,
		`[scan(recmark; "i")] | length`:                  true,
		`scan("a(b);c"; "i")`:                            true,
		`scan("a(b);c") | .[0]`:                          false,
		`| $f[1:$ending] as $close`:                      false,
		`# $end and scan(re; "i") in a comment`:          false,
	} {
		if got := jq16Fault(line); got != want {
			t.Errorf("jq16Fault(%q) = %v, want %v", line, got, want)
		}
	}
	raw, err := os.ReadFile(oracleScriptRelPath)
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(raw), "\n") {
		if jq16Fault(line) {
			t.Errorf("assay-inbox.sh:%d does not compile with jq 1.6: %s", i+1, strings.TrimSpace(line))
		}
	}
}
