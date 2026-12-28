package convert

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Answer is what a reader found when a question about a brief was asked before the conversion.
type Answer struct {
	Repo     string  `json:"repo"` // the name of the repository the brief is in
	Brief    fact.ID `json:"brief"`
	ID       string  `json:"id"`
	Question string  `json:"question"`
	Answer   string  `json:"answer"`
}

// ReadAnswers reads a JSON list of Answer.
func ReadAnswers(file string) (out []Answer, err error) {
	_, err = readJSON(file, &out, true)
	return out, err
}

// answers puts each answer on the record of its brief. One about another repository may be private
// there, so of those only the number is told.
func answers(t *tree.Tree, list []Answer, rep *Report) error {
	if len(list) > 0 && (t.Assumed || t.Repo == "") {
		return errors.New("nothing in this checkout names its repository, so it is not known which answers are about it: add the remote origin")
	}
	for _, a := range list {
		if !strings.EqualFold(a.Repo, path.Base(t.Repo)) {
			rep.Elsewhere++
			continue
		}
		b := t.ByID[a.Brief]
		if b == nil || b.Path == "" || b.Stream == nil || b.Stream.Native || strings.TrimSpace(a.Answer) == "" {
			rep.Left = append(rep.Left, fmt.Sprintf("%s answer to %s: there is no such brief to convert, or no answer", a.Brief, a.ID))
			rep.list(kindAnswers, string(a.Brief)+" "+a.ID, notApplied, nil)
			continue
		}
		e := note(b, "Question "+a.ID+": "+a.Question+"\nAnswer: "+a.Answer)
		e.At = latest(t, b)
		b.Events = append(b.Events, e)
		rep.list(kindAnswers, string(a.Brief)+" "+a.ID, "", hasAnswer(a.Brief, e.Note))
		rep.Answers++
	}
	return nil
}
