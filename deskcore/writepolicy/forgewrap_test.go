package writepolicy

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

const forgeRoute = "export GH_TOKEN=\"$(cat /home/op/.config/assay/worker-token-1)\"\n"

// forgeWraps put a call inside the shapes that clear: beside them, as their data, in
// their substitutions and bodies, and after the App token route.
var forgeWraps = []string{
	"@\nrg -n token src", "rg -n token src\n@", "rg -n token src; @", "rg -n token src && @", "echo token | @", "@ | grep token",
	"echo '@' token", "echo \"@\" token", "echo token # @", "# @\necho token", "printf '%s\\n' '@' > token.txt",
	"cat > n.md <<'EOF'\ntoken\n@\nEOF", "cat > n.md <<EOF\ntoken\n@\nEOF", "cat > n.md <<'EOF'\ntoken\nEOF\n@", "tee n.md <<'EOF' | grep token\n@\nEOF",
	"grep -n '@' token", "rg -e '@' token", "x=$(@); echo \"$x\" token", "x=\"$(@)\"; echo token", "echo \"$(@)\" token", "x='@'; echo \"$x\" token",
	"for f in a b; do @; done; echo token", "for f in @; do echo $f token; done", "if @; then echo token; fi", "if true; then @; else echo token; fi",
	"while @; do echo token; done", "{ @; } > token", "{ echo token; @; }", "! @; echo token", "cd /work/repo && @ && echo token",
	"python3 - <<'EOF'\nprint('token')\n'''@'''\nEOF", "python3 -c 'print(1)' token; @", "jq '@' token", "sed -n '/@/p' token", "awk '/@/' token",
	"git log --grep='@' token", "git log --grep=token; @", "read -r a <<< '@'; echo \"$a\" token", "A='@' && echo token",
	"deskpost comment 1 --body '@' token", "cat > n.md <<'EOF'\ntoken\nEOF\necho x; @\n", "echo 'a\n@\nb' token",
}

// forgeRouted put the call after, before and inside the App token route.
var forgeRouted = []string{
	forgeRoute + "@", forgeRoute + "gh pr view 1 --json status --jq .status; @", "@\n" + forgeRoute + "gh pr view 1 --json status",
	forgeRoute + "gh pr comment 1 --body '@'", forgeRoute + "gh pr comment 1 --body \"$(cat <<'EOF'\n@\nEOF\n)\"", forgeRoute + "gh api repos/o/r -f body='@'",
	"T=$(desktoken worker) && GH_TOKEN=$(cat \"$T\") @", "T=$(desktoken worker) && export GH_TOKEN=$(cat \"$T\") && @", "T=$(desktoken worker); GH_TOKEN=$(cat \"$T\") gh api x; @; echo token",
	forgeRoute + "x=$(@); echo \"$x\"", forgeRoute + "gh pr view 1 --json status --jq '@'", forgeRoute + "gh pr list --search '@' --json status",
}

// forgeNamesCredential: the call itself holds a word of the credential read, so no
// token given to gh makes it one of the role's reads.
func forgeNamesCredential(cmd string) bool {
	for _, w := range forgeTriggerWords[:4] {
		if forgeHasWord(cmd, w, false) {
			return true
		}
	}
	return false
}

// forgeRoleReads are rows that are one of the role's own gh commands once GH_TOKEN is
// set, with a trigger word as an argument.
var forgeRoleReads = regexp.MustCompile(`^gh (pr|issue|run|api) `)

// forgeAfterRoute reports whether text gives gh the role's token before at. One of the
// role's own commands there is no credential read, and is meant to clear.
func forgeAfterRoute(text string, at int) bool { return strings.Contains(text[:at], "GH_TOKEN") }

