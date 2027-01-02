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
	repo  string
	sha   string
	state string                        // the path of the file
	on    func(event string)            // called before each run of statusgen, "generate" or "preflight N", and before "look N" at the checkout
	exit  func(event string) readerExit // how a preflight ends whatever the files say; 0: as they say
	looks int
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
	g := &gateRun{repo: repo, state: filepath.Join(fixture.Dir, "state")}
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
		raw, err := os.ReadFile(g.state)
		if err != nil {
			return nil, nil, err
		}
		if event != "generate" {
			if g.exit != nil && g.exit(event) != 0 {
				return nil, []byte("held"), g.exit(event)
			}
			if strings.Contains(string(raw), event+" refused") {
				return nil, []byte("the brief is in progress"), readerExit(1)
			}
			return nil, nil, nil
		}
		out := []card{}
		for i, c := range cards {
			if strings.Contains(string(raw), fmt.Sprintf("card %d changed", i+1)) {
				c.Body += " More evidence."
			}
			if !strings.Contains(string(raw), fmt.Sprintf("card %d gone", i+1)) {
				out = append(out, c)
			}
		}
		b, err := json.Marshal(out)
		return b, nil, err
	}
	return g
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

// Every card was delivered and acknowledged, and none of them changed. A file that is edited in the
// checkout during the next run must not withdraw one: a card whose answer rests on the edited files
// could not be checked, and one that is judged once the file is back is as it was.
// regression: #10501
func TestChangesWithdrawsNothingOverALocalEdit(t *testing.T) {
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
		// What was generated from the edited files is not used once they are back.
		"edited for the generator only where the first card could not be judged": {
			text: "card 2 gone", at: "generate", until: "preflight 2", first: 2, card1: held, card2: held},
		"edited for the generator and back before the next card": {
			text: "card 2 gone", at: "generate", until: "look 3", card1: held, card2: same},
	} {
		for _, alone := range []bool{false, true} {
			if alone && !c.alone {
				continue
			}
			t.Run(fmt.Sprintf("%s alone=%v", name, alone), func(t *testing.T) {
				g := newGateRun(t, 2)
				if alone {
					judgedAlone(t)
				}
				first, id := receipt(t, g.repo)
				if len(first.Events) != 2 || len(first.CouldNotCheck) != 0 {
					t.Fatalf("the first run: %+v", first)
				}
				if _, out, code := changes(t, g.repo, "--ack", id); code != deskkit.ExitOK {
					t.Fatal(code, out)
				}
				edited := false
				g.looks = 0
				g.on = func(event string) {
					switch {
					case event == c.at && !edited:
						edited = true
						g.write(t, unedited+c.text+"\n")
					case event == c.until:
						g.write(t, unedited)
					}
				}
				g.exit = func(event string) readerExit {
					if event == "preflight 1" {
						return c.first
					}
					return 0
				}
				got, _, _ := changes(t, g.repo)
				if !edited {
					t.Fatal("the file was never edited, the case tests nothing")
				}
				if len(got.Events) != 0 {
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
				// With the file back, the next run finds both cards as they were delivered.
				g.on, g.exit = nil, nil
				g.write(t, unedited)
				if got, _, _ := changes(t, g.repo); len(got.Events) != 0 || len(got.CouldNotCheck) != 0 {
					t.Errorf("the run after: %+v", got)
				}
			})
		}
	}
}

// An unmodified checkout still withdraws, and the first look stays one for all the cards of a
// checkout: each answer that is given on its files costs one more, a card that could not be judged none.
// regression: #10501
func TestChangesLooksOncePerAnswer(t *testing.T) {
	const n = 6
	for name, c := range map[string]struct {
		exit      readerExit
		withdrawn int
		held      int
		looks     int // at a checkout that all cards share
		alone     int // where each card is judged alone
	}{
		"ready":                        {looks: 1 + n, alone: 1 + n},
		"the preflight refuses":        {exit: 1, withdrawn: n, looks: 1 + n, alone: 1 + n},
		"the preflight could not tell": {exit: 2, held: n, looks: 1 + 1, alone: 1},
	} {
		for _, alone := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s alone=%v", name, alone), func(t *testing.T) {
				g := newGateRun(t, n)
				want := c.looks
				if alone {
					judgedAlone(t)
					want = c.alone
				}
				first, id := receipt(t, g.repo)
				if _, out, code := changes(t, g.repo, "--ack", id); len(first.Events) != n || code != deskkit.ExitOK {
					t.Fatal(code, out, first)
				}
				g.exit = func(string) readerExit { return c.exit }
				g.looks = 0
				got, _, _ := changes(t, g.repo)
				withdrawn := 0
				for _, e := range got.Events {
					if e.Kind == "withdrawn" {
						withdrawn++
					}
				}
				if withdrawn != c.withdrawn || len(got.Events) != withdrawn || len(got.CouldNotCheck) != c.held {
					t.Errorf("%d withdrawn, %+v", withdrawn, got)
				}
				if g.looks != want {
					t.Errorf("%d cards cost %d looks at the checkout, want %d", n, g.looks, want)
				}
			})
		}
	}
}
