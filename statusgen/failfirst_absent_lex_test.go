package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestFFAbsentLexMatchesBash checks absentLex against bash itself. Every
// command absentLex accepts (the accepted rows, and each of them with one byte
// planted at every position) is run by bash with go, grep, fgrep, cd, trap and
// mktemp replaced by functions that log the words they receive. The log must
// equal the words absentLex returned. A byte the lexer reads one way and bash
// another, in any position, fails here; the planted-syntax test only shows the
// refused bytes are refused.
// regression: F-lex-test-argv-limit
func TestFFAbsentLexMatchesBash(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("could-not-check: no bash on PATH")
	}
	dir := t.TempDir()
	var cands []string
	seen := map[string]bool{}
	add := func(c string) {
		if !seen[c] && absentLexComparable(c) {
			seen[c] = true
			cands = append(cands, c)
		}
	}
	for _, row := range absentGoodRows() {
		add(row)
		for i := 0; i <= len(row); i++ {
			for _, c := range []byte(" \t()<>&'\"$\\#{}=;|-1x2") {
				add(row[:i] + string(c) + row[i:])
			}
		}
	}
	if len(cands) < 50 {
		t.Fatalf("too few accepted candidates (%d) for the comparison to mean anything", len(cands))
	}
	t.Logf("%d accepted commands compared with bash", len(cands))
	var script strings.Builder
	script.WriteString(`set -o pipefail
D=` + strconv.Quote(dir) + `
_l() { local IFS=$'\x1f'; printf '%s\x1e' "$*" >&3; }
_e() { _l "$1" "GOWORK=${GOWORK-~}" "CGO_ENABLED=${CGO_ENABLED-~}" "GOTOOLCHAIN=${GOTOOLCHAIN-~}" "${@:2}"; }
go() { _e go "$@"; }
grep() { _e grep "$@"; }
fgrep() { _e fgrep "$@"; }
cd() { _e cd "$@"; }
trap() { _e trap "$@"; }
mktemp() { _l mktemp; printf '%s\n' "$D/m"; }
`)
	for i, c := range cands {
		f := filepath.Join(dir, "c"+strconv.Itoa(i))
		if err := os.WriteFile(f, []byte(unescapePipes(c)), 0o600); err != nil {
			t.Fatal(err)
		}
		script.WriteString("printf 'CASE\\x1e' >&3; ( eval \"$(<" + strconv.Quote(f) + ")\" ) 2>/dev/null\n")
	}
	// The script goes to bash as a file, never as one argv string: Linux caps
	// a single argument at 128 KiB (MAX_ARG_STRLEN) and this script is larger.
	scriptf := filepath.Join(dir, "script.bash")
	if err := os.WriteFile(scriptf, []byte(script.String()+"exec 3>&-\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	logf := filepath.Join(dir, "log")
	cmd := exec.Command(bash, "--norc", "--noprofile", scriptf)
	cmd.Env = []string{"PATH=/nonexistent"}
	cmd.Dir = dir
	lf, err := os.Create(logf)
	if err != nil {
		t.Fatal(err)
	}
	cmd.ExtraFiles = []*os.File{lf} // fd 3
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bash: %v\n%s", err, out)
	}
	_ = lf.Close()
	raw, err := os.ReadFile(logf)
	if err != nil {
		t.Fatal(err)
	}
	cases := strings.Split(string(raw), "CASE\x1e")[1:]
	if len(cases) != len(cands) {
		t.Fatalf("bash ran %d cases, want %d", len(cases), len(cands))
	}
	for i, c := range cands {
		want := absentLexExpect(c, dir+"/m")
		if got := cases[i]; got != want {
			t.Errorf("absentLex and bash disagree on %q:\n lex:  %q\n bash: %q", c, want, got)
		}
	}
}

// absentLexComparable reports whether absentLex accepts c in a form the
// logging functions can stand in for: every command is a lone $(mktemp)
// assignment or starts (after unquoted assignments) with one of the logged
// names, every reference is to `out`, assigned first, and every `>` writes it.
func absentLexComparable(c string) bool {
	cmds, ok := absentLex(unescapePipes(c))
	if !ok || len(cmds) == 0 {
		return false
	}
	for k, sc := range cmds {
		ws := sc.words
		if len(ws) == 1 && ws[0].subst {
			if k != 0 || ws[0].text != "out=$(mktemp)" || sc.open != 0 {
				return false
			}
			continue
		}
		if k == 0 {
			return false
		}
		i := 0
		for i < len(ws) && !ws[i].redir && envAssignRe.MatchString(ws[i].text) {
			if ws[i].quoted {
				return false // bash may still read it as an assignment
			}
			i++
		}
		if i == len(ws) || ws[i].redir {
			return false
		}
		switch ws[i].text {
		case "go", "grep", "fgrep", "cd", "trap":
		default:
			return false
		}
		if ws[i].quoted {
			return false
		}
		for j, w := range ws {
			if w.subst || (w.ref != "" && w.ref != "out") {
				return false
			}
			// A redirect to a path bash cannot open stops the chain at run
			// time; the proof only accepts a mktemp target, so compare those.
			if w.redir && w.text == ">" && (j+1 >= len(ws) || ws[j+1].ref == "") {
				return false
			}
		}
	}
	return true
}

// absentLexExpect is the log the stand-in functions write when bash runs the
// words absentLex returned for c.
func absentLexExpect(c, m string) string {
	cmds, _ := absentLex(unescapePipes(c))
	var b strings.Builder
	for _, sc := range cmds {
		ws := sc.words
		if len(ws) == 1 && ws[0].subst {
			b.WriteString("mktemp\x1e")
			continue
		}
		env := map[string]string{"GOWORK": "~", "CGO_ENABLED": "~", "GOTOOLCHAIN": "~"}
		i := 0
		for i < len(ws) && !ws[i].redir && envAssignRe.MatchString(ws[i].text) {
			k, v, _ := strings.Cut(ws[i].text, "=")
			if _, ok := env[k]; ok {
				env[k] = v
			}
			i++
		}
		f := []string{ws[i].text, "GOWORK=" + env["GOWORK"], "CGO_ENABLED=" + env["CGO_ENABLED"], "GOTOOLCHAIN=" + env["GOTOOLCHAIN"]}
		for j := i + 1; j < len(ws); j++ {
			switch {
			case ws[j].redir && ws[j].text == ">":
				j++ // the target is the redirect's, not an argument
			case ws[j].redir:
			case ws[j].ref != "":
				f = append(f, m)
			default:
				f = append(f, ws[j].text)
			}
		}
		b.WriteString(strings.Join(f, "\x1f") + "\x1e")
	}
	return b.String()
}
