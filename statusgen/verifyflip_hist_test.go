package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// verifyflip_hist_test.go — the provenance layers' git reads: every merge
// base judged, an ambiguous commit identity read as could-not-check, and
// reads that runner-local state cannot steer.

// vfGitAt runs git in root as mail with author and committer dates pinned.
func vfGitAt(t *testing.T, root, mail, date string, args ...string) {
	t.Helper()
	name, _, _ := strings.Cut(mail, "@")
	runGitEnv(t, root, []string{"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + mail,
		"GIT_COMMITTER_NAME=" + name, "GIT_COMMITTER_EMAIL=" + mail,
		"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date},
		append([]string{"-c", "commit.gpgsign=false"}, args...)...)
}

// vfRev resolves rev in root.
func vfRev(t *testing.T, root, rev string) string {
	t.Helper()
	out, err := vfGitCommand(root, "rev-parse", rev).Output()
	if err != nil {
		t.Fatalf("rev-parse %s: %v", rev, err)
	}
	return strings.TrimSpace(string(out))
}

func vfGitCommand(root string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Env = fixtureGitEnv(os.Environ())
	return cmd
}

func vfGitCommandEnv(root string, env []string, args ...string) *exec.Cmd {
	cmd := vfGitCommand(root, args...)
	cmd.Env = append(cmd.Env, env...)
	return cmd
}

// TestVflipEveryMergeBase (criss-cross): two branches from the PASS, one
// carrying the verifier's later FAIL; a human merges them dropping the FAIL
// (X), the verifier merges them keeping it (Y), and another App merges Y into
// X keeping X's Evidence (M). X and Y have TWO merge bases, and they disagree
// about Y's Evidence: one holds the FAIL, so it equals Y's Evidence, and the
// other does not, so it equals X's. The base equal to X's Evidence shows X's
// side made no net change while Y's side did, so M picked a side of a
// disagreement and is judged, even though the other base matches Y's. Each case puts the FAIL
// on a different base, so a check of only the first base git lists is red in
// one of them whichever order git lists them in.
func TestVflipEveryMergeBase(t *testing.T) {
	for _, c := range []struct {
		name, merger string
		failFirst    bool
		code         int
		want         string
	}{
		{"fail-on-older-base", vfMailWorker, true, verifyflipExitRefused, "provenance"},
		{"fail-on-newer-base", vfMailWorker, false, verifyflipExitRefused, "provenance"},
		{"human-merger", vfMailHuman, true, verifyflipExitOK, "flipped"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, readme := vfFixture(t, vfDefaults())
			pass := vfRev(t, root, "HEAD")
			side := func(branch, date string, fail bool) {
				runGitEnv(t, root, nil, "checkout", "-q", "-b", branch, pass)
				if fail {
					vfAppend(t, root, "\n\n"+vfLaterFail)
				} else if err := os.WriteFile(filepath.Join(root, branch+".txt"), []byte(branch+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				vfGitAt(t, root, vfMailVerifier, date, "add", "-A")
				vfGitAt(t, root, vfMailVerifier, date, "commit", "-q", "-m", branch)
			}
			side("a", "2030-01-01T10:00:00Z", c.failFirst)
			a1 := vfRev(t, root, "HEAD")
			side("b", "2030-01-01T11:00:00Z", !c.failFirst)

			runGitEnv(t, root, nil, "checkout", "-q", "a")
			vfGitAt(t, root, vfMailHuman, "2030-01-01T12:00:00Z", "merge", "-q", "--no-commit", "--no-ff", "b")
			runGitEnv(t, root, nil, "checkout", pass, "--", vfBriefRel)
			vfGitAt(t, root, vfMailHuman, "2030-01-01T12:00:00Z", "commit", "-q", "-m", "x")

			runGitEnv(t, root, nil, "checkout", "-q", "b")
			vfGitAt(t, root, vfMailVerifier, "2030-01-01T13:00:00Z", "merge", "-q", "--no-ff", "--no-edit", a1)

			runGitEnv(t, root, nil, "checkout", "-q", "a")
			vfGitAt(t, root, c.merger, "2030-01-01T14:00:00Z", "merge", "-q", "-s", "ours", "--no-edit", "b")
			runGitEnv(t, root, nil, "checkout", "-q", "main")
			runGitEnv(t, root, nil, "merge", "-q", "--ff-only", "a")

			if out, err := vfGitCommand(root, "merge-base", "--all", "HEAD^1", "HEAD^2").Output(); err != nil || len(strings.Fields(string(out))) != 2 {
				t.Fatalf("positive control: the final merge's parents must have two merge bases; got %q (err %v)", out, err)
			}
			vfExpect(t, root, readme, c.code, c.want)
		})
	}
}

// vfBlob is the blob id of the fixture brief at rev.
func vfBlob(t *testing.T, root, rev string) string {
	t.Helper()
	return vfRev(t, root, rev+":"+vfBriefRel)
}

// vfCrissCross builds the criss-cross shape of issue #4466. From the PASS, a
// side y leaves Evidence alone (base A) and a side x carries a verifier note
// (base B). Each side merges the other's tip, so x and y have TWO merge bases,
// and y's merge keeps B's Evidence. x then moves on with a second verifier
// note; with yFail the verifier also records a later FAIL on y. Finally another
// App merges x into y (y first parent, as a main-into-branch merge is) keeping
// x's Evidence, and main fast-forwards to that merge. Positive controls pin the
// blob relations the issue reports: merge = parent 2; parent 2 differs from
// both bases; parent 1 = base B (without yFail) or neither base (with it).
func vfCrissCross(t *testing.T, yFail bool) (root, readme string) {
	t.Helper()
	root, readme = vfFixture(t, vfDefaults())
	pass := vfRev(t, root, "HEAD")
	runGitEnv(t, root, nil, "checkout", "-q", "-b", "y", pass)
	vfOther(t, root, "a.txt", vfMailWorker)
	baseA := vfRev(t, root, "HEAD")
	runGitEnv(t, root, nil, "checkout", "-q", "-b", "x", pass)
	vfAppend(t, root, "\n\nverifier note: re-read at "+vfSHA+", nothing changed.")
	vfCommit(t, root, vfMailVerifier)
	baseB := vfRev(t, root, "HEAD")
	vfGit(t, root, vfMailWorker, "merge", "-q", "--no-ff", "--no-edit", baseA)
	runGitEnv(t, root, nil, "checkout", "-q", "y")
	vfGit(t, root, vfMailWorker, "merge", "-q", "--no-ff", "--no-edit", baseB)
	if yFail {
		vfAppend(t, root, "\n\n"+vfLaterFail)
		vfCommit(t, root, vfMailVerifier)
	}
	runGitEnv(t, root, nil, "checkout", "-q", "x")
	vfAppend(t, root, "\n\nverifier note: re-read again at "+vfSHA+".")
	vfCommit(t, root, vfMailVerifier)
	runGitEnv(t, root, nil, "checkout", "-q", "y")
	vfGit(t, root, vfMailWorker, "merge", "-q", "-s", "ours", "--no-commit", "x")
	runGitEnv(t, root, nil, "checkout", "x", "--", vfBriefRel)
	vfGit(t, root, vfMailWorker, "commit", "-q", "-m", "merge x into y")
	runGitEnv(t, root, nil, "checkout", "-q", "main")
	runGitEnv(t, root, nil, "merge", "-q", "--ff-only", "y")

	out, err := vfGitCommand(root, "merge-base", "--all", "HEAD^1", "HEAD^2").Output()
	bases := strings.Fields(string(out))
	if err != nil || len(bases) != 2 || !(bases[0] == baseA && bases[1] == baseB || bases[0] == baseB && bases[1] == baseA) {
		t.Fatalf("positive control: the final merge's parents must have the two merge bases A and B; got %q (err %v)", out, err)
	}
	m, p1, p2, a, b := vfBlob(t, root, "HEAD"), vfBlob(t, root, "HEAD^1"), vfBlob(t, root, "HEAD^2"), vfBlob(t, root, baseA), vfBlob(t, root, baseB)
	if m != p2 || p2 == a || p2 == b || a == b || (p1 == b) == yFail || p1 == a {
		t.Fatalf("positive control: blob relations merge=%.12s p1=%.12s p2=%.12s A=%.12s B=%.12s do not match the issue's shape (yFail=%v)", m, p1, p2, a, b, yFail)
	}
	return root, readme
}

// regression: #4466
// TestVflipCrissCrossNoNet: the main-into-branch merge keeps main's Evidence,
// and the branch side made no net change since base B — though it differs
// from the older base A. The merge is the trivial result, so its author is not
// judged and the flip passes.
func TestVflipCrissCrossNoNet(t *testing.T) {
	root, readme := vfCrissCross(t, false)
	vfExpect(t, root, readme, verifyflipExitOK, "flipped")
}

// TestVflipCrissCrossDropsFail: the same criss-cross, but the verifier recorded
// a FAIL on the branch side after the PASS, and the merge keeps main's Evidence,
// dropping it. No merge base holds the branch's Evidence, so the merge is
// judged and another App's merge refuses. The refusal must name that final
// merge (the fixture's positive control has already shown HEAD is a merge):
// a refusal of any other commit in the fixture is not this test passing.
func TestVflipCrissCrossDropsFail(t *testing.T) {
	root, readme := vfCrissCross(t, true)
	merge := vfRev(t, root, "HEAD")
	vfExpect(t, root, readme, verifyflipExitRefused, "provenance: commit "+merge[:12]+" changed the Evidence section")
}

// TestVflipOctopusDropsFail: an App's octopus merge onto the PASS keeps the
// PASS-only Evidence and drops a later FAIL that only its THIRD parent
// carries; its second parent left the brief alone. Every parent but the one
// with the FAIL matches the merge, so a check that compares only the first
// two parents finds nothing. The merge is judged, and the refusal names it.
func TestVflipOctopusDropsFail(t *testing.T) {
	root, readme := vfFixture(t, vfDefaults())
	pass := vfRev(t, root, "HEAD")
	runGitEnv(t, root, nil, "checkout", "-q", "-b", "q", pass)
	vfOther(t, root, "q.txt", vfMailWorker)
	runGitEnv(t, root, nil, "checkout", "-q", "-b", "p", pass)
	vfAppend(t, root, "\n\n"+vfLaterFail)
	vfCommit(t, root, vfMailVerifier)
	runGitEnv(t, root, nil, "checkout", "-q", "main")
	vfGit(t, root, vfMailWorker, "merge", "-q", "-s", "ours", "--no-edit", "q", "p")

	merge := vfRev(t, root, "HEAD")
	out, err := vfGitCommand(root, "log", "-1", "--format=%P", merge).Output()
	if got := strings.Fields(string(out)); err != nil || len(got) != 3 || got[0] != pass || got[1] != vfRev(t, root, "q") || got[2] != vfRev(t, root, "p") {
		t.Fatalf("positive control: HEAD must be an octopus merge of the PASS, q and p, in that order; got %q (err %v)", out, err)
	}
	vfExpect(t, root, readme, verifyflipExitRefused, "provenance: commit "+merge[:12]+" changed the Evidence section")
}

// TestVflipSideBroughtNothingEqualEvidence: when both sides hold the same
// Evidence the helper answers false whatever the merge bases hold, because a
// base that matches Y's Evidence then matches X's too. If the X test depended
// on the Y test failing first, a base equal to both would read as "Y brought
// nothing".
func TestVflipSideBroughtNothingEqualEvidence(t *testing.T) {
	ev := map[string]string{"base": "pass", "other": "fail"}
	evAt := func(rev string) (string, error) { return ev[rev], nil }

	// Positive controls: with differing sides, a base equal to Y's Evidence and
	// none equal to X's holds, and a base equal to X's does not.
	if got, err := flipSideBroughtNothing("fail", "pass", []string{"base"}, evAt); err != nil || !got {
		t.Fatalf("positive control: flipSideBroughtNothing(fail, pass, [base]) = %v, %v; want true", got, err)
	}
	if got, err := flipSideBroughtNothing("fail", "pass", []string{"base", "other"}, evAt); err != nil || got {
		t.Fatalf("positive control: flipSideBroughtNothing(fail, pass, [base other]) = %v, %v; want false", got, err)
	}
	for _, e := range []string{"pass", "fail", "elsewhere"} {
		for _, bases := range [][]string{{"base"}, {"other"}, {"base", "other"}} {
			if got, err := flipSideBroughtNothing(e, e, bases, evAt); err != nil || got {
				t.Errorf("flipSideBroughtNothing(%q, %q, %v) = %v, %v; want false for equal Evidence", e, e, bases, got, err)
			}
		}
	}
}

// TestFlipMergeBasesObjectIDs: the allow-listed merge-base caller refuses any
// operand that is not a commit object id, so a name never reaches git.
func TestFlipMergeBasesObjectIDs(t *testing.T) {
	root, _ := vfFixture(t, vfDefaults())
	head := vfRev(t, root, "HEAD")
	if got, err := flipMergeBases(root, head, head); err != nil || len(got) != 1 || got[0] != head {
		t.Fatalf("positive control: merge-base of HEAD with itself = %v (err %v), want [%s]", got, err, head)
	}
	for _, bad := range [][2]string{{"main", head}, {head, "HEAD"}, {"--output=x", head}, {head[:12], head}} {
		if got, err := flipMergeBases(root, bad[0], bad[1]); err == nil {
			t.Errorf("flipMergeBases(%q, %q) = %v, want a refusal of a non-object-id operand", bad[0], bad[1], got)
		}
	}
}

// TestParseRawAuthor: a commit identity any other reader could see
// differently is unreadable, never a verdict.
func TestParseRawAuthor(t *testing.T) {
	const tz = " 1786000000 +0000"
	hdr := func(lines ...string) string {
		return "tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904\n" + strings.Join(lines, "\n") + "\n\nmsg\nauthor fake <x@y> 1 +0000\n"
	}
	ok := "author Ada <" + vfMailHuman + ">" + tz
	if a, err := parseRawAuthor(hdr(ok, "committer Ada <"+vfMailHuman+">"+tz)); err != nil || a.Name != "Ada" || a.Email != vfMailHuman {
		t.Fatalf("clean header: %+v, %v", a, err)
	}
	if _, err := parseRawAuthor(hdr(ok, "committer Ada <"+vfMailHuman+">"+tz, "encoding UTF-8")); err != nil {
		t.Fatalf("a UTF-8 encoding header is unambiguous: %v", err)
	}
	for name, obj := range map[string]string{
		"encoding":        hdr(ok, "committer Ada <"+vfMailHuman+">"+tz, "encoding ISO-8859-1"),
		"two-authors":     hdr(ok, "committer Ada <"+vfMailHuman+">"+tz, "author Bob <"+vfMailWorker+">"+tz),
		"spaced-address":  hdr("author Ada < "+vfMailHuman+">"+tz, "committer Ada <"+vfMailHuman+">"+tz),
		"padded-name":     hdr("author  Ada <"+vfMailHuman+">"+tz, "committer Ada <"+vfMailHuman+">"+tz),
		"control":         hdr("author Ada\x01 <"+vfMailHuman+">"+tz, "committer Ada <"+vfMailHuman+">"+tz),
		"invalid-utf8":    hdr("author Ada\xff <"+vfMailHuman+">"+tz, "committer Ada <"+vfMailHuman+">"+tz),
		"no-zone":         hdr("author Ada <"+vfMailHuman+"> 1786000000", "committer Ada <"+vfMailHuman+">"+tz),
		"extra-bracket":   hdr("author Ada <x> <"+vfMailHuman+">"+tz, "committer Ada <"+vfMailHuman+">"+tz),
		"no-author":       hdr("committer Ada <" + vfMailHuman + ">" + tz),
		"empty-name-part": hdr("author <"+vfMailHuman+">"+tz, "committer Ada <"+vfMailHuman+">"+tz),
	} {
		if a, err := parseRawAuthor(obj); err == nil {
			t.Errorf("%s: read %+v, want an unreadable (ambiguous) author", name, a)
		}
	}
}

// vfRewriteHead writes a copy of HEAD's commit object with edit applied and
// returns its id. No ref moves.
func vfRewriteHead(t *testing.T, root string, edit func(string) string) string {
	t.Helper()
	raw, err := vfGitCommand(root, "cat-file", "commit", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	cmd := vfGitCommand(root, "hash-object", "-t", "commit", "-w", "--stdin")
	cmd.Stdin = strings.NewReader(edit(string(raw)))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hash-object: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// TestVflipAmbiguousAuthor: the verifier's PASS commit, rewritten so the
// author address carries a leading space. git keeps that byte (git log prints
// it), so trimming it would read the verifier where git log reads another
// address. The flip is could-not-check, never a pass.
func TestVflipAmbiguousAuthor(t *testing.T) {
	root, readme := vfFixture(t, vfDefaults())
	id := vfRewriteHead(t, root, func(s string) string {
		return strings.Replace(s, "<"+vfMailVerifier+">", "< "+vfMailVerifier+">", 1)
	})
	runGitEnv(t, root, nil, "update-ref", "refs/heads/main", id)
	out, err := vfGitCommand(root, "log", "-1", "--format=%ae", "HEAD").Output()
	if err != nil || string(out) != " "+vfMailVerifier+"\n" {
		t.Fatalf("positive control: git log reads %q (err %v), want the address with its leading space", out, err)
	}
	vfExpect(t, root, readme, verifyflipExitCouldNotCheck, "ambiguous")
}

// regression: #2715
// TestVflipReplaceObject: another App wrote the PASS, then a local
// refs/replace/ entry substitutes a copy of that commit naming the verifier.
// The provenance reads the object store's own commit.
func TestVflipReplaceObject(t *testing.T) {
	o := vfDefaults()
	o.author = vfMailWorker
	root, readme := vfFixture(t, o)
	head := vfRev(t, root, "HEAD")
	wname, _, _ := strings.Cut(vfMailWorker, "@")
	vname, _, _ := strings.Cut(vfMailVerifier, "@")
	id := vfRewriteHead(t, root, func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, vfMailWorker, vfMailVerifier), wname, vname)
	})
	runGitEnv(t, root, nil, "replace", head, id)
	if out, _ := vfGitCommand(root, "cat-file", "commit", head).Output(); !strings.Contains(string(out), vfMailVerifier) {
		t.Fatalf("positive control: the replacement must be in effect for a plain read; got\n%s", out)
	}
	if a, err := rawCommitAuthor(root, head); err != nil || a.Email != vfMailWorker {
		t.Errorf("rawCommitAuthor = %+v (err %v), want the object store's own author %s", a, err, vfMailWorker)
	}
	vfExpect(t, root, readme, verifyflipExitRefused, "provenance")
}

// TestVflipIgnoreRevsConfig: another App edits a verifier line; user-level
// configuration then tells blame to skip that commit, which hands the line
// back to the verifier's commit. The blame layers (and the Evidence-actor
// lint, which shares the read) must still name the editor.
func TestVflipIgnoreRevsConfig(t *testing.T) {
	root, readme := vfFixture(t, vfDefaults())
	raw, err := os.ReadFile(vfBrief(root))
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(vfRow2, "pass exit=1", "pass exit=1 (re-run)", 1)
	if err := os.WriteFile(vfBrief(root), []byte(strings.Replace(string(raw), vfRow2, edited, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	vfCommit(t, root, vfMailWorker)
	tmp := t.TempDir()
	revs, cfg := filepath.Join(tmp, "revs"), filepath.Join(tmp, "gitconfig")
	if err := os.WriteFile(revs, []byte(vfRev(t, root, "HEAD")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("[blame]\n\tignoreRevsFile = "+filepath.ToSlash(revs)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)

	line := 0
	for i, l := range strings.Split(mustRead(t, vfBrief(root)), "\n") {
		if l == edited {
			line = i + 1
		}
	}
	if line == 0 {
		t.Fatal("edited row not found")
	}
	L := strconv.Itoa(line) + "," + strconv.Itoa(line)
	out, err := vfGitCommandEnv(root, []string{"GIT_CONFIG_GLOBAL=" + cfg}, "blame", "--line-porcelain", "-L", L, "--", vfBriefRel).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := blamePorcelainLines(string(out)); len(got) != 1 || got[0].Commit != vfRev(t, root, "HEAD^") {
		t.Fatalf("positive control: the configuration must hand the edited line to the verifier's commit; got %+v", got)
	}
	authors, _, err := blameEvidenceAuthors(root, vfBriefRel, line, line)
	if err != nil || len(authors) != 1 || authors[0].Email != vfMailWorker {
		t.Errorf("blameEvidenceAuthors = %+v (err %v), want the editor %s", authors, err, vfMailWorker)
	}
	vfExpect(t, root, readme, verifyflipExitRefused, "provenance")
}

// historyGitLeaks lists every git command in file (restricted to the named
// functions when only is non-nil) that is not isolated from runner-local
// state: an exec.Command that is not the direct argument of historyGitEnv, or
// one that is but whose literal arguments are not "git" + historyGitPrefix.
// historyGit itself (which builds from historyGitPrefix) is exempt.
func historyGitLeaks(t *testing.T, fset *token.FileSet, file string, src any, only map[string]bool) []string {
	t.Helper()
	f, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	isExec := func(n ast.Node) (*ast.CallExpr, bool) {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return nil, false
		}
		s, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || s.Sel.Name != "Command" {
			return nil, false
		}
		x, ok := s.X.(*ast.Ident)
		return c, ok && x.Name == "exec"
	}
	prefix := append([]string{"git"}, historyGitPrefix("")...)
	prefix = prefix[:len(prefix)-1] // the directory is not a literal
	var leaks []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name == "historyGit" || (only != nil && !only[fn.Name.Name]) {
			continue
		}
		wrapped := map[ast.Node]bool{}
		ast.Inspect(fn, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "historyGitEnv" && len(c.Args) == 1 {
					wrapped[c.Args[0]] = true
				}
			}
			return true
		})
		ast.Inspect(fn, func(n ast.Node) bool {
			c, ok := isExec(n)
			if !ok {
				return true
			}
			at := fset.Position(c.Pos()).String()
			if !wrapped[c] {
				leaks = append(leaks, at+": "+fn.Name.Name+" runs a command outside historyGit")
				return true
			}
			good := len(c.Args) > len(prefix)
			for i := 0; good && i < len(prefix); i++ {
				lit, ok := c.Args[i].(*ast.BasicLit)
				s, err := strconv.Unquote(litValue(lit, ok))
				good = ok && err == nil && s == prefix[i]
			}
			if !good {
				leaks = append(leaks, at+": "+fn.Name.Name+" spells a git read without historyGitPrefix")
			}
			return true
		})
	}
	return leaks
}

func litValue(lit *ast.BasicLit, ok bool) string {
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	return lit.Value
}

// TestHistoryGitIsolated is the class guard for provenance reads steered by
// runner-local state: every git command the flip runs (verifyflip.go), and
// the commit-identity and blame reads it shares with the Evidence-actor lint,
// go through historyGit — or, where the merge-base choke-point guard needs the
// call spelled out, through historyGitEnv with historyGitPrefix's literals.
// The planted sources are the positive control.
func TestHistoryGitIsolated(t *testing.T) {
	fset := token.NewFileSet()
	for _, plant := range []string{
		"package p\nimport \"os/exec\"\nfunc planted(d string) { exec.Command(\"git\", \"-C\", d, \"log\").Run() }\n",
		"package p\nimport \"os/exec\"\nfunc planted(d string) { historyGitEnv(exec.Command(\"git\", \"-C\", d, \"merge-base\")).Run() }\n",
	} {
		if got := historyGitLeaks(t, fset, "plant.go", plant, nil); len(got) != 1 {
			t.Fatalf("positive control: leaks = %v, want exactly one for %q", got, plant)
		}
	}
	for _, leak := range historyGitLeaks(t, fset, "verifyflip.go", nil, nil) {
		t.Error(leak)
	}
	for _, leak := range historyGitLeaks(t, fset, "evidenceactor.go", nil,
		map[string]bool{"rawCommitAuthor": true, "parseRawAuthor": true, "blameEvidenceAuthors": true, "blameEvidenceOutput": true}) {
		t.Error(leak)
	}
	// regression: graph-execution/45 — the attribution helpers and the consumer
	// receipt are shared libraries that launch nothing: their blame and
	// commit-object reads arrive from statusgen's historyGit callers above, so a
	// native read cannot leave this guard or the launch inventory by moving there.
	for _, file := range []string{filepath.Join("evidenceattr", "evidenceattr.go"), filepath.Join("consumerreceipt", "consumerreceipt.go")} {
		f, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range f.Imports {
			if im.Path.Value == `"os/exec"` {
				t.Errorf("%s imports os/exec: a provenance read there bypasses historyGit and the launch inventory", file)
			}
		}
	}
	// The independence-override recorder read (measured-status/05) is a provenance
	// read of the same kind: blame picks the commit, then that commit's author.
	for _, leak := range historyGitLeaks(t, fset, "gitinfo.go", nil,
		map[string]bool{"frontmatterKeyLineProvenance": true}) {
		t.Error(leak)
	}
}

// TestHistoryGitGrafts pins historyGitEnv's graft isolation: a runner-local
// .git/info/grafts that cuts HEAD's parent must not shorten the history a
// provenance read sees. The plain read is the positive control: it proves the
// graft file is live in this git, so the pinned read's full count is the pin.
func TestHistoryGitGrafts(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		gitArgs := append([]string{"-c", "user.name=v", "-c", "user.email=v@example.com", "-c", "commit.gpgsign=false"}, args...)
		out, err := vfGitCommand(root, gitArgs...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "first")
	git("commit", "-q", "--allow-empty", "-m", "second")
	grafts := filepath.Join(root, ".git", "info", "grafts")
	if err := os.MkdirAll(filepath.Dir(grafts), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(grafts, []byte(git("rev-parse", "HEAD")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := git("--no-replace-objects", "rev-list", "--count", "HEAD"); got != "1" {
		t.Fatalf("positive control: a plain read through the graft counts %s commits, want 1", got)
	}
	out, err := historyGit(root, "rev-list", "--count", "HEAD").Output()
	if err != nil {
		t.Fatalf("historyGit rev-list: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "2" {
		t.Errorf("historyGit counts %s commits through a runner-local graft, want 2", got)
	}
}

// TestVflipLintAmbiguousHeader is the lower-layer pair for an ambiguous
// author header. The verb treats it as could-not-check (TestVflipAmbiguousAuthor);
// the Evidence-actor lint must not: with the verb bypassed, a worker's hand
// flip that also adds an Evidence line in a commit written with a non-UTF-8
// commit encoding (an ordinary git setting) is still a PROBLEM, never a
// could-not-check NOTICE with the row skipped.
func TestVflipLintAmbiguousHeader(t *testing.T) {
	o := vfDefaults()
	o.author = vfMailWorker
	root, readme := vfFixture(t, o)
	vfAppend(t, root, "\n\nworker note")
	raw, _ := os.ReadFile(readme)
	flipped := strings.Replace(string(raw), "| implemented | — |", "| verified | "+vfStamp+" |", 1)
	if err := os.WriteFile(readme, []byte(flipped), 0o644); err != nil {
		t.Fatal(err)
	}
	vfGit(t, root, vfMailWorker, "add", "-A")
	vfGit(t, root, vfMailWorker, "-c", "i18n.commitEncoding=ISO-8859-1", "commit", "-q", "-m", "flip")
	if out, err := vfGitCommand(root, "cat-file", "commit", "HEAD").Output(); err != nil || !strings.Contains(string(out), "\nencoding ISO-8859-1\n") {
		t.Fatalf("positive control: the flip commit must carry a non-UTF-8 encoding header (err %v)\n%s", err, out)
	}
	if _, err := rawCommitAuthor(root, vfRev(t, root, "HEAD")); err == nil {
		t.Fatal("positive control: the verb's reader must refuse this header")
	}
	withBaseClosures(t, map[string]bool{}, true)
	streams, _, err := loadStreams(root)
	if err != nil {
		t.Fatal(err)
	}
	problems, notices := evidenceActorGate(root, streams)
	if len(problems) != 1 || !strings.Contains(problems[0], "vf/01") {
		t.Fatalf("lint problems = %v (notices %v), want one naming vf/01", problems, notices)
	}
	for _, n := range notices {
		if strings.Contains(n, "could not read git blame") || strings.Contains(n, "ambiguous") {
			t.Errorf("an ambiguous header must not become a could-not-check notice: %s", n)
		}
	}
}

// vfLenientCalls lists, per calling function, the literal third argument of
// every blameRawLines call in src.
func vfLenientCalls(t *testing.T, fset *token.FileSet, file string, src any) map[string][]string {
	t.Helper()
	f, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "blameRawLines" {
				arg := "?"
				if len(call.Args) == 3 {
					if lit, ok := call.Args[2].(*ast.Ident); ok {
						arg = lit.Name
					}
				}
				out[fn.Name.Name] = append(out[fn.Name.Name], arg)
			}
			return true
		})
	}
	return out
}

// TestVflipLenientReaderCallers is the class guard for lint-lower-layer-downgrade:
// the only non-test caller that may read an ambiguous author header as an
// unbacked identity is the Evidence-actor lint's reader, and it must; every
// other caller (the verb) must refuse. A new caller, or a flipped literal,
// fails here. The planted sources are the positive control.
func TestVflipLenientReaderCallers(t *testing.T) {
	fset := token.NewFileSet()
	plant := "package main\nfunc plantedLint() { blameRawLines(\"\", \"\", false) }\nfunc plantedVerb() { blameRawLines(\"\", \"\", true) }\n"
	got := vfLenientCalls(t, fset, "plant.go", plant)
	if len(got["plantedLint"]) != 1 || got["plantedLint"][0] != "false" || got["plantedVerb"][0] != "true" {
		t.Fatalf("positive control: calls = %v", got)
	}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no package sources found (err=%v)", err)
	}
	seenLint := false
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		for caller, args := range vfLenientCalls(t, fset, f, nil) {
			for _, a := range args {
				switch {
				case caller == "blameEvidenceAuthors" && a == "true":
					seenLint = true
				default:
					if a != "false" || caller == "blameEvidenceAuthors" {
						t.Errorf("%s: %s calls blameRawLines(..., %s): only the lint reader may be lenient (and it must be); the verb refuses an ambiguous header", f, caller, a)
					}
				}
			}
		}
	}
	if !seenLint {
		t.Error("blameEvidenceAuthors must read an ambiguous author header as unbacked (blameRawLines ..., true), or the lint downgrades a PROBLEM to a notice")
	}
}
