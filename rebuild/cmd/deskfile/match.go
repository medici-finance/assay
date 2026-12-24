package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	threshold  = 0.5
	classBoost = 0.15
	maxQueries = 8

	stopWords = " the a an and or but of to in on for with is are be this that it as at by from not no if so do does "
)

func isWord(r rune) bool { return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' }

// words are the distinct words of a title that say anything.
func words(title string) (out []string) {
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !isWord(r) }) {
		if len(w) >= 2 && !strings.Contains(stopWords, " "+w+" ") && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// score is the share of words two titles have in common. A class issue gets a little more.
func score(query []string, title string, class bool) float64 {
	have, common := words(title), 0
	for _, w := range query {
		if slices.Contains(have, w) {
			common++
		}
	}
	if common == 0 {
		return 0
	}
	s := float64(common) / float64(len(query)+len(have)-common)
	if class {
		s = min(s+classBoost, 1)
	}
	return s
}

type candidate struct {
	number int
	title  string
	score  float64
	class  bool
}

func (c candidate) mark() string {
	if c.class {
		return fmt.Sprintf("score %.2f, class issue", c.score)
	}
	return fmt.Sprintf("score %.2f", c.score)
}

// queries are the whole title, then pairs of neighbouring words: a search wants every word of its query.
func queries(words []string) []string {
	out := []string{strings.Join(words, " ")}
	if len(words) < 3 {
		return out
	}
	add := func(i int) {
		if q := words[i] + " " + words[i+1]; len(out) < maxQueries && !slices.Contains(out, q) {
			out = append(out, q)
		}
	}
	for i := 0; i+1 < len(words); i += 2 {
		add(i)
	}
	if len(words)%2 == 1 {
		add(len(words) - 2)
	}
	for i := 1; i+1 < len(words); i += 2 {
		add(i)
	}
	return out
}

// similar scores the open issues that a title may repeat, the closest first. A failed search is told as failed.
func similar(at target, title, failed string) ([]candidate, error) {
	query := words(title)
	if len(query) == 0 {
		return nil, kit.Refused("refused: --title normalises to no scorable tokens (only stopwords, single characters " +
			"or punctuation), so the dedupe matcher cannot compare it against anything and would " +
			"pass it unconditionally. Give the issue a title with at least one substantive word.")
	}
	var out []candidate
	for _, q := range queries(query) {
		hits, err := at.forge.SearchIssues(at.repo, forge.SearchIssuesInput{Query: q, OpenOnly: true})
		if err != nil {
			return nil, kit.Unverifiable(failed, err)
		}
		for _, h := range hits {
			if slices.ContainsFunc(out, func(c candidate) bool { return c.number == h.Number }) {
				continue
			}
			c := candidate{number: h.Number, title: kit.StripControl(h.Title), class: slices.Contains(h.Labels, "class")}
			c.score = score(query, c.title, c.class)
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.number, b.number))
	})
	return out, nil
}

// above are the leading candidates that count as duplicates.
func above(cands []candidate) []candidate {
	n := slices.IndexFunc(cands, func(c candidate) bool { return c.score < threshold })
	if n < 0 {
		n = len(cands)
	}
	return cands[:n]
}

func check(a *act, args []string) error {
	a.row.Verb, a.readOnly = "check", true
	fs := a.flags()
	repo, title := fs.String("R", "", ""), fs.String("title", "", "")
	if err := parse(fs, args, nil); err != nil {
		return err
	}
	switch {
	case blank(*repo):
		return kit.Refused("refused: -R <repo> is required")
	case blank(*title):
		return kit.Refused("refused: --title is required")
	case !kit.IsAllowedRepo(*repo):
		return notAllowed(*repo)
	}
	a.row.Repo, a.row.Title = *repo, *title
	at, err := a.open(*repo)
	if err != nil {
		return err
	}
	cands, err := similar(at, *title, "dedupe search failed — cannot confirm absence of duplicates")
	if err != nil {
		return err
	}
	if dup := above(cands); len(dup) > 0 {
		top := dup[0]
		what := fmt.Sprintf("likely duplicate of #%d %q (%s)", top.number, top.title, top.mark())
		fmt.Printf("%s\nattach with:\n  deskfile attach -R %s --to %d --body-file <f>\n", what, *repo, top.number)
		return kit.Refused("refused: " + what)
	}
	best := 0.0
	if len(cands) > 0 {
		best = cands[0].score
	}
	fmt.Printf("no duplicates above threshold %.2f (scored %d candidate(s), max score %.2f)\n", threshold, len(cands), best)
	return nil
}
