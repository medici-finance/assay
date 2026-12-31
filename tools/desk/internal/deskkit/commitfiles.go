package deskkit

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

// commitfiles.go — files at exact commits, many to a request.
//
// ReadFile costs GitHub two requests a file, and the message of the commit that carries it one
// more. A planner that reads one record from each of many changes knows them all beforehand, so it
// can ask for them together. An answer counts only when it proves itself: a regular file, whole,
// whose bytes hash to the object id the commit names. Whatever does not is simply not in the
// answer, and its reader asks for it by itself.

// CommitPath is one file in one commit, by the full commit id.
type CommitPath struct{ Commit, Path string }

// CommitFile is a regular file and the message of the commit it was read in.
type CommitFile struct {
	Content []byte
	Message string
}

const (
	commitFilesPage = 20
	// commitFileMax is the longest file taken here; the forge cuts longer texts off itself.
	commitFileMax = 512 << 10
)

var ghCommitFilesQuery = func() string {
	var vars, fields strings.Builder
	for i := range commitFilesPage {
		fmt.Fprintf(&vars, ",$c%d:GitObjectID!,$p%d:String!,$use%d:Boolean!", i, i, i)
		fmt.Fprintf(&fields, "a%d:object(oid:$c%d)@include(if:$use%d){...on Commit{oid message file(path:$p%d){mode object{...on Blob{oid isBinary isTruncated text}}}}} ", i, i, i, i)
	}
	return `query($owner:String!,$name:String!` + vars.String() + `){repository(owner:$owner,name:$name){` + fields.String() + `}}`
}()

// ReadCommitFiles reads the given files from a checkout on this machine or, on GitHub, together.
// A file that is not in the answer says nothing about the commit: read it with ReadFile.
func ReadCommitFiles(f Forge, repo ForgeRepo, asked []CommitPath) map[CommitPath]CommitFile {
	out := map[CommitPath]CommitFile{}
	seen := map[CommitPath]bool{}
	var rest []CommitPath
	for _, a := range asked {
		if seen[a] || !immutableCommitRef(a.Commit) || a.Path == "" {
			continue
		}
		seen[a] = true
		if got, ok := LocalCommitFile(repo, a); ok {
			out[a] = got
		} else {
			rest = append(rest, a)
		}
	}
	g := githubPlanningBatchForge(f)
	// One file saves too little to be worth an answer that may not count.
	if g == nil || len(rest) < 2 || !ValidRepoSlug(repo.Slug()) || g.onlyRepo != "" && !strings.EqualFold(repo.Slug(), g.onlyRepo) {
		return out
	}
	for len(rest) > 0 {
		page := rest[:min(commitFilesPage, len(rest))]
		rest = rest[len(page):]
		if g.commitFilesPage(repo, page, out) != nil {
			break // each reader meets the forge's answer itself
		}
	}
	return out
}

// LocalCommitFile is ReadCommitFiles for one file, from a checkout on this machine only.
func LocalCommitFile(repo ForgeRepo, a CommitPath) (CommitFile, bool) {
	if !immutableCommitRef(a.Commit) {
		return CommitFile{}, false
	}
	return fromLocalCheckout(repo, func(r *gitcore.Repo) (CommitFile, error) {
		content, err := r.VerifiedFile(a.Commit, a.Path, commitFileMax)
		if err != nil {
			return CommitFile{}, err
		}
		message, err := r.VerifiedMessage(a.Commit)
		return CommitFile{Content: content, Message: message}, err
	})
}

func (g *GitHubForge) commitFilesPage(repo ForgeRepo, page []CommitPath, out map[CommitPath]CommitFile) error {
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name}
	for i := range commitFilesPage {
		a := CommitPath{Commit: strings.Repeat("0", 40)}
		if i < len(page) {
			a = page[i]
		}
		vars[fmt.Sprintf("c%d", i)], vars[fmt.Sprintf("p%d", i)], vars[fmt.Sprintf("use%d", i)] = a.Commit, a.Path, i < len(page)
	}
	var w struct {
		Data struct {
			Repository map[string]*struct {
				OID     string  `json:"oid"`
				Message *string `json:"message"`
				File    *struct {
					Mode   int `json:"mode"`
					Object *struct {
						OID         string  `json:"oid"`
						IsBinary    *bool   `json:"isBinary"`
						IsTruncated bool    `json:"isTruncated"`
						Text        *string `json:"text"`
					} `json:"object"`
				} `json:"file"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": ghCommitFilesQuery, "variables": vars}, &w); err != nil {
		return err
	}
	for i, a := range page {
		c := w.Data.Repository[fmt.Sprintf("a%d", i)]
		if c == nil || c.OID != a.Commit || c.Message == nil || c.File == nil || c.File.Object == nil ||
			c.File.Mode != gitModeRegular && c.File.Mode != gitModeExecutable {
			continue
		}
		b := c.File.Object
		if b.Text == nil || b.IsTruncated || b.IsBinary == nil || *b.IsBinary || len(*b.Text) > commitFileMax || !gitBlobMatches(b.OID, []byte(*b.Text)) {
			continue
		}
		out[a] = CommitFile{Content: []byte(*b.Text), Message: *c.Message}
	}
	return nil
}
