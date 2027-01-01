package rules

import (
	"regexp"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var (
	landsElsewhere = regexp.MustCompile(`(?i)deliverable lands in`)
	movedOut       = regexp.MustCompile(`(?i)\bde-?housed\b`)
	madeIn         = regexp.MustCompile(`(?i)(source change )?(?:for this brief )?must be made in ([^\n]*)`)
	repoName       = regexp.MustCompile(`[\w.-]+/[\w-]+`)
	mustWait       = regexp.MustCompile(`(?i)status:[^\n]*deferred|do not dispatch ahead of|do not dispatch until`)
)

// ownWords: a brief can say in its text what no field of it says, and then the board offers it. These
// are guesses at what prose means, so they are a notice and hold nothing; homed-in is the declaration.
// "Not de-housed" is read as "de-housed", and a phrase that runs over two lines is not seen.
func ownWords(t *tree.Tree, report emit) {
	eachBrief(open, func(t *tree.Tree, b *tree.Brief, out say) { wordsOf(t, b, out, report) })(t, report)
}

func wordsOf(t *tree.Tree, b *tree.Brief, out say, report emit) {
	if b.State.Status != fact.Todo || b.Path == "" {
		return
	}
	raw, err := t.Read(b.Path)
	if err != nil {
		report(tree.Finding{Brief: b.ID, Path: b.Path, Key: "text", Unknown: true, About: briefs(b),
			Msg: "its text could not be read, so whether it says that its work belongs elsewhere or must wait is not known: " + err.Error() + "."})
		return
	}
	text := string(raw)
	if b.Legacy != nil { // a row typed by hand may be the only place that says it
		text += "\n" + b.Legacy.Cell
	}
	if b.HomedIn == "" {
		if said := elsewhere(t.Repo, text); said != "" {
			out("homed-in", "it says %q, so its work seems to belong to another repository, and the board still offers it here: name that repository in homed-in, or correct the text.", cut(said))
			return
		}
	}
	if said := mustWait.FindString(text); said != "" {
		out("depends", "it says %q, and the board still offers it: name what it waits for in depends or holds, or correct the text.", cut(said))
	}
}

// cut keeps a quote short: the words found may run to the end of a very long line.
func cut(said string) string {
	const limit = 200
	if r := []rune(said); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return said
}

// elsewhere is the words that send the work out of this repository, or "".
func elsewhere(here, text string) string {
	for _, m := range madeIn.FindAllStringSubmatch(text, -1) {
		if source, place := m[1] != "", m[2]; notHere(here, place) || source && !names(here, place) {
			return strings.TrimSpace(m[0])
		}
	}
	if said := landsElsewhere.FindString(text); said != "" {
		return said
	}
	return movedOut.FindString(text)
}

func names(here, place string) bool {
	return here != "" && strings.Contains(strings.ToLower(place), strings.ToLower(here))
}

// notHere: the place names a repository of the same owner that is not this one. Any other word with a
// slash in it may be a path.
func notHere(here, place string) bool {
	owner, _, ok := strings.Cut(here, "/")
	for _, r := range repoName.FindAllString(place, -1) {
		if o, _, _ := strings.Cut(r, "/"); ok && strings.EqualFold(o, owner) && !strings.EqualFold(r, here) {
			return true
		}
	}
	return false
}
