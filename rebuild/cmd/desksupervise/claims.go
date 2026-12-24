package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-git/go-git/v5/plumbing"

	"github.com/medici-finance/assay/rebuild/internal/claimref"
	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const gitTimeout = 30 * time.Second

// claimRecord is one dispatched claim. Decoder errors show the names of this type and its fields.
type claimRecord struct {
	Ref          string `json:"ref,omitempty"`
	Version      string `json:"version,omitempty"`
	Key          string `json:"key"`
	Item         string `json:"item"`
	Owner        string `json:"owner"`
	Repo         string `json:"repo"`
	PR           int    `json:"pr,omitempty"`
	Branch       string `json:"branch"`
	Tier         string `json:"tier"`
	State        string `json:"state,omitempty"`
	ClaimedAt    string `json:"claimedAt,omitempty"`
	DispatchedAt string `json:"dispatchedAt"`

	Eligibility *eligibilityFixture `json:"eligibility,omitempty"`
}

type eligibilityFixture struct {
	ClaimHolder     string   `json:"claimHolder,omitempty"`
	ClaimReleased   bool     `json:"claimReleased,omitempty"`
	ClaimUnreadable bool     `json:"claimUnreadable,omitempty"`
	BoardStatus     string   `json:"boardStatus,omitempty"`
	BoardUnreadable bool     `json:"boardUnreadable,omitempty"`
	PRState         string   `json:"prState,omitempty"`
	PRDisposition   string   `json:"prDisposition,omitempty"`
	PRLabels        []string `json:"prLabels,omitempty"`
	PRUnreadable    bool     `json:"prUnreadable,omitempty"`
}

// readFixture decodes the file a --<name>-fixture flag names.
func readFixture(name, path, shape string, into any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return kit.Unverifiable("cannot read --"+name+"-fixture "+path, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return kit.Unverifiable("cannot parse --"+name+"-fixture "+path+" as a JSON "+shape, err)
	}
	return nil
}

func loadClaims(path string) (claims []claimRecord, err error) {
	if err := readFixture("claims", path, "array of claim records", &claims); err != nil {
		return nil, err
	}
	for i, c := range claims {
		if strings.TrimSpace(c.Key) == "" {
			return nil, kit.Unverifiable(fmt.Sprintf("--claims-fixture %s: claim %d has no key", path, i), nil)
		}
	}
	return claims, nil
}

func claimRemote(repo string) (git.Remote, error) {
	const what = "cannot list " + claimref.Prefix + "* on "
	if strings.TrimSpace(repo) == "" {
		return git.Remote{}, kit.Refused("refused: no repo to list " + claimref.Prefix + "* on — pass --repo OWNER/NAME")
	}
	role, _, err := cred.SessionRole("desksupervise")
	if err != nil {
		return git.Remote{}, kit.Unverifiable(what+repo+": no session token role to list as", err)
	}
	remote, _, err := forge.GitRemote(repo, role, "")
	if err != nil {
		return git.Remote{}, kit.Unverifiable(what+repo+": no authenticated forge endpoint", err)
	}
	return remote, nil
}

// branchRemote is where the branches of a repository are listed.
func branchRemote(repo string) (git.Remote, error) {
	role, _, err := cred.SessionRole("desksupervise")
	if err != nil {
		return git.Remote{}, err
	}
	remote, _, err := forge.GitRemote(repo, role, "")
	return remote, err
}

// liveClaims reads up to limit claims whose key comes after the given one; 0 reads all. next is the key to go on from.
func liveClaims(repo string, limit int, after string) (claims []claimRecord, next string, err error) {
	remote, err := claimRemote(repo)
	if err != nil {
		return nil, "", err
	}
	refs, err := remote.Refs()
	if err != nil {
		return nil, "", kit.Unverifiable("cannot list dispatch claims on "+repo, err)
	}
	refs = slices.DeleteFunc(refs, func(r *plumbing.Reference) bool {
		key, ok := strings.CutPrefix(r.Name().String(), claimref.Prefix)
		return !ok || key <= after || strings.HasSuffix(key, "^{}")
	})
	slices.SortFunc(refs, func(a, b *plumbing.Reference) int { return strings.Compare(a.Name().String(), b.Name().String()) })
	if limit > 0 && len(refs) > limit {
		refs = refs[:limit]
		next = strings.TrimPrefix(refs[limit-1].Name().String(), claimref.Prefix)
	}
	for _, ref := range refs {
		c, err := readClaim(remote, repo, ref)
		if err != nil {
			return nil, next, err
		}
		if c.State == "dispatched" {
			claims = append(claims, c)
		}
	}
	return claims, next, nil
}

