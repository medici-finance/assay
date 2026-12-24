package outcome

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const badJSON = "refused: invalid --outcome-record JSON: "

// CheckKeys refuses a record that names a key twice, in any letter case.
func CheckKeys(raw []byte) error {
	return checkKeys(json.NewDecoder(bytes.NewReader(bytes.TrimSpace(raw))))
}

func checkKeys(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err == io.EOF {
		return nil
	}
	if err != nil {
		return kit.Refused(badJSON + err.Error())
	}
	d, nested := tok.(json.Delim)
	if !nested {
		return nil
	}
	var seen []string
	for dec.More() {
		if d == '{' {
			tok, err := dec.Token()
			if err != nil {
				return kit.Refused(badJSON + err.Error())
			}
			key, _ := tok.(string)
			if i := slices.IndexFunc(seen, func(s string) bool { return strings.EqualFold(s, key) }); i < 0 {
				seen = append(seen, key)
			} else if seen[i] == key {
				return kit.Refusedf("refused: duplicate key %q in --outcome-record (a record names each key once)", key)
			} else {
				return kit.Refusedf("refused: keys %q and %q in --outcome-record differ only in letter case", seen[i], key)
			}
		}
		if err := checkKeys(dec); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return kit.Refused(badJSON + err.Error())
	}
	return nil
}

// Landing is what a failed or held record is completed from. SourceRepo and Source are set when the deliverable is in
// another repository than the brief.
type Landing struct {
	Repo, SourceRepo, Source string
	Siblings                 map[string]string // the commit bound for each further repository
	BriefPath                string
	Brief                    []byte // as it lands
	ToolVersion              string
}

// Build completes a failed or held record into a receipt that wakes when one of its inputs changes. tree is the
// repository at the record's commit. Any other record comes back as it is.
func Build(raw []byte, in Landing, tree Tree) ([]byte, error) {
	line := bytes.TrimSpace(raw)
	var r Receipt
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(line, &r); err != nil {
		return nil, kit.Refused("refused: invalid verify-outcome record JSON: " + kit.OldNames(err, "outcome.", "deskkit.", "Receipt", "WakeReceipt").Error())
	}
	if !r.FailedOrHeld() {
		return slices.Clone(line), nil
	}
	if err := json.Unmarshal(line, &fields); err != nil {
		return nil, kit.Refused("refused: invalid verify-outcome record JSON: " + err.Error())
	}
	if err := r.CheckBlocker(); err != nil {
		return nil, err
	}
	sha := strings.TrimSpace(r.SHA)
	switch {
	case sha == "":
		return nil, kit.Refused("refused: sha is empty — the receipt's inputs are read at the record's sha")
	case strings.TrimSpace(in.BriefPath) == "" || len(in.Brief) == 0:
		return nil, kit.Refused("refused: brief — the brief as it lands is required to hash its revision")
	case strings.TrimSpace(in.ToolVersion) == "":
		return nil, kit.Refused("refused: tool_version is empty")
	case tree == nil:
		return nil, kit.Unverifiable("could-not-check: no reader for the tree at "+sha, nil)
	}
	inputs, err := in.inputs(tree, sha)
	if err != nil {
		return nil, err
	}
	id := kit.Sha256Hex([]byte(strings.Join([]string{r.Brief, sha, r.TS, r.Outcome, r.BlockerKind, r.BlockerRef}, "\x00")))
	stamp := map[string]any{"wake_schema": ReceiptSchema, "receipt_id": "vw1-" + id[:16], "inputs": inputs,
		"tool_version": in.ToolVersion, "wake_predicate": WakeInputChanged}
	if strings.TrimSpace(r.Repo) == "" && strings.TrimSpace(in.Repo) != "" {
		stamp["repo"] = strings.TrimSpace(in.Repo)
	}
	for k, v := range stamp {
		if fields[k], err = json.Marshal(v); err != nil {
			return nil, err
		}
	}
	return json.Marshal(fields)
}

func isCommit(s string) bool { _, err := hex.DecodeString(s); return err == nil && len(s) == 40 }

// inputs digests what the brief declares. A declared directory counts as one input unless it holds the brief itself.
func (in Landing) inputs(tree Tree, sha string) (map[string]string, error) {
	unread := func(f string, err error) error {
		return kit.Unverifiable("could-not-check: inputs — cannot read "+f+" at "+sha, err)
	}
	brief, err := tree.Read(in.BriefPath)
	if err != nil {
		return nil, unread(in.BriefPath, err)
	}
	local, siblings, err := Declared(string(brief))
	if err != nil {
		return nil, err
	}
	scope, err := Resolve(local, tree)
	if err != nil {
		return nil, err
	}
	digests := map[string]string{}
	digest := func(f string) (string, error) {
		if digests[f] == "" {
			b, err := tree.Read(f)
			if err != nil {
				return "", unread(f, err)
			}
			digests[f] = kit.Sha256Hex(b)
		}
		return digests[f], nil
	}
	inputs, folded := scope.Shapes, map[string]bool{}
	for _, dir := range kit.SortedKeys(scope.Dirs) {
		if slices.Contains(scope.Dirs[dir], in.BriefPath) {
			continue
		}
		if inputs[KeyFile+dir+"/"], err = DirDigest(scope.Dirs[dir], digest); err != nil {
			return nil, err
		}
		for _, f := range scope.Dirs[dir] {
			folded[f] = true
		}
	}
	for _, f := range scope.Files {
		if !folded[f] {
			if inputs[KeyFile+f], err = digest(f); err != nil {
				return nil, err
			}
		}
	}
	inputs[KeyFile+in.BriefPath] = kit.Sha256Hex(in.Brief)
	inputs[KeyBrief+in.BriefPath] = BriefDigest(in.Brief)
	inputs[KeyTool] = in.ToolVersion
	crossRepo := in.SourceRepo != "" || in.Source != ""
	if crossRepo {
		if !kit.IsAllowedRepo(in.SourceRepo) || !isCommit(in.Source) || strings.EqualFold(in.SourceRepo, in.Repo) {
			return nil, kit.Refused("incomplete cross-repository outcome source")
		}
		inputs[KeySource+in.SourceRepo] = in.Source
	}
	for _, repo := range kit.SortedKeys(in.Siblings) {
		commit := in.Siblings[repo]
		if !kit.IsAllowedRepo(repo) || !isCommit(commit) || in.SourceRepo == "" || strings.EqualFold(repo, in.Repo) ||
			strings.EqualFold(repo, in.SourceRepo) || !slices.ContainsFunc(siblings, func(d string) bool { return NamesRepo(d, repo) }) {
			return nil, kit.Refused("incomplete cross-repository sibling source " + repo)
		}
		inputs[KeySource+repo] = commit
	}
	if !crossRepo && len(in.Siblings) == 0 {
		for _, decl := range siblings {
			inputs[KeyDeclared+decl] = Unbound
		}
	}
	return inputs, CheckSiblings(siblings, inputs)
}

// BriefDigest digests a brief without its Evidence section, which verifying it changes.
func BriefDigest(brief []byte) string {
	return kit.Sha256Hex([]byte(briefdoc.WithoutSection(string(brief), "Evidence")))
}
