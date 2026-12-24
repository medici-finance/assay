// Package untrustcorpus loads the positive controls of the untrusted-content scan. Its type names show up in YAML errors.
package untrustcorpus

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const File = "corpus.yaml"

var classes = []string{"exfil-callout", "injection-unicode", "injection-imperative", "code-exec", "install-hook", "benign"}

// A Sample is one positive control. Its text is spelled in codepoints so that the corpus itself is inert.
type entry struct {
	ID          string      `yaml:"id"`
	Class       string      `yaml:"class"`
	Layer       string      `yaml:"layer"`
	Codepoints  []string    `yaml:"codepoints"`
	Description string      `yaml:"description"`
	Expect      Expectation `yaml:"expect"`
	SHA256      string      `yaml:"sha256"`
	Text        string      `yaml:"-"`
}

type Expectation struct {
	Scan   string `yaml:"scan"`
	Reason string `yaml:"reason"`
}

type Sample = entry

type table struct {
	Entries []entry `yaml:"entries"`
}

func Load(path string) ([]Sample, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read corpus table %s: %w", path, err)
	}
	var t table
	if err := yaml.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("parse corpus table %s: %w", path, err)
	}
	if len(t.Entries) == 0 {
		return nil, fmt.Errorf("corpus table %s has no entries", path)
	}
	seen := map[string]bool{}
	for i := range t.Entries {
		s := &t.Entries[i]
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
			s.Text += string(r)
		}
	}
	return t.Entries, nil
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
