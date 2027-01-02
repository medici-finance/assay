package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// gateRun is a repository with sign-off cards, and a statusgen that reads the files of its checkout:
// what the file "state" says of a brief is what the generator and the close preflight say of it.
type gateRun struct {
	repo   string
	sha    string
	state  string                                 // the path of the file
	landed string                                 // what statusgen finds besides, in a checkout that nobody edited
	on     func(event string)                     // called before each run of statusgen, "generate" or "preflight N", and before "look N" at the checkout
	exit   func(event string, run int) readerExit // how a run ends whatever the files say; 0: as they say
	looks  int
	runs   map[string]int // of statusgen, by event
}

const unedited = "all cards are as they landed\n"

func (g *gateRun) write(t *testing.T, text string) {
	t.Helper()
	if err := os.WriteFile(g.state, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newGateRun(t *testing.T, n int) *gateRun {
	h, r, repo := small(t)
	r.issues = map[int]*hubIssue{}
	fixture := gittest.NewFixture(t)
	if err := os.MkdirAll(filepath.Join(fixture.Dir, ".github/workflows"), 0o700); err != nil {
		t.Fatal(err)
	}
	fixture.CommitFile(t, ".github/workflows/verify-gate-close.yml", "name: verify-gate-close\n", "install close workflow")
	g := &gateRun{repo: repo, runs: map[string]int{}, state: filepath.Join(fixture.Dir, "state")}
	g.sha = fixture.CommitFile(t, "state", unedited, "briefs")
	if _, err := fixture.Git("remote", "add", "origin", "https://github.com/"+repo+".git"); err != nil {
		t.Fatal(err)
	}
	if deskkit.RepoSlugForDir(fixture.Dir) != repo {
		t.Skip("git rewrites the remote of the fixture here")
	}
	t.Setenv(deskkit.RootsEnv, repo+"="+fixture.Dir)
	r.head = g.sha
	type card struct {
		Body string           `json:"body"`
		Card acceptancePacket `json:"card"`
	}
	var cards []card
	for i := 1; i <= n; i++ {
		p := acceptancePacket{Repository: repo, Purpose: "verification-acceptance", Local: fmt.Sprint("example/", i), Source: g.sha, Run: "deadbeef", SourceURL: "https://example.test/proof"}
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		body := "<!-- verify-gate: " + p.Local + " -->\n\n<!-- assay-card: " + string(raw) + " -->\n\nPacket."
		cards = append(cards, card{body, p})
		h.add(repo, hubIssue{number: i, by: hubActions, labels: []string{"verify-gate"}, body: body})
	}
	runner, look, dirty := runReaderFn, lookPathFn, readDirty
	t.Cleanup(func() { runReaderFn, lookPathFn, readDirty = runner, look, dirty })
	lookPathFn = func(string) (string, error) { return "/fixture/statusgen", nil }
	readDirty = func(r *gitcore.Repo) (string, error) {
		g.looks++
		if g.on != nil {
			g.on(fmt.Sprint("look ", g.looks))
		}
		return dirty(r)
	}
	runReaderFn = func(_ string, args []string) ([]byte, []byte, error) {
		event := "generate"
		if args[0] == "verify-gate-close" {
			_, num, _ := strings.Cut(args[slices.Index(args, "--ref")+1], "/")
			event = "preflight " + num
		}
		if g.on != nil {
			g.on(event)
		}
		g.runs[event]++
		if g.exit != nil && g.exit(event, g.runs[event]) != 0 {
			return nil, []byte("held"), g.exit(event, g.runs[event])
		}
		file, err := os.ReadFile(g.state)
		if err != nil {
			return nil, nil, err
		}
		raw := string(file) + g.landed
		if event != "generate" {
			if strings.Contains(raw, event+" refused") {
				return nil, []byte("the brief is in progress"), readerExit(1)
			}
			return nil, nil, nil
		}
		out := []card{}
		for i, c := range cards {
			if strings.Contains(raw, fmt.Sprintf("card %d changed", i+1)) {
				c.Body += " More evidence."
			}
			if !strings.Contains(raw, fmt.Sprintf("card %d gone", i+1)) {
				out = append(out, c)
			}
		}
		b, err := json.Marshal(out)
		return b, nil, err
	}
	return g
}

// deliver offers every card, and acknowledges the offer.
func (g *gateRun) deliver(t *testing.T, acked bool) {
	t.Helper()
	first, id := receipt(t, g.repo)
	if len(first.Events) == 0 || len(first.CouldNotCheck) != 0 {
		t.Fatalf("the first poll: %+v", first)
	}
	if acked {
		if _, out, code := changes(t, g.repo, "--ack", id); code != deskkit.ExitOK {
			t.Fatal(code, out)
		}
	}
	g.looks = 0
}

// judgedAlone has each issue judged by its own reads: the forge has no shared one.
func judgedAlone(t *testing.T) {
	get := forgeFor
	t.Cleanup(func() { forgeFor = get })
	forgeFor = func(repo string, o ...deskkit.RequestObserver) (deskkit.Forge, deskkit.ForgeRepo, error) {
		f, fr, err := get(repo, o...)
		return struct{ deskkit.Forge }{f}, fr, err
	}
}

// Every card was offered, and none of them changed. A file is edited in the checkout during the next
// poll. Where a look at the checkout finds the edit, or the second reading does not agree with one
// that was made of the edited file, the card could not be checked and keeps its delivery; a card that
// was judged by the files as they landed is as it was.
// regression: #10501
func TestChangesHoldsACardOverALocalEdit(t *testing.T) {
	const held, same = "could not check", "as it was"
	for name, c := range map[string]struct {
		text, at     string // what the file says from this run of statusgen on
		until        string // and the run or look before which it is as it was again
		first        readerExit
		alone        bool // also where each card is judged alone
		card1, card2 string
	}{
		"the preflight refuses the next card": {
			text: "preflight 2 refused", at: "preflight 2", alone: true, card1: same, card2: held},
		"edited while the first card is judged": {
			text: "preflight 2 refused", at: "preflight 1", alone: true, card1: held, card2: held},
		"the preflight refuses the card itself": {
			text: "preflight 1 refused", at: "preflight 1", alone: true, card1: held, card2: held},
		"the generator leaves the card out": {
			text: "card 1 gone", at: "generate", alone: true, card1: held, card2: held},
		"the generator writes another card": {
			text: "card 1 changed", at: "generate", alone: true, card1: held, card2: held},
		"the generator leaves the next card out": {
			text: "card 2 gone", at: "generate", card1: held, card2: held},
		"the generator writes the next card otherwise": {
			text: "card 2 changed", at: "generate", card1: held, card2: held},
		// Generator output is dropped when the look after it finds the edit.
		"edited for the generator only where the first card could not be judged": {
			text: "card 2 gone", at: "generate", until: "preflight 2", first: 2, card1: held, card2: held},
		"edited for the generator and back before the next card": {
			text: "card 2 gone", at: "generate", until: "look 3", card1: held, card2: same},
		// The file is back before any look, so that only the second reading can tell.
		"no look finds the edit: the next card is left out": {
			text: "card 2 gone", at: "generate", until: "preflight 1", card1: same, card2: held},
		"no look finds the edit: the next card is written otherwise": {
			text: "card 2 changed", at: "generate", until: "preflight 1", card1: same, card2: held},
		"no look finds the edit: the card itself is left out": {
			text: "card 1 gone", at: "generate", until: "look 2", alone: true, card1: held, card2: same},
		"no look finds the edit: the card itself is written otherwise": {
			text: "card 1 changed", at: "generate", until: "look 2", alone: true, card1: held, card2: same},
		"no look finds the edit: the preflight refuses the card itself": {
			text: "preflight 1 refused", at: "preflight 1", until: "look 2", alone: true, card1: held, card2: same},
		"no look finds the edit: the preflight refuses the next card": {
			text: "preflight 2 refused", at: "preflight 2", until: "look 3", alone: true, card1: same, card2: held},
	} {
		for _, alone := range []bool{false, true} {
			if alone && !c.alone {
				continue
			}
			for _, acked := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s alone=%v acked=%v", name, alone, acked), func(t *testing.T) {
					g := newGateRun(t, 2)
					if alone {
						judgedAlone(t)
					}
					g.deliver(t, acked)
					edited := false
					g.on = func(event string) {
						switch {
						case event == c.at && !edited:
							edited = true
							g.write(t, unedited+c.text+"\n")
						case event == c.until:
							g.write(t, unedited)
						}
					}
					g.exit = func(event string, _ int) readerExit {
						if event == "preflight 1" {
							return c.first
						}
						return 0
					}
					got, _, _ := changes(t, g.repo)
					if !edited {
						t.Fatal("the file was never edited, the case tests nothing")
					}
					if slices.ContainsFunc(got.Events, func(e changeEvent) bool { return e.Kind != "ready" || acked }) {
						t.Errorf("an edit in the checkout led to %+v", got.Events)
					}
					for i, want := range []string{c.card1, c.card2} {
						is := same
						if slices.ContainsFunc(got.CouldNotCheck, func(u uncheckedItem) bool { return u.ID == fmt.Sprintf("%s#%d", g.repo, i+1) }) {
							is = held
						}
						if is != want {
							t.Errorf("card %d: %s, want %s; %+v", i+1, is, want, got)
						}
					}
					// With the file back, the next poll finds both cards as they were offered.
					g.on, g.exit = nil, nil
					g.write(t, unedited)
					if got, _, _ := changes(t, g.repo); len(got.CouldNotCheck) != 0 || slices.ContainsFunc(got.Events, func(e changeEvent) bool { return e.Kind != "ready" || acked }) {
						t.Errorf("the poll after: %+v", got)
					}
				})
			}
		}
	}
}

