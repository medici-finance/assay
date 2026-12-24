// Package convert moves a repository from the markdown store to typed records, once. It loads
// what the old reader sees, writes the same facts natively and leaves the prose alone.
package convert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
	"gopkg.in/yaml.v3"
)

// change is one converted stream, ready to write. Nothing is written until every stream is.
type change struct {
	stream  *tree.Stream
	files   map[string][]byte // brief files and the README, by path
	records map[string][]byte // brief number → import.jsonl
	source  map[fact.ID]string
}

// Options say what a conversion writes beyond what it reads.
type Options struct {
	Dry    bool // only report
	Holds  []Held
	Checks []Rewrite
}

// Run converts every stream that has no records yet.
func Run(ctx context.Context, root string, o Options) (*Report, error) {
	t, err := tree.Load(ctx, tree.Options{Root: root})
	if err != nil {
		return nil, err
	}
	for _, g := range t.Gaps {
		if !o.Dry && strings.HasPrefix(g.Why, tree.HeldUnread) { // nothing reads that list once the streams are converted
			return nil, errors.New(g.Why + "; convert with the roster in place")
		}
	}
	rep := newReport(t)
	holds, err := heldBriefs(t, o.Holds)
	if err != nil {
		return nil, err
	}
	if err := rewrite(t, o.Checks, rep); err != nil {
		return nil, err
	}
	near := besides(ctx, t)
	rep.Beside = near.String()
	var all []change
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		if s.Native {
			rep.Skipped++
			continue
		}
		for _, b := range s.Briefs {
			near.declare(b, rep)
		}
		c, err := stream(t, s, holds)
		if err != nil {
			return rep, fmt.Errorf("%s: %w", s.Path, err)
		}
		all = append(all, c)
		rep.add(c)
	}
	docs, err := documents(t, rep)
	if err != nil || o.Dry {
		return rep, err
	}
	for p, raw := range docs {
		if err := os.WriteFile(filepath.Join(t.Root, p), raw, 0o644); err != nil {
			return rep, err
		}
	}
	for _, c := range all {
		if err := c.write(t.Root); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

func stream(t *tree.Tree, s *tree.Stream, holds map[fact.ID][]tree.Hold) (change, error) {
	c := change{stream: s, files: map[string][]byte{}, records: map[string][]byte{}, source: map[fact.ID]string{}}
	readme := path.Join(s.Path, "README.md")
	raw, err := os.ReadFile(filepath.Join(t.Root, readme))
	if err != nil {
		return c, err
	}
	next, old, err := record.Readme(string(raw), s)
	if err != nil {
		return c, err
	}
	if next != string(raw) {
		c.files[readme] = []byte(next)
	}
	for _, b := range s.Briefs {
		if b.Path == "" || b.Meta == nil {
			return c, fmt.Errorf("%s is on the board and has no readable brief file, so its history would have no home: add the file or drop the row", b.ID)
		}
		events := slices.Clone(b.Events)
		if row := old[b.ID.Num()]; row != "" {
			events = append(events, note(b, row))
		}
		raw, err := os.ReadFile(filepath.Join(t.Root, b.Path))
		if err != nil {
			return c, err
		}
		c.source[b.ID] = string(raw)
		next, tables, err := brief(string(raw), b, holds[b.ID])
		if err != nil {
			return c, fmt.Errorf("%s: %w", b.Path, err)
		}
		for _, x := range tables {
			events = append(events, note(b, x))
		}
		if next != string(raw) {
			c.files[b.Path] = []byte(next)
		}
		if c.records[b.ID.Num()], err = encode(events); err != nil {
			return c, fmt.Errorf("%s: %w", b.Path, err)
		}
	}
	return c, nil
}

// note keeps the markdown a fact was taken from, so that what no fact covers is not lost.
func note(b *tree.Brief, text string) fact.Event {
	return fact.Event{V: 1, Kind: fact.KNote, Brief: b.ID, Basis: fact.Imported, Note: text}
}

// encode writes events oldest first, one a line, and proves that they read back.
func encode(events []fact.Event) ([]byte, error) {
	slices.SortStableFunc(events, func(a, b fact.Event) int { return a.At.Compare(b.At) })
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	for _, x := range events {
		from := out.Len()
		if err := e.Encode(x); err != nil {
			return nil, err
		}
		if _, err := fact.DecodeEvent(out.Bytes()[from:]); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

// brief moves the checks into the frontmatter and the read tables out of the body.
func brief(raw string, b *tree.Brief, holds []tree.Hold) (string, []string, error) {
	at := closing(raw)
	if at < 0 {
		return "", nil, errors.New("the frontmatter is not closed")
	}
	add := ""
	if b.Meta["title"] == nil && b.Title != "" && !b.Placeholder {
		add = "title: " + scalar(b.Title) + "\n" // until now only the README row had it
	}
	if paths, _ := legacy.Files(raw[at:]); len(paths) > 0 && b.Meta["files"] == nil {
		y, err := yaml.Marshal(map[string]any{"files": paths})
		if err != nil {
			return "", nil, err
		}
		add += string(y)
	}
	if len(holds) > 0 {
		y, err := holdList(holds)
		if err != nil {
			return "", nil, err
		}
		add += y
	}
	if len(b.Checks) > 0 {
		if b.Meta["checks"] != nil {
			return "", nil, errors.New("it has checks in its frontmatter and in a Verify table: keep one")
		}
		y, err := checks(b.Checks)
		if err != nil {
			return "", nil, err
		}
		add += y
	}
	end := at + strings.IndexByte(raw[at:]+"\n", '\n') + 1
	end = min(end, len(raw))
	body, tables := legacy.Strip(raw[end:])
	return insert(raw[:end], add) + body, tables, nil
}

// closing is the offset of the line that ends the frontmatter, or -1.
func closing(raw string) int {
	at := strings.IndexByte(raw, '\n') + 1
	if at == 0 || strings.TrimSpace(raw[:at]) != "---" {
		return -1
	}
	for at < len(raw) {
		l, _, _ := strings.Cut(raw[at:], "\n")
		if strings.TrimSpace(l) == "---" {
			return at
		}
		at += len(l) + 1
	}
	return -1
}

func scalar(s string) string {
	b, _ := yaml.Marshal(s)
	return strings.TrimSuffix(string(b), "\n")
}

// checks renders the frontmatter list and proves that it reads back to the same checks.
func checks(cs []fact.Check) (string, error) {
	text := func(s string) *yaml.Node {
		n := &yaml.Node{}
		n.SetString(s)
		return n
	}
	list := &yaml.Node{Kind: yaml.SequenceNode}
	for _, c := range cs {
		m := &yaml.Node{Kind: yaml.MappingNode}
		put := func(k, v string) {
			if v != "" {
				m.Content = append(m.Content, text(k), text(v))
			}
		}
		words := func(k string, list []string, style yaml.Style) {
			if len(list) > 0 {
				n := &yaml.Node{Kind: yaml.SequenceNode, Style: style}
				for _, x := range list {
					n.Content = append(n.Content, text(x))
				}
				m.Content = append(m.Content, text(k), n)
			}
		}
		put("id", c.ID)
		put("class", c.Class)
		words("tags", c.Tags, yaml.FlowStyle)
		put("env", c.Env)
		put("run", c.Run)
		if len(c.Expect) > 0 {
			xs := &yaml.Node{Kind: yaml.SequenceNode}
			for _, x := range c.Expect {
				n := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{text("kind"), text(x.Kind), text("op"), text(x.Op)}}
				if x.Path != "" {
					n.Content = append(n.Content, text("path"), text(x.Path))
				}
				n.Content = append(n.Content, text("value"), text(x.Value))
				xs.Content = append(xs.Content, n)
			}
			m.Content = append(m.Content, text("expect"), xs)
		}
		put("target", c.Target)
		words("repos", c.Repos, yaml.FlowStyle)
		put("in", c.In)
		words("needs", c.Needs, yaml.FlowStyle)
		put("text", c.Text)
		words("unmatched", c.Unmatched, 0)
		list.Content = append(list.Content, m)
	}
	var out bytes.Buffer
	e := yaml.NewEncoder(&out)
	e.SetIndent(2)
	if err := e.Encode(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{text("checks"), list}}); err != nil {
		return "", err
	}
	var back struct{ Checks any }
	if err := yaml.Unmarshal(out.Bytes(), &back); err != nil {
		return "", err
	}
	got, err := fact.DecodeChecks(back.Checks)
	if err != nil {
		return "", err
	}
	if fact.Digest(got) != fact.Digest(cs) {
		return "", errors.New("the checks do not read back as they were written")
	}
	return out.String(), nil
}

// write puts the records in place last: a stream is converted when the directory is there.
func (c change) write(root string) error {
	dir := filepath.Join(root, c.stream.Path)
	tmp := filepath.Join(dir, ".records-"+time.Now().UTC().Format("20060102T150405"))
	for num, raw := range c.records {
		if err := os.MkdirAll(filepath.Join(tmp, num), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, num, "import.jsonl"), raw, 0o644); err != nil {
			return err
		}
	}
	for p, raw := range c.files {
		if err := os.WriteFile(filepath.Join(root, p), raw, 0o644); err != nil {
			return err
		}
	}
	if len(c.records) == 0 {
		if err := os.MkdirAll(tmp, 0o755); err != nil {
			return err
		}
	}
	return os.Rename(tmp, filepath.Join(dir, "records"))
}
