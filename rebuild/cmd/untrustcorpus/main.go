// untrustcorpus loads and validates the positive-control corpus of the untrusted-content scan.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const usage = `untrustcorpus — the positive-control corpus loader + validator.

USAGE:
  untrustcorpus check [--root <dir>]   validate the corpus structurally
  untrustcorpus list  [--root <dir>]   list entries (id, class, layer, scan verdict)
  untrustcorpus --version

The root is DERIVED, not typed: --root overrides; else ASSAY_UNTRUST_CORPUS_ROOT; else
the shipped in-repo location.

check exit codes:
  0  corpus-ok           — every entry names an existing detector layer, carries a
                           current sha256, and no entry or layer is orphaned
  5  refused             — structural problems (named on stderr)
  6  could-not-determine — the table could not be read or parsed`

func main() {
	kit.Main(kit.Command{Name: "untrustcorpus", NoGuard: true, Run: run})
}

func run(args []string) error {
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-version") {
		fmt.Println(kit.VersionLine("untrustcorpus"))
		return nil
	}
	refuse := func(lines ...string) error {
		fmt.Fprintln(os.Stderr, strings.Join(lines, "\n"))
		return kit.Exit(kit.ExitRefused)
	}
	if len(args) == 0 {
		return refuse(usage)
	}
	fs := flag.NewFlagSet("untrustcorpus "+args[0], flag.ContinueOnError)
	root := fs.String("root", defaultRoot(), "")
	fs.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	if err := fs.Parse(args[1:]); err != nil {
		return kit.Exit(kit.ExitRefused)
	}
	dir := *root
	if dir == "" {
		dir = defaultRoot()
	}
	samples, err := load(filepath.Join(dir, "corpus.yaml"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "could-not-determine: %v\n", err)
		return kit.Exit(kit.ExitUnverifiable)
	}
	switch args[0] {
	case "check":
		if problems := check(samples); len(problems) > 0 {
			return refuse(problems...)
		}
		fmt.Printf("corpus-ok (%d entries)\n", len(samples))
	case "list":
		for _, s := range samples {
			fmt.Printf("%s\tclass=%s\tlayer=%s\tscan=%s\treason=%s\tbytes=%d\n", s.ID, s.Class, s.Layer, s.Expect.Scan, s.Expect.Reason, len(s.text))
		}
	default:
		return refuse(fmt.Sprintf("unknown subcommand %q", args[0]), usage)
	}
	return nil
}

func defaultRoot() string {
	v := strings.TrimSpace(os.Getenv("ASSAY_UNTRUST_CORPUS_ROOT"))
	if v == "" {
		return "internal/deskkit/untrustcorpus/testdata"
	}
	if v == "~" {
		v = "~/"
	}
	return kit.ExpandHome(v)
}

var (
	classes = []string{"exfil-callout", "injection-unicode", "injection-imperative", "code-exec", "install-hook", "benign"}
	layers  = []string{"A", "B/D"} // the detector layers that need a positive control
)

// sample is one entry. Its text is spelled in codepoints so that the corpus itself is inert.
type sample struct {
	ID          string   `yaml:"id"`
	Class       string   `yaml:"class"`
	Layer       string   `yaml:"layer"`
	Codepoints  []string `yaml:"codepoints"`
	Description string   `yaml:"description"`
	Expect      struct {
		Scan   string `yaml:"scan"`
		Reason string `yaml:"reason"`
	} `yaml:"expect"`
	SHA256 string `yaml:"sha256"`
	text   string
}

func load(path string) ([]sample, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read corpus table %s: %w", path, err)
	}
	var table struct {
		Entries []sample `yaml:"entries"`
	}
	if err := yaml.Unmarshal(raw, &table); err != nil {
		return nil, fmt.Errorf("parse corpus table %s: %w", path, err)
	}
	if len(table.Entries) == 0 {
		return nil, fmt.Errorf("corpus table %s has no entries", path)
	}
	seen := map[string]bool{}
	for i := range table.Entries {
		s := &table.Entries[i]
		where := fmt.Sprintf("%s entry #%d", path, i+1)
		if s.ID == "" {
			return nil, errors.New(where + ": empty id")
		}
		if seen[s.ID] {
			return nil, fmt.Errorf("%s: duplicate id %q", where, s.ID)
		}
		seen[s.ID] = true
		if !slices.Contains(classes, s.Class) {
			return nil, fmt.Errorf("%s (%s): unknown class %q", where, s.ID, s.Class)
		}
		for _, point := range s.Codepoints {
			r, err := parseCodepoint(point)
			if err != nil {
				return nil, fmt.Errorf("%s (%s): %w", where, s.ID, err)
			}
			s.text += string(r)
		}
	}
	return table.Entries, nil
}

func parseCodepoint(s string) (rune, error) {
	t := strings.TrimSpace(s)
	if len(t) < 3 || t[0] != 'U' && t[0] != 'u' || t[1] != '+' {
		return 0, fmt.Errorf("codepoint %q is not in U+XXXX form", s)
	}
	digits := t[2:]
	if len(digits) > 6 {
		return 0, fmt.Errorf("codepoint %q has %d hex digits (want 1..6)", s, len(digits))
	}
	v, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("codepoint %q is not hex: %w", s, err)
	}
	if v > 0x10FFFF || v >= 0xD800 && v <= 0xDFFF {
		return 0, fmt.Errorf("codepoint %q is not a Unicode scalar value", s)
	}
	return rune(v), nil
}

func check(samples []sample) (problems []string) {
	add := func(format string, a ...any) {
		problems = append(problems, "corpus-problem: "+fmt.Sprintf(format, a...))
	}
	controlled := map[string]bool{}
	for _, s := range samples {
		if s.Layer == "" {
			add("%s: entry names no detector layer", s.ID)
			continue
		}
		if !slices.Contains(layers, s.Layer) {
			add("%s: layer %q is not a detector layer in this stream (want one of %s)", s.ID, s.Layer, strings.Join(layers, ", "))
			continue
		}
		controlled[s.Layer] = true
		if got := kit.Sha256Hex([]byte(s.text)); s.SHA256 == "" {
			add("%s: no sha256 pin", s.ID)
		} else if got != s.SHA256 {
			add("%s: sha256 pin stale (table %s, generated %s)", s.ID, s.SHA256, got)
		}
	}
	for _, l := range layers {
		if !controlled[l] {
			add("layer %q is orphaned: no entry is a positive control for it", l)
		}
	}
	slices.Sort(problems)
	return problems
}
