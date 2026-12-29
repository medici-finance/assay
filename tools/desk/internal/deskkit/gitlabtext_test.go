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
	"unicode"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// slashFirst are the lines of a text that start with a slash, for whoever reads it: any line end counts,
// and what cannot be seen doesn't hide the slash.
func slashFirst(s string) (out []string) {
	for _, l := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("\n\r\v\f\u0085\u2028\u2029", r) }) {
		if strings.HasPrefix(strings.TrimLeftFunc(l, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsGraphic(r) }), "/") {
			out = append(out, l)
		}
	}
	return out
}

func TestGitLabTextStaysText(t *testing.T) {
	for in, want := range map[string]string{
		"":                          "",
		"a / b\n- /c\n> /d\n`/e`":   "a / b\n- /c\n> /d\n`/e`",
		"/a\n /b\r\n/c\r/d\n\r\n/e": "\\/a\n \\/b\n\\/c\n\\/d\n\n\\/e",
		"```sh\n/a\n\t// b\n```":    "```sh\n\\/a\n\t\\// b\n```",
		"\n\n    /a":                "\n\n    \\/a",
		"\ufeff/a\n\u200b\u00a0/b":  "\ufeff\\/a\n\u200b\u00a0\\/b",
		"\\/a\n\\\\/b":              "\\/a\n\\\\/b",
	} {
		if got := GitLabText(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
	// No line starts with a slash, whatever stands around it: texts put together from what opens, closes
	// or holds a block, and from every kind of line end.
	pieces := []string{"/a", "/a", "/a", "//", " ", "    ", "\t", "\u00a0", "\u200b", "\ufeff", "\x00", "\x1c", "x", `\`, "it`s", "`", "``", "```", "````", "~~~", "~~~~", "~",
		"go", "{.sh}", "a`b", "<!--", "-->", "<p>", "</p>", "<pre>", "<details>", "<![CDATA[", "]]>", "<?", ">", ">>>", "- ", "* ", "1. ", "10) ", "- [ ] ", "[^1]: ", "    - ", "#", "|", "---", "+++", ";;;", "===", "$$", "$`", ":::", "%%"}
	ends := []string{"\n", "\n", "\n", "\n\n", "\r\n", "\r", "\n\r", "\r\r\n", "\v", "\f", "\u0085", "\u2028", "\u2029"}
	check := func(in string) {
		got := GitLabText(in)
		if lines := slashFirst(strings.NewReplacer("\v", " ", "\f", " ", "\u0085", " ", "\u2028", " ", "\u2029", " ").Replace(got)); len(lines) > 0 {
			t.Fatalf("%q became %q, in which %q starts with a slash", in, got, lines)
		}
		if again := GitLabText(got); again != got {
			t.Fatalf("%q changes a second time, to %q", got, again)
		}
		plain := strings.ReplaceAll(strings.ReplaceAll(in, "\r\n", "\n"), "\r", "\n")
		if strings.ReplaceAll(got, `\`, "") != strings.ReplaceAll(plain, `\`, "") {
			t.Fatalf("%q lost something: %q", in, got)
		}
		// A text on the forge may be from before, when not every line got its backslash. It compares equal.
		some := regexp.MustCompile(`\\/`).ReplaceAllStringFunc(got, func(m string) string {
			if rand.Intn(2) == 0 {
				return "/"
			}
			return m
		})
		if !strings.Contains(in, `\`) && GitLabText(some) != got {
			t.Fatalf("%q does not compare equal to %q", some, got)
		}
	}
	for _, a := range pieces {
		for _, b := range pieces {
			for _, end := range ends {
				check(a + b + end + "/a" + end + a)
				check(a + end + b + "/a")
			}
		}
	}
	for range 60_000 {
		var in strings.Builder
		for range 4 + rand.Intn(16) {
			in.WriteString(pieces[rand.Intn(len(pieces))])
			if rand.Intn(2) == 0 {
				in.WriteString(ends[rand.Intn(len(ends))])
			}
		}
		check(in.String())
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
			if lines := slashFirst(sent[0]); len(lines) > 0 {
				t.Errorf("%s %d: %q starts with a slash", name, i, lines)
			}
			if name != "OpenMergeHold" && !strings.Contains(sent[0], "one\n\\/two\n```\n\\/three\n```\n\\/four") {
				t.Errorf("%s %d: sent %q", name, i, sent[0])
			}
		}
	}
}