// A request is taken back when the second reading, and the look after it, agree with the first. What
// that costs is counted: one more run of the generator and one more look for a checkout, one more
// preflight for each card that the preflight refused, and nothing where nobody was shown the card.
// regression: #10501
func TestChangesTakesBackOnTwoReadings(t *testing.T) {
	const n = 6
	all := func(format string) (text string) {
		for i := 1; i <= n; i++ {
			text += fmt.Sprintf(format, i) + "\n"
		}
		return text
	}
	type cost struct{ generator, preflights, looks int }
	for name, c := range map[string]struct {
		landed    string // what the checkout says from now on, with nothing edited
		exit      func(event string, run int) readerExit
		edit      string // what a file is edited to say once the looks at the cards are over
		unseen    bool   // nobody was shown a card
		withdrawn int
		held      int
		cost      cost // all cards share the reads
		alone     cost // each card is judged alone
	}{
		"nothing to take back":     {cost: cost{1, n, 1 + n}, alone: cost{n, n, 1 + n}},
		"one left out":             {landed: "card 2 gone", withdrawn: 1, cost: cost{2, n - 1, 1 + n + 1}, alone: cost{n + 1, n - 1, 1 + n + 1}},
		"all left out":             {landed: all("card %d gone"), withdrawn: n, cost: cost{2, 0, 1 + n + 1}, alone: cost{n + 1, 0, 1 + n + 1}},
		"all stale":                {landed: all("card %d changed"), withdrawn: n, cost: cost{2, 0, 1 + n + 1}, alone: cost{n + 1, 0, 1 + n + 1}},
		"one refused":              {landed: "preflight 2 refused", withdrawn: 1, cost: cost{1, n + 1, 1 + n + 1}, alone: cost{n, n + 1, 1 + n + 1}},
		"all refused":              {landed: all("preflight %d refused"), withdrawn: n, cost: cost{1, 2 * n, 1 + n + 1}, alone: cost{n, 2 * n, 1 + n + 1}},
		"all refused, nobody saw":  {landed: all("preflight %d refused"), unseen: true, cost: cost{1, n, 1 + n}, alone: cost{n, n, 1 + n}},
		"all left out, nobody saw": {landed: all("card %d gone"), unseen: true, cost: cost{1, 0, 1 + n}, alone: cost{n, 0, 1 + n}},
		"no preflight could tell":  {exit: func(e string, _ int) readerExit { return map[bool]readerExit{true: 2}[e != "generate"] }, held: n, cost: cost{1, n, 1 + 1}, alone: cost{n, n, 1}},
		"the second could not tell": {landed: "preflight 2 refused", exit: func(e string, run int) readerExit {
			return map[bool]readerExit{true: 2}[e == "preflight 2" && run == 2]
		}, held: 1, cost: cost{1, n + 1, 1 + n}, alone: cost{n, n + 1, 1 + n}},
		"the generator fails the second time": {landed: "card 2 gone", exit: func(e string, run int) readerExit { return map[bool]readerExit{true: 1}[e == "generate" && run == 2] },
			held: 1, cost: cost{2, n - 1, 1 + n}},
		"an edit during the second reading": {landed: "card 2 gone\npreflight 3 refused", edit: "anything", held: 2, cost: cost{2, n, 1 + n + 1}, alone: cost{n + 1, n, 1 + n + 1}},
	} {
		for _, alone := range []bool{false, true} {
			want := c.cost
			if alone {
				want = c.alone
			}
			if want == (cost{}) {
				continue
			}
			t.Run(fmt.Sprintf("%s alone=%v", strings.ReplaceAll(name, ",", ""), alone), func(t *testing.T) {
				g := newGateRun(t, n)
				if alone {
					judgedAlone(t)
				}
				if !c.unseen {
					g.deliver(t, true)
				}
				g.landed, g.exit = c.landed, c.exit
				g.looks, g.runs = 0, map[string]int{}
				g.on = func(event string) {
					if c.edit != "" && event != fmt.Sprint("look ", g.looks) && g.looks == 1+n {
						g.write(t, unedited+c.edit+"\n")
					}
				}
				got, _, _ := changes(t, g.repo)
				withdrawn := 0
				for _, e := range got.Events {
					if e.Kind == "withdrawn" {
						withdrawn++
					}
				}
				if withdrawn != c.withdrawn || len(got.Events) != withdrawn || len(got.CouldNotCheck) != c.held {
					t.Errorf("%d withdrawn, %d held, want %d and %d: %+v", withdrawn, len(got.CouldNotCheck), c.withdrawn, c.held, got)
				}
				is := cost{generator: g.runs["generate"], looks: g.looks}
				for event, runs := range g.runs {
					if event != "generate" {
						is.preflights += runs
					}
				}
				if is != want {
					t.Errorf("%d cards cost %+v, want %+v", n, is, want)
				}
			})
		}
	}
}
