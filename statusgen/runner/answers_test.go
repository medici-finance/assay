package runner

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

func TestAnswers(t *testing.T) {
	rp := newRepo(t)
	rp.link("doc.md", "link.md")
	rp.link("/etc", "etc")
	head := rp.commit(map[string]string{"doc.md": "one\ntwo\nthree", "dir/f": "x\n", "empty": ""})
	rp.commit(map[string]string{"later.md": "one\n"})
	ask := fact.Check{ID: "m", Class: "model", Run: "cat doc.md", Text: "is it clear?"}
	near := fact.Check{ID: "n", Class: "model", Target: "read the library", Repos: []string{"hidden-lib"}}
	checks := []fact.Check{ask, near, one("c", "ci", "true"), {ID: "h", Class: "human", Text: "is it nice?"}}
	r := Runner{Repo: rp.dir, Name: "app", Beside: map[string]Neighbour{"hidden-lib": {Seal: true}}}
	type obj = map[string]any
	file := func(as ...obj) string { b, _ := json.Marshal(obj{"v": 1, "answers": as}); return string(b) }
	answer := func(change func(obj)) obj {
		a := obj{"id": "m", "digest": ask.Asked(), "result": "pass", "at": obj{"path": "doc.md", "lines": "2-3"}, "reason": "it says so"}
		if change != nil {
			change(a)
		}
		return a
	}
	set := func(k string, v any) func(obj) { return func(a obj) { a[k] = v } }
	at := func(path, lines string) func(obj) { return set("at", obj{"path": path, "lines": lines}) }

	for name, c := range map[string]struct {
		change func(obj)
		want   fact.Result
		blocks bool
	}{
		"pass":                    {nil, fact.Pass, false},
		"fail, one line":          {func(a obj) { a["result"] = "fail"; a["at"] = obj{"path": "dir/f", "lines": "1"} }, fact.Fail, false},
		"unknown":                 {set("result", "unknown"), fact.Unknown, false},
		"a pass without a place":  {func(a obj) { delete(a, "at") }, fact.Unknown, true},
		"unknown without a place": {func(a obj) { delete(a, "at"); a["result"] = "unknown" }, fact.Unknown, false},
	} {
		got, err := r.Answers(t.Context(), head, checks, []byte(file(answer(c.change))))
		res := got["m"]
		if err != nil || len(got) != 1 || res.Result != c.want || (res.Blocker != nil) != c.blocks || res.Hash != ask.Hash() || res.Answer == nil || res.Answer.Asked != ask.Asked() {
			t.Errorf("%s: %+v %v", name, got, err)
			continue
		}
		e := fact.Event{V: 1, Kind: fact.KRun, Brief: "a/01", At: time.Unix(1e9, 0), Basis: fact.Recorded, Run: &fact.Run{Checks: []fact.CheckResult{res}}}
		if err := e.Validate(); err != nil {
			t.Errorf("%s cannot be stored: %v", name, err)
		}
	}

	hidden, err := r.Answers(t.Context(), head, checks, []byte(file(answer(func(a obj) { a["id"], a["digest"], a["reason"] = "n", near.Asked(), "hidden-lib does it" }))))
	if err != nil || strings.Contains(hidden["n"].Answer.Reason, "hidden-lib") {
		t.Errorf("a record names a repository that it may not: %+v %v", hidden, err)
	}

	reworded := ask
	reworded.Text = "is it there?"
	for name, bad := range map[string]string{
		"a command check":          file(answer(func(a obj) { a["id"], a["digest"] = "c", checks[2].Asked() })),
		"a person's check":         file(answer(func(a obj) { a["id"], a["digest"] = "h", checks[3].Asked() })),
		"no such check":            file(answer(set("id", "x"))),
		"one good and one bad":     file(answer(nil), answer(set("id", "x"))),
		"answered twice":           file(answer(nil), answer(set("result", "fail"))),
		"a digest of nothing":      file(answer(set("digest", ""))),
		"the question reworded":    file(answer(set("digest", reworded.Asked()))),
		"held":                     file(answer(set("result", "held"))),
		"no result":                file(answer(set("result", ""))),
		"no reason":                file(answer(set("reason", " "))),
		"a reason of two lines":    file(answer(set("reason", "a\nb"))),
		"a long reason":            file(answer(set("reason", strings.Repeat("a", longest+1)))),
		"a field nobody knows":     file(answer(set("by", "ada"))),
		"a model of its own":       `{"v":1,"model":"best","answers":[` + strings.TrimSuffix(strings.SplitN(file(answer(nil)), "[", 2)[1], "}") + "}",
		"another version":          strings.Replace(file(answer(nil)), `"v":1`, `"v":2`, 1),
		"nothing in it":            file(),
		"something after it":       file(answer(nil)) + "{}",
		"a file that is not there": file(answer(at("nope.md", "1"))),
		"a file that came later":   file(answer(at("later.md", "1"))),
		"a folder":                 file(answer(at("dir", "1"))),
		"a link":                   file(answer(at("link.md", "1"))),
		"behind a link":            file(answer(at("etc/passwd", "1"))),
		"outside":                  file(answer(at("../doc.md", "1"))),
		"an absolute path":         file(answer(at("/etc/passwd", "1"))),
		"a roundabout way":         file(answer(at("dir/../doc.md", "1"))),
		"lines past the end":       file(answer(at("doc.md", "2-4"))),
		"lines backwards":          file(answer(at("doc.md", "3-2"))),
		"line 0":                   file(answer(at("doc.md", "0"))),
		"no line":                  file(answer(at("doc.md", ""))),
		"a line of an empty file":  file(answer(at("empty", "1"))),
	} {
		if got, err := r.Answers(t.Context(), head, checks, []byte(bad)); err == nil {
			t.Errorf("%s was taken: %+v", name, got)
		}
	}
}

