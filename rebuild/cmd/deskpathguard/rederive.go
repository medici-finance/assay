package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

type row struct{ id, class, command, expect string }

var separator = regexp.MustCompile(`^:?-+:?$`)

// parseTable reads the Command/Expect tables of a Verify section and refuses anything it could misread. Other
// tables are passed over.
func parseTable(section string) (rows []row, err error) {
	const (
		outside = iota
		skipping
		separating
		reading
	)
	state, width, inTable := outside, 0, 0
	var columns map[string]int
	seen := map[string]bool{}
	for n, raw := range strings.Split(section, "\n") {
		line := strings.TrimSpace(raw)
		fail := func(why string) ([]row, error) { return nil, fmt.Errorf("Verify section line %d: %s", n+1, why) }
		if !strings.HasPrefix(line, "|") {
			if state == separating || state == reading && inTable == 0 {
				return fail("table has no data rows or separator")
			}
			state = outside
			continue
		}
		cells := briefdoc.SplitRowEscaped(line)
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		switch state {
		case skipping:
			if slices.ContainsFunc(cells, func(c string) bool { return strings.EqualFold(c, "Command") || strings.EqualFold(c, "Expect") }) {
				return fail("auxiliary table contains a possible Verify header")
			}
		case outside:
			columns = map[string]int{}
			for i, c := range cells {
				columns[strings.ToLower(c)] = i
			}
			_, command := columns["command"]
			_, expect := columns["expect"]
			switch {
			case !command && !expect:
				state = skipping
				continue
			case len(columns) < len(cells):
				return fail("duplicate header column")
			case !command || !expect:
				return fail("table requires Command and Expect columns")
			}
			state, width, inTable = separating, len(cells), 0
		default:
			if len(cells) != width {
				return fail("row width differs from header (escape cell pipes as \\|)")
			}
			if state == separating {
				if slices.ContainsFunc(cells, func(c string) bool { return !separator.MatchString(c) }) {
					return fail("missing or malformed table separator")
				}
				state = reading
				continue
			}
			r := row{id: strconv.Itoa(inTable + 1), command: cells[columns["command"]], expect: cells[columns["expect"]]}
			if r.command == "" || r.expect == "" {
				return fail("Command and Expect must be nonempty")
			}
			if i, ok := columns["#"]; ok {
				if r.id = cells[i]; r.id == "" {
					return fail("empty row ID")
				}
			}
			if seen[r.id] {
				return fail("duplicate row ID " + r.id)
			}
			if i, ok := columns["class"]; ok {
				r.class = cells[i]
			}
			seen[r.id] = true
			rows = append(rows, r)
			inTable++
		}
	}
	if len(rows) == 0 || state == separating || state == reading && inTable == 0 {
		return nil, errors.New("Verify table missing or empty")
	}
	return rows, nil
}

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		err = fmt.Errorf("%v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return string(out), err
}

// rederive prints a brief's Verify rows as the base had them, so that nobody judges a row by its author's rewrite.
func rederive(args []string) error {
	fs := flag.NewFlagSet("rederive", flag.ContinueOnError)
	var root, brief, main string
	fs.StringVar(&root, "root", "", "the checkout root (a medici-finance/assay working tree)")
	fs.StringVar(&brief, "brief", "", "the brief file's path, relative to --root")
	fs.StringVar(&main, "main", "origin/main", "the ref to merge-base HEAD against")
	if err := fs.Parse(args); err != nil {
		return kit.Refused("rederive: " + err.Error())
	}
	root, brief, main = strings.TrimSpace(root), strings.TrimSpace(brief), strings.TrimSpace(main)
	switch {
	case root == "":
		return kit.Refused("rederive: --root is required")
	case brief == "":
		return kit.Refused("rederive: --brief is required")
	case main == "":
		main = "origin/main"
	}
	if prefix, err := git(root, "rev-parse", "--show-prefix"); err != nil || strings.TrimSpace(prefix) != "" {
		return kit.Unverifiable("could-not-check: --root must be the Git checkout root", err)
	}
	base, err := git(root, "merge-base", "HEAD", main)
	if base = strings.TrimSpace(base); err != nil || base == "" {
		return kit.Unverifiable(fmt.Sprintf("could-not-check: cannot resolve the merge-base of HEAD and %s in %s — the re-derivation has no "+
			"base table to read", main, root), err)
	}
	before, beforeErr := git(root, "show", base+":"+brief)
	if beforeErr != nil {
		entry, err := git(root, "--literal-pathspecs", "ls-tree", "--full-tree", "--name-only", base, "--", brief)
		if err != nil || strings.TrimSpace(entry) != "" {
			return kit.Unverifiable("could-not-check: cannot read brief at base", beforeErr)
		}
	}
	now, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(brief)))
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("could-not-check: cannot read %s at HEAD", brief), err)
	}
	if beforeErr == nil && before == "" {
		return kit.Unverifiable("could-not-check: base Verify table missing or empty", nil)
	}
	known := map[string]row{}
	if beforeErr == nil {
		rows, err := parseTable(briefdoc.Section(before, "Verify", true))
		if err != nil {
			return kit.Unverifiable("could-not-check: cannot rederive Verify table", fmt.Errorf("base: %w", err))
		}
		for _, r := range rows {
			known[r.id] = r
		}
	}
	rows, err := parseTable(briefdoc.Section(string(now), "Verify", true))
	if err != nil {
		return kit.Unverifiable("could-not-check: cannot rederive Verify table", fmt.Errorf("candidate: %w", err))
	}
	added := 0
	for _, r := range rows {
		if was, ok := known[r.id]; ok {
			fmt.Printf("row %s: from-base class=%q command=%q expect=%q\n", r.id, was.class, was.command, was.expect)
		} else {
			added++
			fmt.Printf("row %s: author-added\n", r.id)
		}
	}
	fmt.Printf("deskpathguard rederive: %d row(s), %d author-added, base=%s\n", len(rows), added, base)
	return nil
}
