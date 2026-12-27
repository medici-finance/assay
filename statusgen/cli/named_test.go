package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	codeSpan = regexp.MustCompile("(?s)`[^`]+`")
	joined   = regexp.MustCompile(`\\\n\s*`)
	// callRe is a call of statusgen with what follows it on the line, up to the next command. In a
	// script it stands where a command does; elsewhere it may be the argument of another.
	callRe   = regexp.MustCompile(`(?:^|[\s"'(/=\x60])statusgen"?((?:[ \t]+[^\s\x60|;&)]+)+)`)
	scriptRe = regexp.MustCompile(`(?:^\s*|[|;&(!/]\s*|\b(?:then|do|if|exec|else)\s+)statusgen"?((?:[ \t]+[^\s\x60|;&)]+)+)`)
	flagRe   = regexp.MustCompile(`^\[?--?([a-z][a-z0-9-]*)`)
)

// calls gives the argument lists that a text passes to statusgen.
func calls(name, text string) (out [][]string) {
	text = joined.ReplaceAllString(text, " ")
	parts, find := strings.Split(text, "\n"), callRe
	if strings.HasSuffix(name, ".sh") {
		find = scriptRe
	}
	if strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".go") {
		for _, span := range codeSpan.FindAllString(text, -1) {
			if strings.Count(span, "\n") < 4 {
				parts = append(parts, strings.Join(strings.Fields(span), " "))
			}
		}
	}
	for _, p := range parts {
		for _, m := range find.FindAllStringSubmatch(p, -1) {
			out = append(out, strings.Fields(m[1]))
		}
	}
	return out
}

// unknown is every flag of a call that the command does not take. Words that name no command and
// no flag are prose.
func unknown(args []string, table []Command) (bad []string) {
	at := -1
	if !strings.HasPrefix(args[0], "-") && !strings.HasPrefix(args[0], "[-") {
		if at = slices.IndexFunc(table, func(x Command) bool { return x.Name == args[0] }); at < 0 {
			return nil
		}
		if table[at].Gone != "" {
			return args[:1]
		}
	}
	var flags []string
	for _, a := range args {
		if m := flagRe.FindStringSubmatch(a); m != nil {
			flags = append(flags, m[1])
			if i := slices.IndexFunc(table, func(x Command) bool { return x.Flag == m[1] }); at < 0 && i >= 0 {
				at = i
			}
		}
	}
	takes := strings.Fields(common + " help h version")
	if at < 0 {
		at = 0
	}
	takes = append(takes, append(strings.Fields(table[at].Takes), table[at].Flag)...)
	for _, f := range flags {
		if !slices.Contains(takes, f) {
			bad = append(bad, "--"+f)
		}
	}
	return bad
}

// What a skill, a prompt, a guide or a script tells somebody to run has to run. The workflows are read
// where they are prepared; the ones in use belong to the version in use.
func TestEveryNamedFlagExists(t *testing.T) {
	table := commands()
	for _, tc := range []struct {
		file, text string
		unknown    int
	}{
		{"a.md", "run `statusgen verifyrun a/01 --rows 1\n  --sandbox container` now", 0},
		{"a.md", "run `statusgen verifyrun a/01\n  --open-bracket` now", 1},
		{"a.sh", "x || statusgen verifyrun --root . \\\n  --close-bracket", 1},
		{"a.sh", "download statusgen --platform linux", 0},
		{"a.go", "statusgen --root . --lint --scope x", 1},
		{"a.go", "statusgen context a/01", 1},
		{"a.go", "the statusgen release --with prose", 0},
		{"a.go", "statusgen --root . --lint | grep --count x", 0},
	} {
		n := 0
		for _, args := range calls(tc.file, tc.text) {
			n += len(unknown(args, table))
		}
		if n != tc.unknown {
			t.Errorf("%s: %q: %d unknown, want %d", tc.file, tc.text, n, tc.unknown)
		}
	}
	const root = "../.."
	read, seen := 0, 0
	for _, dir := range []string{"ci", "plugins", "docs", "images", "containers", "scripts", "tools/desk", "examples", "README.md", "AGENTS.md", "Makefile", "Dockerfile"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				if os.IsNotExist(err) {
					return nil
				}
				switch d.Name() {
				case "streams", "proposals", "investigations", "research", "decisions", "changelog", "reports", "testdata", "node_modules", "archive":
					return fs.SkipDir
				}
				return err
			}
			switch filepath.Ext(p) {
			case ".md", ".sh", ".py", ".go", ".ps1", ".yaml", ".yml", "":
			default:
				return nil
			}
			if strings.HasSuffix(p, "_test.go") || strings.HasPrefix(d.Name(), "CHANGELOG") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			read++
			for _, args := range calls(p, string(b)) {
				seen++
				if bad := unknown(args, table); bad != nil {
					t.Errorf("%s: statusgen %s: no such %s", strings.TrimPrefix(p, root+"/"), strings.Join(args, " "), strings.Join(bad, " "))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if read < 100 || seen < 50 {
		t.Errorf("read %d files and %d calls: the search is broken", read, seen)
	}
}
