package harnessrefinement

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Sources is the pinned, attributed upstream evidence: small verbatim
// excerpts of files at an exact revision, each with its own hash, and the
// hash of the whole file it came from.
type Sources struct {
	Repository string       `json:"repository"`
	Revision   string       `json:"revision"`
	Retrieved  string       `json:"retrieved"`
	License    string       `json:"license"`
	Notice     string       `json:"notice"`
	Files      []SourceFile `json:"files"`
	Excerpts   []Excerpt    `json:"excerpts"`
}

// SourceFile is one upstream file as retrieved.
type SourceFile struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Excerpt is a verbatim quotation and its sha256.
type Excerpt struct {
	ID     string `json:"id"`
	File   string `json:"file"`
	Text   string `json:"text"`
	SHA256 string `json:"sha256"`
}

var (
	revisionRe = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hexRe      = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Check refuses unpinned sources and any excerpt whose text no longer hashes
// to its recorded sha256.
func (s Sources) Check() error {
	if !revisionRe.MatchString(s.Revision) || s.Repository == "" || s.License == "" {
		return fmt.Errorf("%w: sources are not pinned and attributed", ErrEvidence)
	}
	files := map[string]bool{}
	for _, f := range s.Files {
		if !hexRe.MatchString(f.SHA256) || f.Bytes <= 0 {
			return fmt.Errorf("%w: source file %s hash", ErrEvidence, f.Path)
		}
		files[f.Path] = true
	}
	for _, e := range s.Excerpts {
		if !files[e.File] {
			return fmt.Errorf("%w: excerpt %s cites unpinned file %s", ErrEvidence, e.ID, e.File)
		}
		if sha(e.Text) != e.SHA256 {
			return fmt.Errorf("%w: excerpt %s text does not match its sha256", ErrEvidence, e.ID)
		}
	}
	return nil
}

func (s Sources) excerpt(id string) (Excerpt, bool) {
	for _, e := range s.Excerpts {
		if e.ID == id {
			return e, true
		}
	}
	return Excerpt{}, false
}

// Claim is one statement the report makes. A source claim quotes an excerpt;
// a result claim names a path into results.json and the value found there.
type Claim struct {
	ID    string          `json:"id"`
	Text  string          `json:"text"`
	Kind  string          `json:"kind"`
	Ref   string          `json:"ref"`
	Quote string          `json:"quote"`
	Value json.RawMessage `json:"value"`
}

// CheckClaims dereferences every claim: a source claim's quote must occur in
// a hash-checked excerpt; a result claim's value must be what the retained
// results hold at its path.
func CheckClaims(claims []Claim, s Sources, results []byte) error {
	if err := s.Check(); err != nil {
		return err
	}
	var doc any
	if err := json.Unmarshal(results, &doc); err != nil {
		return fmt.Errorf("%w: results: %v", ErrEvidence, err)
	}
	if len(claims) == 0 {
		return fmt.Errorf("%w: no claims", ErrEvidence)
	}
	for _, c := range claims {
		switch c.Kind {
		case "source":
			e, ok := s.excerpt(c.Ref)
			if !ok || c.Quote == "" || !strings.Contains(e.Text, c.Quote) {
				return fmt.Errorf("%w: claim %s does not dereference excerpt %s", ErrEvidence, c.ID, c.Ref)
			}
		case "result":
			got, err := lookup(doc, c.Ref)
			if err != nil {
				return fmt.Errorf("%w: claim %s: %v", ErrEvidence, c.ID, err)
			}
			var want any
			if err := json.Unmarshal(c.Value, &want); err != nil {
				return fmt.Errorf("%w: claim %s value", ErrEvidence, c.ID)
			}
			if canon(got) != canon(want) {
				return fmt.Errorf("%w: claim %s says %s, results hold %s", ErrEvidence, c.ID, canon(want), canon(got))
			}
		default:
			return fmt.Errorf("%w: claim %s kind %q", ErrEvidence, c.ID, c.Kind)
		}
	}
	return nil
}

// CheckResults refuses retained results that are not exactly what the
// protocol produces from the fixtures now.
func CheckResults(retained []byte, recomputed Result) error {
	want, err := MarshalResult(recomputed)
	if err != nil {
		return err
	}
	if !bytes.Equal(bytes.TrimSpace(retained), bytes.TrimSpace(want)) {
		return fmt.Errorf("%w: results.json is not the recomputed trial result", ErrEvidence)
	}
	return nil
}

// CheckReport refuses a report that omits a claim's text or states a
// verdict other than the derived one.
func CheckReport(report string, claims []Claim, res Result) error {
	for _, c := range claims {
		if !strings.Contains(report, c.Text) {
			return fmt.Errorf("%w: report omits claim %s", ErrEvidence, c.ID)
		}
	}
	line := "Verdict: **" + res.Decision.Verdict + "**"
	if !strings.Contains(report, line) {
		return fmt.Errorf("%w: report does not state %q", ErrEvidence, line)
	}
	for _, v := range []string{"GO", "NO-GO", "UNKNOWN"} {
		if v != res.Decision.Verdict && strings.Contains(report, "Verdict: **"+v+"**") {
			return fmt.Errorf("%w: report states verdict %s", ErrEvidence, v)
		}
	}
	return nil
}

// MarshalResult is the canonical results.json encoding.
func MarshalResult(r Result) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func lookup(doc any, path string) (any, error) {
	cur := doc
	for _, part := range strings.Split(path, ".") {
		switch v := cur.(type) {
		case map[string]any:
			next, ok := v[part]
			if !ok {
				return nil, fmt.Errorf("no %q at %s", part, path)
			}
			cur = next
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(v) {
				return nil, fmt.Errorf("bad index %q at %s", part, path)
			}
			cur = v[i]
		default:
			return nil, fmt.Errorf("cannot descend into %s", path)
		}
	}
	return cur, nil
}

func canon(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
