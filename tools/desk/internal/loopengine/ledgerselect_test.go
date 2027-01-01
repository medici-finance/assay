package loopengine

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The probe and the journal replay ask the ledger only for the rows they can use. Both must answer
// as they would from every row of it.
func TestLedgerQuestionsAnswerAsFromTheWholeLedger(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	everything := func() ([]AuditEntry, error) {
		return loadHouseAuditEntries(func(*deskkit.LedgerLine) bool { return true })
	}
	found, refused := 0, 0
	for seed := int64(0); seed < 200; seed++ {
		g := rand.New(rand.NewSource(seed))
		pick := func(of ...string) string { return of[g.Intn(len(of))] }
		var b strings.Builder
		for range g.Intn(30) {
			pr, head := g.Intn(3), pick("aaaa", "bbbb", "")
			e := deskkit.Entry{
				TS:   now.Add(-time.Duration(g.Intn(120)) * time.Minute).UTC().Format(time.RFC3339),
				Tool: pick("loopengine", "deskpost"), Verb: pick(journalReclaim, journalRelease), Result: deskkit.ResultOK,
				Repo: pick("example-org/repo", "example-org/other"), SessionTag: pick("one", "two", "caf\u00e9"), PR: &pr, HeadSHA: &head,
				Detail: fmt.Sprintf(`{"loop":%q,"item":"x/%02d"}`, pick("mine", "theirs"), g.Intn(4)),
			}
			if g.Intn(30) == 0 {
				e.TS = "yesterday"
			}
			line, _ := json.Marshal(e)
			b.Write(append(line, '\n'))
			if g.Intn(200) == 0 {
				b.WriteString("{damaged\n")
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "audit.jsonl"), []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		for range 6 {
			it := Item{ID: "x/01", Payload: map[string]string{
				PayloadSessionTag: pick("", "one", " two ", "caf\u00e9"), PayloadRepo: pick("", "example-org/repo"),
				PayloadPR: pick("", "1", "2"), PayloadHeadSHA: pick("", "aaaa"),
			}}
			since := now.Add(-time.Duration(g.Intn(120)) * time.Minute).Truncate(time.Second)
			got, gotErr := houseAuditProbe(it, since)
			want, wantErr := NewAuditProbe(everything)(it, since)
			if got != want || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
				t.Fatalf("seed %d, %v since %s: %+v (%v), from the whole ledger %+v (%v)", seed, it.Payload, since, got, gotErr, want, wantErr)
			}
			if got.What != "" {
				found++
			}
			if gotErr != nil {
				refused++
			}
		}
		all, _ := deskkit.LoadEntries()
		mine, _ := deskkit.SelectEntries(journalLines)
		if got, want := fmt.Sprint(latestByItem(mine, "mine"), reclaimCounts(mine, "mine")), fmt.Sprint(latestByItem(all, "mine"), reclaimCounts(all, "mine")); got != want {
			t.Fatalf("seed %d: the journal reads %s, from the whole ledger %s", seed, got, want)
		}
	}
	if found < 50 || refused < 10 {
		t.Errorf("%d answers and %d refusals: the test needs plenty of both", found, refused)
	}
}
