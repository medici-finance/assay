package repin

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// RulesPath is where a repository says how its pins move.
const RulesPath = ".assay-repin.yaml"

const rulesSchema = "assay-repin-v1"

// personOnly: the file decides what may be merged without a person.
const personOnly = "this file is changed by a person only"

// Rules is a repository's rules file. In every text, {name} or {name:argument} stands for a
// value; `value` lists them. An unknown name is an error. Braces around anything that does
// not start with a small letter are left alone, so {64} in an expression stays.
type Rules struct {
	Schema string `yaml:"schema"`
	// Pinned finds the release that is pinned now: the only group of Find.
	Pinned Place `yaml:"pinned"`
	// Wait lists what must be there first. Until then the answer is ErrNotYet.
	Wait   []Place `yaml:"wait"`
	Author struct {
		Name  string `yaml:"name"`
		Email string `yaml:"email"`
	} `yaml:"author"`
	Record  *RecordRules `yaml:"record"`
	Commits []CommitRule `yaml:"commits"`
	Pull    struct {
		Title string `yaml:"title"`
		Body  string `yaml:"body"`
	} `yaml:"pull"`
}

// Place is a file and an expression that must match in it exactly once.
type Place struct {
	Path string `yaml:"path"`
	Find string `yaml:"find"`
}

// RecordRules describes a record that lies on another branch of the same repository: the smoke
// test's report of the release's commit. The branch's last commit must carry the status Status
// with the state success, posted by the account By.
type RecordRules struct {
	Branch string            `yaml:"branch"`
	Status string            `yaml:"status"`
	By     string            `yaml:"by"`
	Report string            `yaml:"report"` // glob in one folder; exactly one file must match
	Take   map[string]string `yaml:"take"`   // {record:name} is the only group; each matches once
	Refuse []string          `yaml:"refuse"` // expressions that must not match
	Same   []string          `yaml:"same"`   // paths that must be the same there and at the base
}

// CommitRule is one commit of the change.
type CommitRule struct {
	Message string `yaml:"message"`
	Edits   []Edit `yaml:"edits"`
}

// Edit changes one path. Replace and Append go together; every other kind stands alone.
type Edit struct {
	Path    string    `yaml:"path"`
	Replace []Replace `yaml:"replace"`
	Append  string    `yaml:"append"`
	Write   string    `yaml:"write"`  // the whole new content of a file that is there
	New     string    `yaml:"new"`    // the content of a file that is not there yet
	Mirror  string    `yaml:"mirror"` // the same bytes as this path of assay at the release's commit
	Record  string    `yaml:"record"` // the same file or folder as this path of the record's commit
	Delete  bool      `yaml:"delete"` // every file that the glob Path matches; none is fine
}

// Replace replaces every match of Find, and there must be exactly Count. With may use the
// groups of Find as $1; a dollar sign is $$.
type Replace struct {
	Find  string `yaml:"find"`
	With  string `yaml:"with"`
	Count int    `yaml:"count"`
}

// ParseRules reads a rules file. A key it does not know is an error.
func ParseRules(raw []byte) (*Rules, error) {
	fail := func(format string, a ...any) (*Rules, error) {
		return nil, fmt.Errorf("%s: %s", RulesPath, fmt.Sprintf(format, a...))
	}
	var r Rules
	d := yaml.NewDecoder(bytes.NewReader(raw))
	d.KnownFields(true)
	if err := d.Decode(&r); err != nil {
		return fail("%v", err)
	}
	if r.Schema != rulesSchema {
		return fail("schema is %q, not %s", r.Schema, rulesSchema)
	}
	if r.Pinned.Path == "" || r.Author.Name == "" || r.Author.Email == "" || r.Pull.Title == "" || r.Pull.Body == "" || len(r.Commits) == 0 {
		return fail("pinned, author, commits and pull must be filled in")
	}
	if r.Record != nil && (r.Record.Branch == "" || r.Record.Status == "" || r.Record.By == "" || r.Record.Report == "") {
		return fail("record needs branch, status, by and report")
	}
	for _, c := range r.Commits {
		if len(c.Edits) == 0 {
			return fail("commit %q has no edits", c.Message)
		}
		for _, e := range c.Edits {
			kinds := 0
			for _, is := range []bool{len(e.Replace) > 0 || e.Append != "", e.Write != "", e.New != "", e.Mirror != "", e.Record != "", e.Delete} {
				if is {
					kinds++
				}
			}
			if e.Path == "" || kinds != 1 {
				return fail("the edit of %q must be exactly one kind", e.Path)
			}
			// A path with a value in it is known only when the change is made; commit looks again.
			at := path.Clean(e.Path)
			if hit, err := path.Match(at, RulesPath); at == RulesPath || e.Delete && err == nil && hit {
				return fail(personOnly)
			}
			for _, p := range e.Replace {
				if p.Count < 1 {
					return fail("%s: a replacement needs its count", e.Path)
				}
			}
			if e.Record != "" && r.Record == nil {
				return fail("%s: there is no record", e.Path)
			}
		}
	}
	return &r, nil
}