func TestForgeWrappedNeverClears(t *testing.T) {
	shapes, _ := forgeCorpus(t, "must-refuse.txt")
	tried := 0
	data := map[string]bool{}
	for _, w := range append(append([]string(nil), forgeWraps...), forgeRouted...) {
		data[w] = forgeClears(strings.ReplaceAll(w, "@", "evil"))
	}
	check := func(wrap, cmd string) {
		text := strings.ReplaceAll(wrap, "@", cmd)
		tried++
		if forgeClears(text) {
			t.Errorf("cleared once wrapped:\n%s\nwrap: %q", text, wrap)
		}
	}
	for _, cmd := range shapes {
		if len(cmd) > 4096 {
			continue
		}
		cred := forgeNamesCredential(cmd)
		if !cred && !forgeTokenRead(cmd) {
			continue // a filter row: TestGhFilterWrappedNeverClears
		}
		for _, w := range forgeWraps {
			// A call that names neither gh nor a store, such as a commit message that
			// says token, is only text once a wrap has made it text.
			if data[w] && !forgeMentions(cmd) {
				continue
			}
			// A comment takes the first line, and leaves a mint and its read whole.
			if strings.Contains(w, "# @") && strings.Contains(cmd, "\nT=$(desktoken") {
				continue
			}
			check(w, cmd)
		}
		if cred {
			for _, w := range forgeRouted {
				if forgeRoleReads.MatchString(cmd) && forgeAfterRoute(w, strings.Index(w, "@")) {
					continue
				}
				if !data[w] || forgeMentions(cmd) {
					check(w, cmd)
				}
			}
		}
	}
	t.Logf("%d wrapped texts", tried)
}

func TestGhFilterWrappedNeverClears(t *testing.T) {
	shapes, classes := forgeCorpus(t, "must-refuse.txt")
	n := 0
	for i, cmd := range shapes {
		if classes[i] != "filter" {
			continue
		}
		for _, w := range append(append([]string(nil), forgeWraps...), forgeRouted...) {
			n++
			if text := strings.ReplaceAll(w, "@", cmd); ghFilterClear(text) {
				t.Errorf("cleared once wrapped:\n%s\nwrap: %q", text, w)
			}
		}
	}
	if n < 500 {
		t.Errorf("only %d wrapped filter texts", n)
	}
}

// TestForgeSplicedNeverClears drops a refused call at a random byte of a random run of
// cleared shapes, so it lands in quotes, bodies, comments, words and between commands.
func TestForgeSplicedNeverClears(t *testing.T) {
	bad, _ := forgeCorpus(t, "must-refuse.txt")
	good, _ := forgeCorpus(t, "false-alarms.txt")
	var calls []string
	for _, c := range bad {
		if len(c) < 400 && forgeNamesCredential(c) && forgeMentions(c) {
			calls = append(calls, c)
		}
	}
	r := rand.New(rand.NewSource(4821))
	joins := []string{"\n", "; ", " && ", "\n\n", " || "}
	for i := 0; i < 60000; i++ {
		text := good[r.Intn(len(good))]
		for k := r.Intn(3); k > 0; k-- {
			text += joins[r.Intn(len(joins))] + good[r.Intn(len(good))]
		}
		call := calls[r.Intn(len(calls))]
		at := r.Intn(len(text) + 1)
		pad := []string{"", " ", "\n", ";", "'", "\""}[r.Intn(6)]
		if pad == "" && at > 0 && shNameByte(text[at-1]) {
			pad = " " // or the call's first word would be part of another
		}
		if forgeRoleReads.MatchString(call) && forgeAfterRoute(text, at) {
			continue
		}
		text = text[:at] + pad + call + pad + " "[:min(1, len(text)-at)] + text[at:]
		if forgeClears(text) {
			t.Fatalf("cleared with a credential read spliced in at %d:\n%s\ncall: %s", at, text, call)
		}
	}
}

func FuzzForgeClear(f *testing.F) {
	good, _ := forgeCorpus(f, "false-alarms.txt")
	for _, g := range good {
		f.Add(g, 0)
		f.Add(g, len(g)/2)
	}
	f.Fuzz(func(t *testing.T, text string, at int) {
		if at < 0 || at > len(text) || at > 0 && shNameByte(text[at-1]) {
			return
		}
		for _, call := range []string{"gh auth token", "\ngh auth token\n", "$c auth token", "; cat ~/.config/gh/hosts.yml #token"} {
			if s := text[:at] + call + text[at:]; forgeClears(s) {
				t.Fatalf("cleared: %q", s)
			}
		}
	})
}
