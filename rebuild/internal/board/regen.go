package board

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
)

// `regen` renders the generated tables of the stream READMEs again, and tells where a row says other than its records.
func Regen(args []string, stdout, stderr io.Writer) int {
	fs := verbFlags("regen", stderr)
	fs.Usage = func() {}
	readmes, check := fs.Bool("readmes", false, ""), fs.Bool("check-generated", false, "")
	offline := fs.Bool("offline", false, "")
	root, repo, tokenFile := fs.String("root", ".", ""), fs.String("repo", "", ""), fs.String("token-file", "", "")
	say := func(code int, format string, a ...any) int {
		fmt.Fprintf(stderr, format+"\n", a...)
		return code
	}
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		return 2
	case *check && fs.NArg() != 0:
		return say(2, "statusgen regen: --check-generated does not accept positional arguments")
	case *check && (*readmes || *repo != ""):
		return say(2, "statusgen regen: --check-generated is a read-only local check and takes no --readmes or --repo")
	case *check:
		return generatedBoards(*root, stdout, stderr)
	case !*readmes:
		return say(2, "statusgen regen: nothing to do — pass --readmes to regenerate stream README tables")
	}
	at, found := boardAbove(*root)
	if !found {
		return 0
	}
	v := NewView(at, LoadConfig(false), Options{Mode: "regen"})
	defer v.git.close()
	if err := v.load(); err != nil {
		return say(2, "statusgen regen: could-not-check: %v", err)
	}
	code := 0
	for _, s := range v.streams {
		path := s.Dir + "/README.md"
		if changed, err := v.rewriteMilestones(s); err != nil {
			code = say(2, "PROBLEM: %v", err)
		} else if changed {
			fmt.Fprintf(stdout, "regenerated %s milestone region\n", path)
		}
		if s.Board != "generated" {
			say(0, "NOTICE: %s README: ungenerated board (no board: generated) — its Briefs table stays hand-maintained until the stream is wrapped in markers", s.Name)
		} else if changed, err := v.rewriteTable(s); err != nil {
			code = say(2, "PROBLEM: %v", err)
		} else if changed {
			fmt.Fprintf(stdout, "regenerated %s\n", path)
		}
	}
	if !*offline && *repo != "" {
		v.tellDrift(*repo, *tokenFile, stderr)
	}
	return code
}

// generatedBoards checks that every board is a generated one, and writes nothing.
func generatedBoards(root string, stdout, stderr io.Writer) int {
	v := NewView(root, nil, Options{})
	defer v.git.close()
	if err := v.load(); err != nil || len(v.streams) == 0 {
		fmt.Fprintf(stderr, "board scan incomplete: 0 streams, error=%v\n", err)
		return 2
	}
	bad := 0
	for _, s := range v.streams {
		raw, err := v.read(s.Dir + "/README.md")
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if s.Board != "generated" {
			fmt.Fprintf(stderr, "%s: board is not generated\n", s.Name)
			bad++
		} else if _, _, _, ok := between(string(raw), tableBegin, tableEnd); !ok {
			fmt.Fprintf(stderr, "%s: missing generated board markers\n", s.Name)
			bad++
		}
	}
	fmt.Fprintf(stdout, "checked %d stream boards, %d ungenerated or unmarked\n", len(v.streams), bad)
	return min(bad, 1)
}

func (v *View) rewriteMilestones(s *Stream) (changed bool, err error) {
	path := s.Dir + "/README.md"
	raw, err := v.read(path)
	if err != nil {
		return false, err
	}
	before, _, after, present, ok := milestoneRegion(string(raw))
	switch {
	case !present:
		return false, nil
	case !ok:
		return false, fmt.Errorf("%s: malformed milestone region: need exactly one %s then one %s, outside the Briefs region", path, mileBegin, mileEnd)
	case s.plan == nil:
		return false, fmt.Errorf("%s: milestone region present but the stream has not opted in to milestone-v1 through reader-requirements; remove the markers rather than generate fake milestones", path)
	}
	return v.rewriteRegion(path, string(raw), before, s.plan.region(), after)
}

// tellDrift compares the generated tables with what the pull requests on GitHub derive.
func (v *View) tellDrift(repo, tokenFile string, stderr io.Writer) {
	token, err := readToken(tokenFile)
	if err != nil {
		fmt.Fprintf(stderr, "NOTICE: drift comparator skipped — could-not-check token: %v\n", err)
		return
	}
	c := v.newClassifier(newRest(token), repo, token, stderr)
	in := &lifecycleInput{briefs: v.foldBriefs()}
	if pulls, err := c.forge.pulls(repo); err != nil {
		in.reason = err.Error()
	} else {
		in.lookedAt, in.pulls = true, namingPulls(pulls)
	}
	v.lifecycle(in, c, token, true)
	cells := map[string][]lifecycleCell{}
	for _, c := range in.derive() {
		if stream, _, ok := briefKey(c.ID); ok {
			cells[stream] = append(cells[stream], c)
		}
	}
	for _, s := range v.streams {
		if s.Board != "generated" {
			continue
		}
		said := map[string]string{}
		for _, b := range s.Briefs {
			said[s.Name+"/"+b.Num] = lower(b.Status)
		}
		for _, c := range cells[s.Name] {
			was, gone := said[canonicalKey(c.ID)], isWithdrawn(said[canonicalKey(c.ID)])
			if was == "" || was == c.Cell || c.MergedPR == "" && (c.Cell == cellUnknown || gone && c.Cell == cellTodo) || c.Cell == cellUnknown && !gone {
				continue
			}
			fmt.Fprintf(stderr, "NOTICE: %s README: board cell for %s asserts %q but the witnesses derive %q (%s) — reconcile the row\n",
				s.Name, c.ID, was, c.Cell, cmp.Or(c.Witness, c.Reason))
		}
	}
}