// No word makes up for a command of the same check that failed or never ran.
func TestTheCommandOfAQuestion(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	head := rp.commit(map[string]string{"doc.md": "one\n"})
	ask := func(run string, expect ...fact.Expect) fact.Check {
		return fact.Check{ID: "m", Class: "model", Run: run, Expect: expect, Text: "is it clear?"}
	}
	for name, c := range map[string]struct {
		check fact.Check
		said  string // "" when nobody answered
		want  fact.Result
		ran   bool
	}{
		"nobody answered":           {ask("cat doc.md"), "", fact.Held, true},
		"it passes":                 {ask("cat doc.md"), "pass", fact.Pass, true},
		"with a matcher":            {ask("cat doc.md", fact.Expect{Kind: "stdout", Value: "one"}), "pass", fact.Pass, true},
		"it does not match":         {ask("cat doc.md", fact.Expect{Kind: "stdout", Value: "two"}), "pass", fact.Fail, true},
		"it fails":                  {ask("cat nope.md"), "pass", fact.Fail, true},
		"it fails, nobody answered": {ask("cat nope.md"), "", fact.Fail, true},
		"it cannot be found":        {ask("nosuchprogram"), "pass", fact.Unknown, true},
		"it lacks what it needs":    {ask("gh pr view 1"), "pass", fact.Held, false},
		"the model says no":         {ask("cat doc.md"), "fail", fact.Fail, true},
		"both say no":               {ask("cat nope.md"), "fail", fact.Fail, true},
		"no, and it never ran":      {ask("gh pr view 1"), "fail", fact.Fail, false},
		"the model cannot tell":     {ask("cat doc.md"), "unknown", fact.Unknown, true},
	} {
		r := testRunner(t, rp)
		req := Request{Brief: "a/01", Checks: []fact.Check{c.check}, Commit: head, By: verifier}
		if c.said != "" {
			file, err := json.Marshal(map[string]any{"v": 1, "answers": []any{map[string]any{"id": "m", "digest": c.check.Asked(), "result": c.said, "reason": "so it is", "at": map[string]string{"path": "doc.md", "lines": "1"}}}})
			if err == nil {
				req.Answers, err = r.Answers(t.Context(), head, req.Checks, file)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		shown := ""
		r.Watch = func(o Observation) { shown += o.Tail }
		e, err := r.Run(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		got := e.Run.Checks[0]
		if got.Result != c.want || (got.Exit != nil && got.Output != "") != c.ran || got.Hash != c.check.Hash() || (got.Answer != nil) != (c.said != "") {
			t.Errorf("%s: %+v, want %v", name, got, c.want)
		}
		if name == "nobody answered" && !strings.Contains(shown, "one") {
			t.Error("whoever is to answer does not see what the command said")
		}
	}
}