// The argument may hold a group of a Replace, as $1 or ${1}.
var placeholder = regexp.MustCompile(`\{([a-z][a-z0-9_]*)(?::((?:[^{}]|\$\{[0-9]+\})*))?\}`)

// expand fills in the placeholders of s. quote is applied to every value.
func (b *build) expand(s string, quote func(string) string) (string, error) {
	return b.fill(s, plain, quote)
}

// fill does it with text applied to what stands around the values and to their arguments. What text
// gives is taken as it is: a brace in it opens no placeholder.
func (b *build) fill(s string, text, quote func(string) string) (string, error) {
	var out strings.Builder
	last := 0
	for _, m := range placeholder.FindAllStringSubmatchIndex(s, -1) {
		arg := ""
		if m[4] >= 0 {
			arg = text(s[m[4]:m[5]])
		}
		v, err := b.value(s[m[2]:m[3]], arg)
		if err != nil {
			return "", fmt.Errorf("%s: %w", s[m[0]:m[1]], err)
		}
		out.WriteString(text(s[last:m[0]]) + quote(v))
		last = m[1]
	}
	return out.String() + text(s[last:]), nil
}

func plain(s string) string { return s }

func (b *build) value(name, arg string) (string, error) {
	r := b.rel
	of := func(m map[string]string, what string) (string, error) {
		if v, ok := m[arg]; ok {
			return v, nil
		}
		return "", fmt.Errorf("%s has no %s %q", r.Tag, what, arg)
	}
	switch name {
	case "sha256":
		return of(r.Sums, "asset")
	case "image":
		return of(r.Images, "image")
	case "digest":
		v, err := of(r.Images, "image")
		_, v, _ = strings.Cut(v, "@")
		return v, err
	case "record":
		if v, ok := b.taken[arg]; ok {
			return v, nil
		}
		return "", fmt.Errorf("the record gives no %q", arg)
	}
	if arg != "" {
		return "", fmt.Errorf("takes no argument")
	}
	switch name {
	case "old":
		return b.old, nil
	case "new":
		return r.Tag, nil
	case "new_dashes": // for the name of a file
		return strings.ReplaceAll(r.Tag, ".", "-"), nil
	case "next": // the version after the new one, without the v
		return nextVersion(r.Tag), nil
	case "commit":
		return r.Commit, nil
	case "commit12":
		return r.Commit[:12], nil
	case "run":
		return r.Run, nil
	case "date":
		return r.Time.Format("2006-01-02"), nil
	case "sums_sha256":
		return r.SumsSHA, nil
	case "sums_json": // checksums.txt as the lines of a JSON object
		var l []string
		for _, a := range r.order {
			l = append(l, fmt.Sprintf("    %q: %q", a, r.Sums[a]))
		}
		return strings.Join(l, ",\n"), nil
	case "images_file":
		return r.record, nil
	case "images_file_sha256":
		return r.Sums[recordAsset], nil
	case "record_commit":
		if b.record != "" {
			return b.record, nil
		}
	case "record_report":
		if b.report != "" {
			return path.Base(b.report), nil
		}
	case "first_commit":
		if len(b.made) > 0 {
			return b.made[0], nil
		}
	default:
		return "", fmt.Errorf("there is no such value")
	}
	return "", fmt.Errorf("not known at this point")
}
