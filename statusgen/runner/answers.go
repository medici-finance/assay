package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/medici-finance/assay/statusgen/fact"
)

// said is what a model answers to one check. Who it is comes from the run and never from here.
type said struct {
	ID     string `json:"id"`
	Digest string `json:"digest"` // fact.Check.Asked, of the question that was read
	Result string `json:"result"`
	At     *struct {
		Path  string `json:"path"`
		Lines string `json:"lines"`
	} `json:"at"`
	Reason string `json:"reason"`
}

var (
	lineRange = regexp.MustCompile(`^([1-9][0-9]{0,6})(?:-([1-9][0-9]{0,6}))?$`)
	sayable   = map[string]fact.Result{"pass": fact.Pass, "fail": fact.Fail, "unknown": fact.Unknown}
)

const longest = 500 // bytes of a reason

// Answers reads the file in which a model answers the checks of its class, by check. One entry that
// cannot stand refuses the file: whoever wrote it did not look at what is there.
func (r Runner) Answers(ctx context.Context, commit string, checks []fact.Check, file []byte) (map[string]fact.CheckResult, error) {
	var in struct {
		V       int    `json:"v"`
		Answers []said `json:"answers"`
	}
	if err := fact.Strict(file, &in); err != nil {
		return nil, err
	}
	if in.V != 1 || len(in.Answers) == 0 {
		return nil, errors.New(`it is not {"v": 1, "answers": [...]} with an answer in it`)
	}
	at, err := openSource(ctx, r.Repo, commit)
	if err != nil {
		return nil, err
	}
	out := map[string]fact.CheckResult{}
	for _, a := range in.Answers {
		i := slices.IndexFunc(checks, func(c fact.Check) bool { return c.ID == a.ID })
		_, twice := out[a.ID]
		switch {
		case i < 0:
			err = errors.New("this run has no such check")
		case twice:
			err = errors.New("it is answered twice")
		case checks[i].Class != "model":
			err = fmt.Errorf("it is a %s check, and a model answers only checks of class model", checks[i].Class)
		case a.Digest != checks[i].Asked():
			err = fmt.Errorf("the answer is to another question; the digest of this one is %s", checks[i].Asked())
		default:
			out[a.ID], err = r.said(ctx, at, checks[i], a)
		}
		if err != nil {
			return nil, fmt.Errorf("the answer to check %.40q: %w", a.ID, err)
		}
	}
	return out, nil
}

func (r Runner) said(ctx context.Context, at source, c fact.Check, a said) (fact.CheckResult, error) {
	res := fact.CheckResult{ID: c.ID, Hash: c.Hash(), Answer: &fact.Answer{Asked: a.Digest, Reason: strings.TrimSpace(a.Reason)}}
	result, ok := sayable[a.Result]
	switch reason := res.Answer.Reason; {
	case !ok:
		return res, fmt.Errorf("%.40q is not pass, fail or unknown", a.Result)
	case reason == "" || len(reason) > longest || !utf8.ValidString(reason) || strings.ContainsFunc(reason, unicode.IsControl):
		return res, fmt.Errorf("it needs a reason on one line of at most %d bytes", longest)
	}
	if r.sealed(c) {
		res.Answer.Reason = "it reads a repository that this record may not name; whoever answered has the reason"
	}
	if a.At == nil {
		if res.Result = fact.Unknown; result != fact.Unknown {
			res.Blocker = &fact.Blocker{Kind: BlockEnvironment, Ref: "the answer names no place in the code; answer it again with one"}
		}
		return res, nil
	}
	res.Result, res.Answer.Path, res.Answer.Lines = result, a.At.Path, a.At.Lines
	return res, at.holds(ctx, a.At.Path, a.At.Lines)
}

// settled puts what a model said on top of what the command of the check did. No word makes up for a
// command that failed or never ran.
func settled(ran, said fact.CheckResult) fact.CheckResult {
	did := ran.Result == fact.Held && ran.Exit != nil
	if ran.Answer = said.Answer; did || said.Result == fact.Fail {
		ran.Result, ran.Blocker = said.Result, said.Blocker
	}
	return ran
}

// holds: the lines are there, in a file of the commit itself and not behind a link.
func (s source) holds(ctx context.Context, file, lines string) error {
	modes, err := s.modes(ctx)
	if err != nil {
		return err
	}
	if !plainFile(modes[file]) {
		return fmt.Errorf("%.80q is no file of commit %.9s", file, s.commit)
	}
	m := lineRange.FindStringSubmatch(lines)
	if m == nil {
		return fmt.Errorf("%.40q is not a line or a range like 12-20", lines)
	}
	first, _ := strconv.Atoi(m[1])
	last := first
	if m[2] != "" {
		last, _ = strconv.Atoi(m[2])
	}
	text, err := gitBytes(ctx, s.repo, "cat-file", "blob", s.commit+":"+file)
	if err != nil {
		return err
	}
	have := bytes.Count(text, []byte("\n"))
	if len(text) > 0 && text[len(text)-1] != '\n' {
		have++
	}
	if first > last || last > have {
		return fmt.Errorf("%s has %d lines, and lines %s are not among them", file, have, lines)
	}
	return nil
}
