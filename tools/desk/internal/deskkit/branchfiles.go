package deskkit

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// branchfiles.go — many text files of one branch in one request.

// branchFilesBatch is the most files that one query asks for.
const branchFilesBatch = 50

type branchFileReader interface {
	branchFiles(repo ForgeRepo, branch string, paths []string) map[string]*FileContent
}

// branchFilesQuery is one fixed text with a slot for every file, as itemBatchQuery is. The entry of
// a file in the tree says what kind it is, as ghFileEntryQuery asks for one.
var branchFilesQuery = func() string {
	var vars, fields strings.Builder
	for i := range branchFilesBatch {
		fmt.Fprintf(&vars, ",$p%d:String!,$use%d:Boolean!", i, i)
		fmt.Fprintf(&fields, "a%d:file(path:$p%d)@include(if:$use%d){...entry} ", i, i, i)
	}
	return `fragment entry on TreeEntry{mode oid object{__typename ...on Blob{isBinary isTruncated text}}} query($owner:String!,$name:String!,$rev:String!` + vars.String() +
		`){repository(owner:$owner,name:$name){object(expression:$rev){__typename ...on Commit{` + fields.String() + `}}}}`
}()

// BranchFiles reads the files that a shared query can tell for certain: ordinary files whose bytes
// are proven by the object id. What it holds is what ReadFile gives at branch. A path that is not in
// the answer is NOT absent: it says nothing, and the caller asks ReadFile about it.
func BranchFiles(f Forge, repo ForgeRepo, branch string, paths []string) map[string]*FileContent {
	paths = slices.Compact(slices.Sorted(slices.Values(paths)))
	if !CanBatchItems(f) || !ValidRepoSlug(repo.Slug()) || branch == "" || len(paths) == 0 {
		return nil
	}
	return f.(branchFileReader).branchFiles(repo, branch, paths)
}

func (o *outboundForge) branchFiles(repo ForgeRepo, branch string, paths []string) map[string]*FileContent {
	return BranchFiles(o.Forge, repo, branch, paths)
}

func (r *readOnlyForge) branchFiles(repo ForgeRepo, branch string, paths []string) map[string]*FileContent {
	return BranchFiles(r.inner, repo, branch, paths)
}

func (g *GitHubForge) branchFiles(repo ForgeRepo, branch string, paths []string) map[string]*FileContent {
	out := map[string]*FileContent{}
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return out
	}
	for chunk := range slices.Chunk(paths, branchFilesBatch) {
		vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "rev": "refs/heads/" + branch}
		for i := range branchFilesBatch {
			p := ""
			if i < len(chunk) {
				p = chunk[i]
			}
			vars[fmt.Sprintf("p%d", i)], vars[fmt.Sprintf("use%d", i)] = p, p != ""
		}
		var wire struct {
			Data struct {
				Repository struct {
					Object map[string]json.RawMessage
				}
			}
		}
		if g.doJSON(http.MethodPost, "/graphql", map[string]any{"query": branchFilesQuery, "variables": vars}, &wire) != nil {
			return out // the own reads say what is wrong
		}
		for i, p := range chunk {
			var e struct {
				Mode   int
				OID    string
				Object struct {
					Typename    string `json:"__typename"`
					IsBinary    *bool
					IsTruncated *bool
					Text        *string
				}
			}
			raw := wire.Data.Repository.Object[fmt.Sprintf("a%d", i)]
			if len(raw) == 0 || json.Unmarshal(raw, &e) != nil || e.Mode != gitModeRegular && e.Mode != gitModeExecutable {
				continue
			}
			b := e.Object
			if b.Typename != "Blob" || b.IsBinary == nil || *b.IsBinary || b.IsTruncated == nil || *b.IsTruncated || b.Text == nil || !gitBlobMatches(e.OID, []byte(*b.Text)) {
				continue
			}
			out[p] = &FileContent{Content: []byte(*b.Text), SHA: e.OID, Exists: true, Kind: FileKindRegular}
		}
	}
	return out
}

// DecisionBriefFiles reads ahead, in two requests, the files at branch that ReadDecisionBrief
// asks for when it is given each of bodies. The answer is BranchFiles', by path. branch is not
// asked for when no body needs a file.
func DecisionBriefFiles(f Forge, repo ForgeRepo, branch func() (string, error), bodies []string) map[string]*FileContent {
	type want struct{ readme, num string }
	wants := map[want]bool{}
	var readmes []string
	for _, body := range bodies {
		if readme, num, ok := decisionBriefReadme(body); ok {
			wants[want{readme, num}] = true
			readmes = append(readmes, readme)
		}
	}
	if len(wants) == 0 || !CanBatchItems(f) {
		return nil
	}
	ref, err := branch()
	if err != nil {
		return nil
	}
	out := BranchFiles(f, repo, ref, readmes)
	var files []string
	for w := range wants {
		if fc := out[w.readme]; fc != nil {
			if file := decisionBriefFile(w.readme, w.num, string(fc.Content)); file != "" {
				files = append(files, file)
			}
		}
	}
	maps.Copy(out, BranchFiles(f, repo, ref, files))
	return out
}