func readClaim(remote git.Remote, repo string, ref *plumbing.Reference) (none claimRecord, err error) {
	name := ref.Name().String()
	key := strings.TrimPrefix(name, claimref.Prefix)
	if key == "" || strings.Contains(key, "/") {
		return none, kit.Unverifiable("malformed claim key held for inspection: "+name, nil)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	msg, when, err := remote.TagMessage(ctx, ref.Hash())
	if err != nil {
		return none, kit.Unverifiable("claim held for inspection: "+name+" at "+ref.Hash().String(), err)
	}
	f := strings.Fields(msg)
	malformed := kit.Unverifiable("malformed claim held for inspection: "+name, nil)
	if len(f) < 5 || f[0] != "dispatch-claim" || f[1] != key {
		return none, malformed
	}
	owner, ok1 := strings.CutPrefix(f[2], "owner=")
	state, ok2 := strings.CutPrefix(f[3], "state=")
	branch, ok3 := strings.CutPrefix(f[4], "branch=")
	if !ok1 || !ok2 || !ok3 {
		return none, malformed
	}
	if owner == "" || branch == "" || state != "claimed" && state != "dispatched" || when.IsZero() {
		return none, kit.Unverifiable("unverifiable claim held for inspection: "+name, nil)
	}
	c := claimRecord{Key: key, Item: key, Repo: repo, Owner: owner, Branch: branch, Tier: "cheap", State: state,
		DispatchedAt: stamp(when), Ref: name, Version: ref.Hash().String()}
	if t, err := workOf(key, repo); err == nil {
		c.Item, c.PR = t.item, t.pr
	}
	return c, nil
}

// work is what a claim is for: a brief, a change or an issue.
type work struct {
	item      string
	pr, issue int
}

var (
	streamName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	numberText = regexp.MustCompile(`^[0-9]+$`)
)

func workOf(key, repo string) (work, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return work{}, fmt.Errorf("invalid claim repository %q", repo)
	}
	rest, ok := strings.CutPrefix(key, kit.RepoShortLabel(repo)+"--")
	if !ok {
		if rest, ok = strings.CutPrefix(key, name+"--"); !ok {
			rest = ""
		}
	}
	parts := strings.Split(rest, "--")
	if s, ok := strings.CutPrefix(parts[0], "pr-"); ok {
		if n, err := strconv.Atoi(s); err == nil && n > 0 && claimref.CheckReviewKey(key, repo, n) == nil {
			return work{item: key, pr: n}, nil
		}
	}
	if s, ok := strings.CutPrefix(parts[0], "issue-"); ok && len(parts) == 1 {
		if n, err := strconv.Atoi(s); err == nil && n > 0 && numberText.MatchString(s) {
			return work{item: key, issue: n}, nil
		}
	} else if len(parts) == 2 && streamName.MatchString(parts[0]) && numberText.MatchString(parts[1]) {
		return work{item: parts[0] + "/" + parts[1]}, nil
	}
	return work{}, fmt.Errorf("claim %q has no recognized work-item mapping for %s", key, repo)
}

// release deletes a claim if it is still the one that was read.
func (c claimRecord) release() error {
	remote, err := claimRemote(c.Repo)
	if err != nil {
		return err
	}
	if c.Key == "" || strings.Contains(c.Key, "/") || c.Ref != claimref.Prefix+c.Key || !plumbing.IsHash(c.Version) || len(c.Version) != 40 ||
		plumbing.NewHash(c.Version).IsZero() {
		return fmt.Errorf("reclaim %s: missing or invalid assessed claim version; held", c.Key)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	rejected, err := remote.PushTag(ctx, plumbing.ReferenceName(c.Ref), plumbing.NewHash(c.Version), nil, nil)
	if err != nil {
		return fmt.Errorf("reclaim %s: could not conditionally release: %w", c.Key, err)
	}
	if rejected != "" {
		return blind("claim-release")
	}
	return nil
}
