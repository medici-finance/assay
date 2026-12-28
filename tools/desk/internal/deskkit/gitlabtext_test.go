package deskkit

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

var oldGitLab = regexp.MustCompile("(?ms)^```.+?\n```$|`.+?`|^<[^>]+?>\n.+?\n</[^>]+?>$|^>>>.+?\n>>>$|(^/[^\n]*)")

// gitlabCommands are the lines of a text that a GitLab server takes as commands, now and before it
// read them out of the parsed Markdown. For the first it knows the blocks a line can stand in, not the
// rest of Markdown, and where it isn't sure it says command.
func gitlabCommands(s string) (out []string) {
	s = strings.ReplaceAll(s, "\r", "")
	fence, until := "", ""
	for i, l := range strings.Split(s, "\n") {
		text := strings.TrimLeft(l, " ")
		in := len(l)-len(text) < 4
		run := len(text) - len(strings.TrimLeft(text, "`"))
		if run == 0 {
			run = len(text) - len(strings.TrimLeft(text, "~"))
		}
		switch {
		case fence != "":
			if in && run >= len(fence) && text[:1] == fence[:1] && strings.TrimSpace(text[run:]) == "" {
				fence = ""
			}
		case until != "":
			if strings.Contains(l, until) || until == "\n" && l == "" {
				until = ""
			}
		case in && run >= 3 && (text[0] == '~' || !strings.Contains(text[run:], "`")):
			fence = text[:run]
		case in && strings.HasPrefix(text, "<!--"):
			if !strings.Contains(text, "-->") {
				until = "-->"
			}
		case in && strings.HasPrefix(text, "<"):
			until = "\n"
		case l == ">>>" || i == 0 && (l == "---" || l == "+++" || l == ";;;"):
			until = l
		case strings.HasPrefix(l, "/"):
			out = append(out, l)
		}
	}
	for _, m := range oldGitLab.FindAllStringSubmatch(s, -1) {
		if m[1] != "" {
			out = append(out, m[1])
		}
	}
	return out
}

