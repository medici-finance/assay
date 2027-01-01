package deskkit

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func settleQuickly(t *testing.T) {
	t.Helper()
	saved := ledgerSettled
	ledgerSettled = 20 * time.Millisecond
	t.Cleanup(func() { ledgerSettled = saved })
}

func settle() { time.Sleep(30 * time.Millisecond) }

func rereadDir(t *testing.T) string {
	t.Helper()
	dir := setup(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func rereadRow(i int) string {
	pr := i % 7
	b, _ := json.Marshal(Entry{TS: "2026-12-01T00:00:00Z", Tool: "deskpost", Verb: "ready", Repo: "example-org/repo",
		PR: &pr, Result: ResultOK, Detail: fmt.Sprintf("row %06d", i)})
	return string(b) + "\n"
}

func writeLedger(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendLedger(t *testing.T, path, body string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(body); err != nil {
		t.Fatal(err)
	}
}

// sameAsWholeRead compares one read with LoadEntries, rows and refusal alike.
func sameAsWholeRead(t *testing.T, r *LedgerReader, after string) []Entry {
	t.Helper()
	got, gotErr := r.Load()
	want, wantErr := SelectEntries(r.Want)
	if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || ExitCodeOf(gotErr) != ExitCodeOf(wantErr) {
		t.Fatalf("after %s: refusal %v, LoadEntries says %v", after, gotErr, wantErr)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("after %s: %d rows, LoadEntries has %d, or they differ", after, len(got), len(want))
	}
	return got
}

// Whatever happens to the ledger between two reads, the second one returns what LoadEntries
// returns, and it leaves the rows of the first as they were.
func TestLedgerReaderAlwaysAgreesWithLoadEntries(t *testing.T) {
	defer func(n int) { halfRowTries = n }(halfRowTries)
	halfRowTries = 0 // nobody writes here, and some of these ledgers end without a newline
	settleQuickly(t)
	for seed := int64(1); seed <= 8; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			dir, rnd, n := rereadDir(t), rand.New(rand.NewSource(seed)), 0
			live := filepath.Join(dir, "audit.jsonl")
			rows := func(k int) string {
				var b strings.Builder
				for range k {
					n++
					b.WriteString(rereadRow(n))
				}
				return b.String()
			}
			for d := 1; d <= 3; d++ {
				writeLedger(t, filepath.Join(dir, fmt.Sprintf("audit.jsonl.2026-11-%02d", d)), rows(4))
			}
			writeLedger(t, live, rows(3))

			closed := func() string {
				paths, _ := segmentPaths()
				return paths[rnd.Intn(len(paths))] // any file, the live one too
			}
			rewrite := func(p string, change func(string) string, restoreTime, inPlace bool) {
				b, err := os.ReadFile(p)
				if err != nil {
					return
				}
				info, _ := os.Stat(p)
				to := p
				if !inPlace {
					to = filepath.Join(dir, ".new")
				}
				writeLedger(t, to, change(string(b)))
				if !inPlace {
					if err := os.Rename(to, p); err != nil {
						t.Fatal(err)
					}
				}
				if restoreTime {
					_ = os.Chtimes(p, info.ModTime(), info.ModTime())
				}
			}
			edit := func(s string) string { return strings.Replace(s, `"ok"`, `"no"`, 1) }
			day := 3
			changes := []struct {
				name string
				do   func()
			}{
				{"nothing", func() {}},
				{"an append", func() { appendLedger(t, live, rows(1+rnd.Intn(3))) }},
				{"blank lines", func() { appendLedger(t, live, "\n  \r\n"+rows(1)) }},
				{"a row without its newline", func() { appendLedger(t, live, strings.TrimSuffix(rows(1), "\n")) }},
				{"half a row", func() { appendLedger(t, live, rows(1)[:40]) }},
				{"a newline", func() { appendLedger(t, live, "\n") }},
				{"a malformed line", func() { appendLedger(t, closed(), "{oops\n") }},
				{"a rotation", func() {
					day++
					_ = os.Rename(live, filepath.Join(dir, fmt.Sprintf("audit.jsonl.2026-11-%02d", day)))
					if rnd.Intn(2) == 0 {
						appendLedger(t, live, rows(2))
					}
				}},
				{"a recovery", func() {
					if _, err := RecoverCorruptAudit(); err != nil {
						t.Fatal(err)
					}
				}},
				{"an edit of the same size", func() { rewrite(closed(), edit, false, true) }},
				{"an edit with its time put back", func() { rewrite(closed(), edit, true, true) }},
				{"a replacement with its time put back", func() { rewrite(closed(), edit, true, false) }},
				{"a truncation", func() { rewrite(closed(), func(s string) string { return s[:len(s)/2] }, false, true) }},
				{"a removal", func() { _ = os.Remove(closed()) }},
				{"a copy of the live file as a segment", func() {
					if b, err := os.ReadFile(live); err == nil {
						writeLedger(t, filepath.Join(dir, "audit.jsonl.2026-10-01"), string(b))
					}
				}},
			}
			var r LedgerReader
			if seed%2 == 0 {
				r.Want = func(l *LedgerLine) bool { return l.PR%2 == 0 }
			}
			held := sameAsWholeRead(t, &r, "the first read")
			for range 60 {
				before := append([]Entry(nil), held...)
				c := changes[rnd.Intn(len(changes))]
				if rnd.Intn(3) > 0 {
					settle()
				}
				c.do()
				if rnd.Intn(3) == 0 {
					settle() // long enough ago by the next read
				}
				now := sameAsWholeRead(t, &r, c.name)
				if !reflect.DeepEqual(before, append([]Entry(nil), held...)) {
					t.Fatalf("after %s: the rows of the read before have changed", c.name)
				}
				held = now
				if _, err := LoadEntries(); err != nil && rnd.Intn(2) == 0 {
					if _, err := RecoverCorruptAudit(); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

// The second read parses the rows written since the first, and no others, also across a rotation.
func TestLedgerReaderParsesOnlyWhatIsNew(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("no change time here: closed segments are parsed every time")
	}
	settleQuickly(t)
	dir := rereadDir(t)
	live := filepath.Join(dir, "audit.jsonl")
	for d := 1; d <= 3; d++ {
		writeLedger(t, filepath.Join(dir, fmt.Sprintf("audit.jsonl.2026-11-%02d", d)), rereadRow(d)+rereadRow(d))
	}
	writeLedger(t, live, rereadRow(7)+rereadRow(8))
	settle()
	var r LedgerReader
	parsed := func(what string, want int64) {
		t.Helper()
		before := LedgerRowsParsed()
		if _, err := r.Load(); err != nil {
			t.Fatal(err)
		}
		if got := LedgerRowsParsed() - before; got != want {
			t.Errorf("after %s: %d rows parsed, want %d", what, got, want)
		}
		sameAsWholeRead(t, &r, what)
	}
	parsed("the first read", 8)
	parsed("nothing", 0)
	appendLedger(t, live, rereadRow(9))
	parsed("an append", 1)
	if err := os.Rename(live, filepath.Join(dir, "audit.jsonl.2026-11-04")); err != nil {
		t.Fatal(err)
	}
	appendLedger(t, live, rereadRow(10)+rereadRow(11))
	parsed("a rotation", 2)
	settle()
	parsed("the rotated file had just changed", 3)
	parsed("it is settled", 0)
}

// Two changes inside one tick of the file system's clock leave the same times. A segment that was
// changed shortly before it was read is therefore parsed again, however equal it looks.
func TestLedgerReaderDoesNotTrustAFreshSegment(t *testing.T) {
	dir := rereadDir(t)
	old := time.Now().Add(-48 * time.Hour)
	seg := filepath.Join(dir, "audit.jsonl.2026-11-01")
	writeLedger(t, seg, rereadRow(1)+rereadRow(2))
	if err := os.Chtimes(seg, old, old); err != nil { // an old modification time proves nothing
		t.Fatal(err)
	}
	var r LedgerReader
	sameAsWholeRead(t, &r, "the first read")
	before := LedgerRowsParsed()
	if _, err := r.Load(); err != nil {
		t.Fatal(err)
	}
	if got := LedgerRowsParsed() - before; got != 2 {
		t.Fatalf("%d rows of a segment changed a moment ago were parsed again, want both", got)
	}
}

// A read that comes while the last row is half written waits for the rest of it, the first read as
// well as one that keeps rows from before. The half row is never kept: once it is whole it is there,
// once, and a half that never gets its end is refused each time.
func TestLedgerReaderHalfWrittenRow(t *testing.T) {
	for _, before := range []int{0, 1, 3} { // reads made before the row is begun
		t.Run(fmt.Sprint(before, " reads before"), func(t *testing.T) {
			live := filepath.Join(rereadDir(t), "audit.jsonl")
			writeLedger(t, live, rereadRow(1))
			var r LedgerReader
			for range before {
				sameAsWholeRead(t, &r, "a whole row")
			}
			row := rereadRow(2)
			appendLedger(t, live, row[:40])
			wrote := make(chan error, 1)
			go func() {
				time.Sleep(10 * time.Millisecond)
				f, err := os.OpenFile(live, os.O_APPEND|os.O_WRONLY, 0o600)
				if err == nil {
					_, err = f.WriteString(row[40:])
					_ = f.Close()
				}
				wrote <- err
			}()
			rows, err := r.Load()
			if werr := <-wrote; werr != nil {
				t.Fatal(werr)
			}
			if err != nil || len(rows) != 2 {
				t.Fatalf("%d rows, want 2: %v", len(rows), err)
			}
			parsed := LedgerRowsParsed()
			if rows, err = r.Load(); err != nil || len(rows) != 2 || LedgerRowsParsed() != parsed {
				t.Fatalf("the next read: %d rows, %d parsed again, want 2 and none: %v", len(rows), LedgerRowsParsed()-parsed, err)
			}

			appendLedger(t, live, row[:40])
			for range 2 {
				if _, err := r.Load(); ExitCodeOf(err) != ExitUnverifiable {
					t.Fatalf("a row that never got its end: %v", err)
				}
			}
			appendLedger(t, live, row[40:])
			if got := sameAsWholeRead(t, &r, "the end of the row"); len(got) != 3 {
				t.Fatalf("%d rows, want 3", len(got))
			}
		})
	}
}

// A row begun while a read is under way is the next read's. The ledger is longer than the scanner's
// buffer, so the read comes to its end after the half row is there.
func TestLedgerReaderRowBegunDuringTheRead(t *testing.T) {
	live := filepath.Join(rereadDir(t), "audit.jsonl")
	var b strings.Builder
	for i := range 1000 {
		b.WriteString(rereadRow(i))
	}
	writeLedger(t, live, b.String())
	row, begun := rereadRow(1000), false
	r := LedgerReader{Want: func(*LedgerLine) bool {
		if !begun {
			begun = true
			appendLedger(t, live, row[:40])
		}
		return true
	}}
	if rows, err := r.Load(); err != nil || len(rows) != 1000 {
		t.Fatalf("%d rows, want the 1000 that were whole: %v", len(rows), err)
	}
	appendLedger(t, live, row[40:])
	if rows := sameAsWholeRead(t, &r, "the end of the row"); len(rows) != 1001 {
		t.Fatalf("%d rows, want 1001", len(rows))
	}
}

// Writers append while a reader reads: each read holds all rows written before it began, and the
// last one is LoadEntries' answer.
func TestLedgerReaderBesideWriters(t *testing.T) {
	setup(t)
	var r LedgerReader
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 50 {
				if err := Log(Entry{Tool: "deskpost", Verb: "ready", Result: ResultOK, Detail: fmt.Sprint(w, i)}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	for seen := 0; ; {
		rows, err := r.Load()
		if err != nil || len(rows) < seen {
			t.Fatalf("%d rows after %d: %v", len(rows), seen, err)
		}
		seen = len(rows)
		select {
		case <-done:
			if got := sameAsWholeRead(t, &r, "the last append"); len(got) != 200 {
				t.Fatalf("%d rows, want 200", len(got))
			}
			return
		default:
		}
	}
}

// The budget and the breaker decide on a LedgerReader's rows as they do on the ledger itself, in
// the same words, whatever this process has read before.
func TestLedgerReaderGateIsTheLedgersGate(t *testing.T) {
	now := time.Now()
	verdicts := map[int]int{}
	for seed := int64(0); seed < 150; seed++ {
		dir, rnd := rereadDir(t), rand.New(rand.NewSource(seed))
		live := filepath.Join(dir, "audit.jsonl")
		results := [][]string{{ResultOK}, {ResultOK, ResultRefused}, {ResultRefused, ResultUnwritten, ResultDryRun}}[rnd.Intn(3)]
		var r LedgerReader
		ago := 70 * time.Minute
		for range 4 {
			for range rnd.Intn(12) {
				ago -= time.Duration(rnd.Intn(6)) * time.Minute
				pr := 1 + rnd.Intn(2)
				b, _ := json.Marshal(Entry{TS: now.Add(-max(ago, 0)).UTC().Format(time.RFC3339), Tool: []string{"deskpost", "deskpost", "deskpost.test", "deskwt"}[rnd.Intn(4)],
					Verb: "ready", Repo: "example-org/repo", PR: &pr, Result: results[rnd.Intn(len(results))]})
				appendLedger(t, live, string(b)+"\n")
			}
			if rnd.Intn(40) == 0 {
				appendLedger(t, live, `{"ts":"yesterday","tool":"deskpost"}`+"\n")
			}
			if rnd.Intn(40) == 0 {
				appendLedger(t, live, "{oops\n")
			}
			all, err := LoadEntries()
			var want error
			if err != nil {
				want = err
			} else if mine, perr := pointsFrom(all, "deskpost", "deskpost"); perr != nil {
				want = perr
			} else {
				sortPoints(mine)
				want = runPlan(writeAtPlan("deskpost", "example-org/repo", 1), now, mine)
			}
			got := r.AllowWriteAt("deskpost", "example-org/repo", 1, now)
			if fmt.Sprint(got) != fmt.Sprint(want) || ExitCodeOf(got) != ExitCodeOf(want) {
				t.Fatalf("seed %d: %v, want %v", seed, got, want)
			}
			if onDisk := AllowWriteAt("deskpost", "example-org/repo", 1, now); ExitCodeOf(onDisk) == ExitRateLimited && got == nil {
				t.Fatalf("seed %d: allowed, but AllowWriteAt refuses: %v", seed, onDisk)
			}
			verdicts[ExitCodeOf(got)]++
		}
	}
	for _, code := range []int{ExitOK, ExitRateLimited, ExitUnverifiable} {
		if verdicts[code] < 10 {
			t.Errorf("exit %d came up %d times: %v", code, verdicts[code], verdicts)
		}
	}
}
