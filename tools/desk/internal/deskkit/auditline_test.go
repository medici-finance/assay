package deskkit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// wholeParse is the reader every question went through before SelectEntries: it decodes each line.
func wholeParse(t *testing.T) ([]Entry, error) {
	t.Helper()
	paths, err := segmentPaths()
	if err != nil {
		t.Fatal(err)
	}
	var all []Entry
	for _, path := range paths {
		f, err := os.Open(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for n := 1; sc.Scan(); n++ {
			raw := strings.TrimSpace(sc.Text())
			if raw == "" {
				continue
			}
			var e Entry
			if err := json.Unmarshal([]byte(raw), &e); err != nil {
				where := ""
				if base := filepath.Base(path); base != "audit.jsonl" {
					where = " of " + base
				}
				return nil, Unverifiable(fmt.Sprintf("malformed audit line %d%s — run `deskaudit recover` (quarantines the bad line and carries good entries forward; a plain move resets the budget + idempotency)", n, where), err)
			}
			all = append(all, e)
		}
		if err := sc.Err(); err != nil {
			return nil, Unverifiable("error scanning audit file", err)
		}
	}
	return all, nil
}

// ledgerDir is an empty state directory, there before anything is logged.
func ledgerDir(t *testing.T) string {
	t.Helper()
	dir := setup(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// ledgerLines makes ledger lines: what Log writes, and everything else a file can hold.
type ledgerLines struct {
	*rand.Rand
	now time.Time
}

func (g ledgerLines) pick(of ...string) string { return of[g.Intn(len(of))] }

func (g ledgerLines) entry() Entry {
	e := Entry{
		TS:         g.now.Add(-time.Duration(g.Intn(8*3600)) * time.Second).UTC().Format(time.RFC3339),
		Tool:       g.pick("deskpost", "deskpost.test", "deskwt", "deskfile", "deskautolane", "loopengine", "unheard-of"),
		Verb:       g.pick("ready", "new", "prs", "actions", AutoLaneVerbMerge, AutoLaneVerbEject, "comment:1"),
		ArgsDigest: Sha256Hex([]byte{byte(g.Intn(9))}),
		Repo:       g.pick("example-org/repo", "example-org/other", "Example-Org/Repo", ""),
		Result:     g.pick(ResultOK, ResultNoop, ResultRefused, ResultUnwritten, ResultDryRun),
		Detail:     g.pick("", "plain", "two\nlines\t\"quoted\" \\ <b>&", "caf\u00e9 \u2014 \u65e5\u672c \U0001f600", "\u2028\u0001", "bad \xff byte", strings.Repeat("long ", g.Intn(400))),
		SessionTag: g.pick("one", "two", "caf\u00e9", "a\"b"),
	}
	if g.Intn(4) > 0 {
		pr := g.Intn(4)
		e.PR = &pr
	}
	if g.Intn(3) > 0 {
		h := g.pick("", "aaaa", "bbbb")
		e.HeadSHA = &h
	}
	if g.Intn(9) == 0 {
		e.BodyDigest, e.Title = "d", "a title"
	}
	if g.Intn(40) == 0 {
		e.TS = g.pick("", "yesterday", "2026-12-01T10:00:00+02:00")
	}
	return e
}

func (g ledgerLines) good() string {
	b, err := json.Marshal(g.entry())
	if err != nil {
		panic(err)
	}
	return string(b)
}

// odd is a line encoding/json accepts although Log never wrote one like it.
func (g ledgerLines) odd() string {
	return g.pick(
		`{}`, `null`, ` {"ts":"2026-12-01T00:00:00Z", "tool" : "deskpost"} `, "", "  \t",
		`{"tool":"deskwt","tool":"deskpost","verb":"ready"}`,
		`{"tool":"deskpost","repo":"example-org/repo","pr":1,"pr":null}`, `{"tool":"deskpost","headSHA":"aaaa","headSHA":null}`,
		`{"TOOL":"deskpost","Verb":"ready","repo":"example-org/repo","pr":1}`,
		`{"tool":"desk\u0070ost","verb":"ready","repo":"example-org\/repo","pr":1}`,
		`{"tool":"deskpost","extra":{"a":[1,2,"}"]},"pr":2}`,
		`{"tool":null,"verb":"ready","pr":null,"headSHA":null}`,
		`{"pr":-1,"repo":"example-org/repo"}`, `{"pr":12345678901,"repo":"example-org/repo"}`,
		`{"detail":"\ud800 alone","tool":"deskpost"}`, `{"detail":"\ud83d\ude00","tool":"deskpost"}`,
		"{\"detail\":\"\xff\xfe\",\"tool\":\"deskpost\"}",
		"{\"detail\":\"\x7f\",\"tool\":\"deskpost\"}",
	)
}

// bad is a line encoding/json refuses.
func (g ledgerLines) bad() string {
	return g.pick(
		`{oops`, `{"ts":"2026-12-01T00:00:00Z","tool":"deskwt"`, `{"tool":"deskwt"}{"tool":"deskwt"}`,
		`{"pr":"1"}`, `{"pr":1.5}`, `{"pr":01}`, `{"pr":true}`, `{"pr":}`, `{"pr":99999999999999999999}`, `{"tool":7}`, `{"headSHA":nul}`,
		`{"headSHA":1}`, `{"detail":"\x"}`, `{"detail":"\u12g4"}`, `{"detail":"\u+123"}`, "{\"detail\":\"a\tb\"}", "{\"detail\":\"12345678\x01\"}",
		`{"tool":"deskwt",}`, `{"tool":"deskwt" "verb":"x"}`, `{"tool"}`, `{"tool":}`, `{tool:"deskwt"}`, `{"detail":"x}`, `{"detail":"x\"}`,
		`{"tool":"deskwt"} x`, `[]`, `"x"`, `7`, `{"tool":"deskwt"]`, `{,}`, `{"`, `{"tool":"deskwt","`, `}`, `{`,
	)
}

// mangled is a good line with a few bytes changed, dropped or doubled.
func (g ledgerLines) mangled() string {
	b := []byte(g.good())
	for range 1 + g.Intn(3) {
		switch i := g.Intn(len(b)); g.Intn(3) {
		case 0:
			b[i] = "\"\\{}:,0n\x00\x1f \xc3u"[g.Intn(13)]
		case 1:
			b = slices.Delete(b, i, i+1)
		default:
			b = slices.Insert(b, i, b[i])
		}
	}
	return strings.ReplaceAll(string(b), "\n", "")
}

func sameLine(a, b *LedgerLine) bool {
	str := func(l *LedgerLine) string {
		return fmt.Sprintf("%q %q %q %q %q %q %d %v", l.TS, l.Tool, l.Verb, l.Repo, l.HeadSHA, l.SessionTag, l.PR, l.HasPR)
	}
	return str(a) == str(b)
}

// checkLine holds parse to its promise: it never takes a line encoding/json refuses, and reads the
// same values from the ones it takes.
func checkLine(t *testing.T, line string) (taken bool) {
	t.Helper()
	var got, want LedgerLine
	if !got.parse([]byte(line)) {
		return false
	}
	var e Entry
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		t.Fatalf("parse took a line that encoding/json refuses (%v): %q", err, line)
	}
	if want.from(&e); !sameLine(&got, &want) {
		t.Fatalf("parse read %+v, encoding/json %+v: %q", got, want, line)
	}
	return true
}

func TestLedgerLineNeverTakesMoreThanJSON(t *testing.T) {
	g := ledgerLines{rand.New(rand.NewSource(1)), time.Now()}
	good, taken := 0, 0
	for range 30000 {
		line := g.good()
		if !strings.Contains(line, `\ufffd`) && !strings.Contains(line, `a\"b`) { // an escape in a selecting field is left to encoding/json
			good++
			if checkLine(t, line) {
				taken++
			}
		}
		checkLine(t, g.odd())
		checkLine(t, g.bad())
		checkLine(t, g.mangled())
	}
	if taken != good {
		t.Errorf("parse took %d of %d lines as Log writes them, want all: each of the others is decoded whole", taken, good)
	}
}

func FuzzLedgerLine(f *testing.F) {
	g := ledgerLines{rand.New(rand.NewSource(2)), time.Now()}
	for range 40 {
		f.Add(g.good())
		f.Add(g.odd())
		f.Add(g.bad())
	}
	f.Fuzz(func(t *testing.T, line string) { checkLine(t, line) })
}

// The rows a question gets are those it would have picked from the whole parse, in its order, and a
// ledger the whole parse refuses is refused in the same words.
func TestSelectEntriesAnswersLikeTheWholeParse(t *testing.T) {
	defer func(n int) { halfRowTries = n }(halfRowTries)
	halfRowTries = 0 // nobody writes here, and many of these ledgers end without a newline
	now := time.Now()
	hourAgo := now.Add(-time.Hour)
	questions := map[string]struct {
		want func(*LedgerLine) bool
		same func(*Entry) bool
	}{
		"everything": {nil, func(*Entry) bool { return true }},
		"nothing":    {func(*LedgerLine) bool { return false }, func(*Entry) bool { return false }},
		"a change": {OnPR("example-org/repo", 1), func(e *Entry) bool {
			return e.Repo == "example-org/repo" && e.PR != nil && *e.PR == 1
		}},
		"change 0": {OnPR("example-org/repo", 0), func(e *Entry) bool {
			return e.Repo == "example-org/repo" && e.PR != nil && *e.PR == 0
		}},
		"the lane": {OnAutoLane(AutoLaneVerbMerge), func(e *Entry) bool {
			return e.Verb == AutoLaneVerbMerge && CanonicalToolKeyOr(e.Tool) == AutoLaneToolName
		}},
		"the last hour": {func(l *LedgerLine) bool { return !l.Before(hourAgo) }, func(e *Entry) bool {
			ts, err := time.Parse(time.RFC3339, e.TS)
			return err != nil || !ts.Before(hourAgo)
		}},
		"a session": {func(l *LedgerLine) bool { return string(l.SessionTag) == `a"b` }, func(e *Entry) bool { return e.SessionTag == `a"b` }},
		"a head":    {func(l *LedgerLine) bool { return string(l.HeadSHA) == "aaaa" }, func(e *Entry) bool { return e.HeadSHA != nil && *e.HeadSHA == "aaaa" }},
	}
	refused := 0
	for seed := int64(0); seed < 150; seed++ {
		dir := ledgerDir(t)
		g := ledgerLines{rand.New(rand.NewSource(seed)), now}
		for _, name := range []string{"audit.jsonl.2026-11-01", "audit.jsonl.2026-11-01.1", "audit.jsonl.2026-11-02", "audit.jsonl"} {
			var b strings.Builder
			for range g.Intn(60) {
				switch n := g.Intn(1000); {
				case n < 3:
					b.WriteString(g.bad())
				case n < 6:
					b.WriteString(g.mangled())
				case n < 8:
					b.WriteString(`{"tool":"deskpost","detail":"` + strings.Repeat("x", 70_000) + `"}`)
				case n < 60:
					b.WriteString(g.odd())
				default:
					b.WriteString(g.good())
				}
				b.WriteString(g.pick("\n", "\n", "\n", "\r\n", "\n\n"))
			}
			if g.Intn(8) == 0 {
				b.WriteString(g.good()) // no newline yet
			}
			if g.Intn(60) == 0 {
				b.WriteString(`{"detail":"` + strings.Repeat("x", tailMaxLine) + `"}` + "\n")
			}
			if g.Intn(10) > 0 {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(b.String()), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		all, wantErr := wholeParse(t)
		if wantErr != nil {
			refused++
		}
		for name, q := range questions {
			var want []Entry
			for i := range all {
				if q.same(&all[i]) {
					want = append(want, all[i])
				}
			}
			got, err := SelectEntries(q.want)
			if fmt.Sprint(err) != fmt.Sprint(wantErr) || ExitCodeOf(err) != ExitCodeOf(wantErr) {
				t.Fatalf("seed %d, %s: refusal %v, the whole parse says %v", seed, name, err, wantErr)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("seed %d, %s: %d rows, the whole parse gives %d, or they differ", seed, name, len(got), len(want))
			}
		}
		first, err := FirstTS()
		switch {
		case fmt.Sprint(err) != fmt.Sprint(wantErr):
			t.Fatalf("seed %d: FirstTS refuses with %v, the whole parse with %v", seed, err, wantErr)
		case len(all) > 0 && first != all[0].TS, len(all) == 0 && first != "":
			t.Fatalf("seed %d: FirstTS = %q", seed, first)
		}
		for _, tool := range []string{"deskpost", "deskwt"} {
			want, wantPointsErr := []auditPoint(nil), wantErr
			if wantErr == nil {
				want, wantPointsErr = pointsFrom(all, tool, tool)
				sortPoints(want)
			}
			limit := boundedReadMaxLines
			boundedReadMaxLines = 0 // straight to the read of the whole ledger
			got, arm, err := readPoints(tool, now)
			boundedReadMaxLines = limit
			if fmt.Sprint(err) != fmt.Sprint(wantPointsErr) || err == nil && (arm != LedgerReadWhole && len(all) > 0 || !reflect.DeepEqual(got, want)) {
				t.Fatalf("seed %d, the meters of %s: %d points (%s, %v), want %d (%v)", seed, tool, len(got), arm, err, len(want), wantPointsErr)
			}
		}
	}
	if refused < 20 || refused > 130 {
		t.Errorf("%d of 150 ledgers were malformed: the test needs plenty of both kinds", refused)
	}
}

// Writers append to a ledger that was just rotated while questions are asked: none is refused over a
// row still being written, and the last answer has every row.
func TestSelectEntriesBesideWriters(t *testing.T) {
	dir := ledgerDir(t)
	pr := 1
	row := Entry{Tool: "deskpost", Verb: "ready", Repo: "example-org/repo", PR: &pr, Result: ResultOK}
	if err := Log(row); err != nil {
		t.Fatal(err)
	}
	yesterday := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "audit.jsonl"), yesterday, yesterday); err != nil {
		t.Fatal(err)
	}
	if err := Log(row); err != nil { // rotates
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				if err := Log(row); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	defer wg.Wait() // also after a failure: the next test has a ledger of its own
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	for {
		if _, err := SelectEntries(OnPR("example-org/repo", 1)); err != nil {
			t.Fatal(err)
		}
		select {
		case <-done:
			got, err := SelectEntries(OnPR("example-org/repo", 1))
			if err != nil || len(got) != 202 {
				t.Fatalf("%d rows, want 202: %v", len(got), err)
			}
			if segs, _ := segmentPaths(); len(segs) != 2 {
				t.Fatalf("the ledger spans %v, want one rotated file and the live one", segs)
			}
			return
		default:
		}
	}
}

// A reader that comes while the last row is half written waits for the rest of it, from both ends of the
// ledger; a row that never gets its end is still refused.
func TestLedgerRowHalfWritten(t *testing.T) {
	dir := ledgerDir(t)
	path := filepath.Join(dir, "audit.jsonl")
	line := `{"ts":"2026-11-01T00:00:00Z","tool":"deskpost","repo":"example-org/repo","pr":1,"result":"ok"}` + "\n"
	for name, read := range map[string]func() (int, error){
		"whole": func() (int, error) { got, err := LoadEntries(); return len(got), err },
		"tail": func() (int, error) {
			lines, _, err := TailLines(2)
			for _, l := range lines {
				if err == nil {
					err = json.Unmarshal([]byte(l), &Entry{})
				}
			}
			return len(lines), err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(line+line[:40]), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := read(); err == nil {
				t.Fatal("a row without its end was taken for a whole one")
			}
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()
			wrote := make(chan error, 1)
			go func() {
				time.Sleep(10 * time.Millisecond)
				_, err := f.WriteString(line[40:])
				wrote <- err
			}()
			n, err := read()
			if werr := <-wrote; werr != nil {
				t.Fatal(werr)
			}
			if err != nil || n != 2 {
				t.Fatalf("%d rows, want 2: %v", n, err)
			}
		})
	}
}

// A copy somebody left beside the ledger is not history: its rows would be counted twice.
func TestBackupBesideTheLedgerIsNotRead(t *testing.T) {
	dir := ledgerDir(t)
	line := `{"ts":"2026-11-01T00:00:00Z","tool":"deskpost","repo":"example-org/repo","pr":1,"result":"ok"}` + "\n"
	for _, name := range []string{"audit.jsonl", "audit.jsonl.bak", "audit.jsonl.2026-11-01.bak", "audit.jsonl.bak.2026-11-01"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := SelectEntries(OnPR("example-org/repo", 1)); err != nil || len(got) != 1 {
		t.Fatalf("%d rows, want the one of the ledger itself: %v", len(got), err)
	}
}

// A question about few rows must not pay for decoding the others.
func TestSelectEntriesDecodesOnlyWhatIsAsked(t *testing.T) {
	dir := ledgerDir(t)
	g := ledgerLines{rand.New(rand.NewSource(3)), time.Now()}
	var b strings.Builder
	for range 2000 {
		e := g.entry()
		e.Repo, e.SessionTag, e.Detail = "example-org/other", "one", "plain"
		line, _ := json.Marshal(e)
		b.Write(append(line, '\n'))
	}
	if err := os.WriteFile(filepath.Join(dir, "audit.jsonl"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	ask := func() {
		if got, err := SelectEntries(OnPR("example-org/repo", 1)); err != nil || len(got) != 0 {
			t.Fatalf("%d rows: %v", len(got), err)
		}
	}
	if allocs := testing.AllocsPerRun(5, ask); allocs > 500 {
		t.Errorf("%.0f allocations for 2000 rows none of which is asked for, want next to none", allocs)
	}
}