func TestGitLabTextStaysText(t *testing.T) {
	for in, want := range map[string]string{
		"":                             "",
		"a / b\n- /c\n> /d\n    /e":    "a / b\n- /c\n> /d\n    /e",
		"/a\n /b\r\n/c\r/d":            "\\/a\n \\/b\n\\/c\n\\/d",
		"see `x`:\n```sh\n/a\n```\n/b": "see `x`:\n```sh\n/a\n```\n\\/b",
		"<!-- mark -->\n```\n/a\n```":  "<!-- mark -->\n```\n/a\n```",
		"```\n/a":                      "```\n\\/a",
		"~~~\n```\n~~~\n/a\n```":       "~~~\n```\n~~~\n\\/a\n```",
	} {
		if got := GitLabText(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
	if len(gitlabCommands("a\n/b")) == 0 || len(gitlabCommands("```\n/b\n```")) != 0 {
		t.Fatal("the server that this test asks doesn't tell a command from code")
	}
	// Texts put together from the lines that open and close a block, in every order.
	lines := []string{"/a", " /a", "x", "", "it`s", "`b`", "```", "```go", " ```", "``` ", "````", "~~~", "<!-- m -->", "<!--", "-->", "<p>", "</p>", ">>>", "> ```", "---", "$$", "\r/a"}
	kept := 0
	check := func(pick []string) {
		in := strings.Join(pick, "\n")
		got := GitLabText(in)
		if runs := gitlabCommands(got); len(runs) > 0 {
			t.Fatalf("%q became %q, of which a server runs %q", in, got, runs)
		}
		if again := GitLabText(got); again != got {
			t.Fatalf("%q changes a second time, to %q", got, again)
		}
		if strings.ReplaceAll(got, `\`, "") != strings.ReplaceAll(in, "\r", "\n") {
			t.Fatalf("%q lost something: %q", in, got)
		}
		if strings.Contains("\n"+got, "\n/") {
			kept++
		}
	}
	for _, a := range lines {
		for _, b := range lines {
			for _, c := range lines {
				check([]string{a, b, c})
			}
		}
	}
	for range 60_000 {
		pick := make([]string, 5+rand.Intn(6))
		for i := range pick {
			pick[i] = lines[rand.Intn(len(lines))]
		}
		check(pick)
	}
	if kept == 0 {
		t.Fatal("no text kept its code block, so this tried less than it says")
	}
}

// gitlabTextSites are the functions of the desk tools that give GitLab a free text, and the ones that
// do so without GitLabText. A field is known by its name, and a request that isn't made with the
// client's own options counts as a text that nobody looked at.
func gitlabTextSites(t *testing.T, root string) (sites map[string]bool, bare []string) {
	sites = map[string]bool{}
	free := []string{"Body", "Description", "Note"}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(file.Imports, func(i *ast.ImportSpec) bool { return i.Path.Value == `"gitlab.com/gitlab-org/api/client-go"` }) {
			return nil
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			take := func(field string, value ast.Expr) {
				if !slices.Contains(free, field) {
					return
				}
				ptr, ok := value.(*ast.CallExpr)
				if ok && len(ptr.Args) == 1 {
					if call, ok := ptr.Args[0].(*ast.CallExpr); ok {
						if name, ok := call.Fun.(*ast.Ident); ok && name.Name == "GitLabText" {
							sites[fn.Name.Name] = true
							return
						}
					}
				}
				bare = append(bare, fn.Name.Name+" "+field)
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					typ, ok := n.Type.(*ast.SelectorExpr)
					if !ok || !strings.HasSuffix(typ.Sel.Name, "Options") {
						return true
					}
					for _, e := range n.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							take(kv.Key.(*ast.Ident).Name, kv.Value)
						}
					}
				case *ast.AssignStmt:
					for i, to := range n.Lhs {
						if sel, ok := to.(*ast.SelectorExpr); ok && i < len(n.Rhs) {
							if x, ok := sel.X.(*ast.Ident); ok && strings.HasPrefix(x.Name, "opt") {
								take(sel.Sel.Name, n.Rhs[i])
							}
						}
					}
				case *ast.CallExpr:
					if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "NewRequest" && len(n.Args) > 0 {
						if x, ok := sel.X.(*ast.Ident); ok && x.Name == "cl" {
							if m, ok := n.Args[0].(*ast.SelectorExpr); !ok || m.Sel.Name != "MethodGet" {
								bare = append(bare, fn.Name.Name+" request")
							}
						}
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sites, bare
}

// TestGitLabTextGoesThroughOneHelper reads every write out of the source and then does each of them
// against a server. A write that is new here, or that skips the helper, turns it red.
func TestGitLabTextGoesThroughOneHelper(t *testing.T) {
	const said = "one\n/two\n```\n/three\n```\r\n/four"
	repo := ForgeRepo{Owner: "group", Name: "repo"}
	issue, thread := false, ""
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var in map[string]any
		_ = json.Unmarshal(raw, &in)
		for _, field := range []string{"body", "description", "note"} {
			if text, ok := in[field].(string); ok && r.Method != http.MethodGet {
				sent = append(sent, text)
			}
		}
		me := map[string]any{"id": 1, "username": "desk"}
		note := map[string]any{"id": 5, "body": mergeHoldMarkerBody, "author": me, "resolvable": true, "resolved": thread == "done",
			"position": map[string]any{"head_sha": "abc", "new_path": "a", "new_line": 1}}
		one := map[string]any{"id": 5, "iid": 7, "title": "Draft: x", "draft": true, "state": "opened", "author": me, "sha": "abc", "username": "desk"}
		var out any = one
		switch path := r.URL.Path; {
		case strings.Contains(path, "/discussions"):
			d := map[string]any{"id": "d1", "notes": []any{note}}
			if out = d; r.Method == http.MethodGet && strings.HasSuffix(path, "/discussions") {
				out = []any{d}
			} else if strings.HasSuffix(path, "/notes") {
				out = note
			}
		case r.Method == http.MethodGet && strings.Contains(path, "/issues/") != issue && !strings.HasSuffix(path, "/user"):
			w.WriteHeader(http.StatusNotFound)
			out = map[string]any{"message": "404 Not found"}
		case r.Method == http.MethodGet && strings.HasSuffix(path, "/notes"):
			out = []any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	g := &GitLabForge{Token: "t", BaseURL: srv.URL, Client: srv.Client()}
	calls := map[string][]func() error{
		"CreateDraftChange": {func() error {
			_, err := g.CreateDraftChange(repo, DraftChangeInput{Title: "x", Head: "a", Base: "main", Body: said})
			return err
		}},
		"PostComment": {
			func() error { _, err := g.PostComment(repo, 7, said); return err },
			func() error {
				issue = true
				defer func() { issue = false }()
				_, err := g.PostComment(repo, 7, said)
				return err
			}},
		"PostCommentTyped": {
			func() error { _, err := g.PostCommentTyped(repo, 7, TargetIssue, said); return err },
			func() error { _, err := g.PostCommentTyped(repo, 7, TargetChange, said); return err }},
		"PostReview":    {func() error { return g.PostReview(repo, 7, ReviewInput{Event: "COMMENT", Body: said}) }},
		"OpenMergeHold": {func() error { _, err := g.OpenMergeHold(repo, 7); return err }},
		"SetMergeHold": {
			func() error { return g.SetMergeHold(repo, 7, MergeHoldUpdate{Reason: said}) },
			func() error { return g.SetMergeHold(repo, 7, MergeHoldUpdate{Resolved: true, Head: said}) }},
		"FileIssue":   {func() error { _, err := g.FileIssue(repo, IssueInput{Title: "x", Body: said}); return err }},
		"CloseIssue":  {func() error { return g.CloseIssue(repo, 7, said) }},
		"EditChange":  {func() error { return g.EditChange(repo, 7, EditChangeInput{Body: said}) }},
		"EditComment": {func() error { return g.EditComment(repo, gitlabNoteID(repo, 7, 5), said) }},
		"replyToDiscussion": {func() error {
			_, err := g.replyToDiscussion(repo, 7, "d1", 1, said)
			return err
		}},
		"postInlineDiscussion": {func() error {
			_, err := g.postInlineDiscussion(repo, 7, 1, inlinePending{body: said, comment: StandaloneInlineComment{Path: "a", Line: 1},
				position: &gitlab.PositionOptions{HeadSHA: gitlab.Ptr("abc")}})
			return err
		}},
	}
	sites, bare := gitlabTextSites(t, "../..")
	// The text of a label is no Markdown, and GitLab looks for nothing in it.
	if want := []string{"ApplyLabels Description"}; !slices.Equal(bare, want) {
		t.Errorf("texts that skip GitLabText: %q, want only %q", bare, want)
	}
	if want, got := slices.Sorted(maps.Keys(sites)), slices.Sorted(maps.Keys(calls)); !slices.Equal(want, got) {
		t.Errorf("the source writes text in %q, and this test does %q", want, got)
	}
	for name, all := range calls {
		for i, call := range all {
			sent = nil
			if err := call(); err != nil || len(sent) != 1 {
				t.Errorf("%s %d: sent %q, %v", name, i, sent, err)
				continue
			}
			if runs := gitlabCommands(sent[0]); len(runs) > 0 {
				t.Errorf("%s %d: a server runs %q", name, i, runs)
			}
			if name != "OpenMergeHold" && !strings.Contains(sent[0], "one\n\\/two\n```\n/three\n```\n\\/four") {
				t.Errorf("%s %d: sent %q", name, i, sent[0])
			}
		}
	}
}
