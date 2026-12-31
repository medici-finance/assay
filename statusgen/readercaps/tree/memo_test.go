package tree

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/readercaps"
)

type mapMemo struct {
	facts          map[MemoKey]bool
	learned, asked int
}

func (m *mapMemo) Known(k MemoKey) bool { m.asked++; return m.facts[k] }
func (m *mapMemo) Learn(k MemoKey)      { m.learned++; m.facts[k] = true }

var memoReader = readercaps.Advertisement{Schema: readercaps.AdvertisementSchema, Provider: "reader", Version: "dev",
	Operations: []readercaps.Operation{{Operation: "syntax", Schemas: []string{"brief-v1"}, Semantics: []string{}}}}

const (
	needsFuture = "---\nreader-requirements: {schema: reader-requirements-v1, required: [{operation: dispatch, schemas: [], semantics: [future-v1]}]}\n---\n"
	needsSyntax = "---\nreader-requirements: {schema: reader-requirements-v1, required: [{operation: syntax, schemas: [brief-v1], semantics: []}]}\n---\n"
)

func putRecord(t *testing.T, root, name, raw string) string {
	t.Helper()
	path := filepath.Join(root, "docs", "streams", filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestMemoGivesTheFullReadsAnswer runs every awkward record alone, in a tree whose other
// records are already kept, and compares the kept-answer walk with the full one, twice.
func TestMemoGivesTheFullReadsAnswer(t *testing.T) {
	long := strings.Repeat("why: |-\n  "+strings.Repeat("x", 90)+"\n", 1)
	for i := 0; i < 900; i++ {
		long += "  " + strings.Repeat("y", 70) + "\n"
	}
	records := []string{
		"", "\n", "---", "---\n", "---\n---", "---\n---\n", "---\n\n---\n", " --- \t\nstream: a\n---\t\n", "# prose\n---\nreader-requirements: null\n---\n",
		"---\r\nstream: a\r\n---\r\nbody\r\n", "---\nstream: a\r\n---\nbody", "---\nstream: a\n ---\nstream: b\n---\n",
		"---\nstream: a\n----\n---\n", "---\nstream: a\nnever closed\n", "---\n: : :\n---\n", "---\n- a\n---\n", "---\nstream: a\nstream: b\n---\n",
		"---\nstream: a\n---\nIt is a register, not a stream.\n", "---\nfree text: here: now\n---\nIt is a register, not a stream.\n",
		needsFuture, needsSyntax, strings.ReplaceAll(needsFuture, "\n", "\r\n"),
		"---\nreader-requirements: null\n---\n", "---\nreader-requirements: {schema: reader-requirements-v1, required: []}\n---\n",
		"---\nissues: nope\n---\n", "---\nissues: nope\n---\nregister, not a stream\n",
		"---\n" + long + "---\nbody\n", "---\n" + long + needsFuture[4:], "---\n" + long,
		"---\nstream: \xff\n---\n", "---\nreader\u200b-requirements: 1\n---\n",
	}
	memo := &mapMemo{facts: map[MemoKey]bool{}}
	for i, raw := range records {
		for _, name := range []string{"svc/README.md", "svc/brief-02-b.md", "svc/done/brief-03-c.md", "intake/README.md"} {
			root := t.TempDir()
			putRecord(t, root, "aaa/README.md", "---\nstream: aaa\n---\n")
			putRecord(t, root, "aaa/brief-01-a.md", "---\nbrief: 1\n---\n")
			putRecord(t, root, name, raw)
			want := Check([]string{root}, memoReader)
			for pass := 0; pass < 2; pass++ {
				if got := CheckWithMemo([]string{root}, memoReader, memo); got != want {
					t.Errorf("record %d as %s, pass %d: %+v, the full read says %+v\n%.200q", i, name, pass, got, want, raw)
				}
			}
		}
	}
}

// TestMemoFrontmatterMatchesSplit compares the front-only read with briefdoc.Split over random
// line soup, including blocks that close on, just before and just after a read boundary.
func TestMemoFrontmatterMatchesSplit(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	pieces := []string{"---", "--- ", "---\r", "----", " ---", "a: b", "", "\r", "x\r\r", "\t---", "---x"}
	path := filepath.Join(t.TempDir(), "r.md")
	p := &prover{}
	check := func(raw string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		block, fenced, ok := p.frontmatter(path)
		want, _, err := briefdoc.Split(raw)
		switch {
		case ok && fenced && (err != nil || string(block) != want):
			t.Fatalf("block %q, Split says %q (%v) for %.200q", block, want, err, raw)
		case ok && !fenced && (err == nil || !strings.Contains(err.Error(), "first line")):
			t.Fatalf("called unfenced, Split says %q (%v) for %.200q", want, err, raw)
		case !ok && err == nil:
			t.Fatalf("a closed block was not found in %.200q", raw)
		}
	}
	for i := 0; i < 3000; i++ {
		var b strings.Builder
		if rng.Intn(4) > 0 {
			b.WriteString("---\n")
		}
		for n := rng.Intn(7); n >= 0; n-- {
			b.WriteString(pieces[rng.Intn(len(pieces))])
			if n > 0 || rng.Intn(2) == 0 {
				b.WriteString("\n")
			}
		}
		check(b.String())
	}
	for size := 2*frontChunk - 12; size < 2*frontChunk+4; size++ {
		for _, tail := range []string{"\n---", "\n---\n", "\r\n---\r\nbody"} {
			check("---\n" + strings.Repeat("z", size) + tail)
		}
	}
}

// TestMemoKeepsOnlyRequirementFreeRecords: a second walk parses nothing it kept, and a record
// that declares anything, or cannot be read, is never among what is kept.
func TestMemoKeepsOnlyRequirementFreeRecords(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 20; i++ {
		putRecord(t, root, fmt.Sprintf("svc/brief-%02d-a.md", i), fmt.Sprintf("---\nbrief: %d\n---\n", i))
	}
	putRecord(t, root, "svc/README.md", "---\nstream: svc\n---\n")
	memo := &mapMemo{facts: map[MemoKey]bool{}}
	if got := CheckWithMemo([]string{root}, memoReader, memo); got.State != readercaps.Supported || memo.learned != 22 {
		t.Fatalf("first walk: %+v, kept %d answers, want 22 (21 records and one stream index)", got, memo.learned)
	}
	memo.learned = 0
	if got := CheckWithMemo([]string{root}, memoReader, memo); got.State != readercaps.Supported || memo.learned != 0 {
		t.Fatalf("second walk: %+v, parsed %d records again, want 0", got, memo.learned)
	}
	for _, raw := range []string{needsSyntax, needsFuture, "---\n: : :\n---\n", "---\nopen\n"} {
		memo.learned = 0
		putRecord(t, root, "svc/brief-99-z.md", raw)
		CheckWithMemo([]string{root}, memoReader, memo)
		if memo.learned != 0 {
			t.Errorf("an answer was kept for %q", raw)
		}
	}
	// The same record asked by a reader that no longer supports it is refused.
	putRecord(t, root, "svc/brief-99-z.md", needsSyntax)
	other := memoReader
	other.Operations = []readercaps.Operation{}
	if got := CheckWithMemo([]string{root}, other, memo); got.State != readercaps.Unsupported {
		t.Errorf("a requirement one reader met was waived for another: %+v", got)
	}
}
