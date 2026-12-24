package board

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A brief is claimed by a branch on origin that carries its name.

const claimTimeoutEnv = "STATUSGEN_REMOTE_TIMEOUT"

var (
	claimBranchRes = []*regexp.Regexp{
		regexp.MustCompile(`^(?:fix|feature|feat|docs|chore)/([a-z][a-z0-9]*(?:-[a-z0-9]+)*)-(\d{2}[a-z]?)(?:-.+)?$`),
		regexp.MustCompile(`^([a-z][a-z0-9]*(?:-[a-z0-9]+)*)/brief-(\d{2}[a-z]?)(?:-.+)?$`),
	}
	issueBranchRe = regexp.MustCompile(`^(?:fix|feature|feat|docs|chore)/issue-(\d+)(?:-.+)?$`)
)

// claims is what is known of the briefs already claimed by a branch on origin.
type claims struct {
	known           bool
	held            map[string]bool
	reason, decayed string // why nothing is known; why dead claims are still counted
}

func (c claims) why() string {
	if r := strings.TrimSpace(c.reason); r != "" {
		return r
	}
	return "the remote branch list was never read"
}

// claims reads origin's branches, which a lint does only when told to.
func (v *View) claims() claims { return once(v, "claims", v.readClaims) }

func (v *View) readClaims() claims {
	if v.Mode == "lint" && !v.Forge {
		return claims{reason: "could-not-check: --lint ran offline (no --forge), so origin's branch heads were not read (`git ls-remote`) and dead claims were not decayed; pass --forge to read them"}
	}
	branches, err := v.originBranches()
	if err != nil {
		return claims{reason: err.Error()}
	}
	c := claims{known: true, held: map[string]bool{}}
	if len(branches) > 0 {
		branches, c.decayed = v.live(branches)
	}
	for _, b := range branches {
		v.issueClaims(b, c.held)
		for _, re := range claimBranchRes {
			if m := re.FindStringSubmatch(b); m != nil {
				if s := v.streamNamed(m[1]); s != nil {
					c.held[s.Name+"/"+m[2]] = true
				}
				break
			}
		}
	}
	return c
}

// streamNamed finds a stream by name, or by the start of its name when only one has it.
func (v *View) streamNamed(token string) (found *Stream) {
	for _, s := range v.streams {
		if s.Name == token {
			return s
		}
	}
	for _, s := range v.streams {
		if strings.HasPrefix(s.Name, token+"-") {
			if found != nil {
				return nil
			}
			found = s
		}
	}
	return found
}

func (v *View) originBranches() (branches []string, err error) {
	limit := 10 * time.Second
	if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv(claimTimeoutEnv))); err == nil && d > 0 {
		limit = d
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", v.root, "ls-remote", "--heads", "origin")
	asRole, repo := v.RoleClaims || os.Getenv("DESK_LOOP") != "", ""
	if asRole {
		if _, repo = splitRemote(v.git.line("remote", "get-url", "origin")); repo == "" {
			return nil, errors.New("cannot identify repository for role claim read")
		}
		cmd = exec.CommandContext(ctx, "deskgit", "heads", "--repo", repo)
		cmd.Dir = v.root
	}
	killWithChildren(cmd)
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if asRole {
		if ctx.Err() != nil && err != nil {
			return nil, fmt.Errorf("role claim read timed out after %s", limit)
		}
		if err != nil {
			return nil, fmt.Errorf("deskgit heads: %v: %s", err, strings.TrimSpace(stderr.String()))
		}
		return advertised(stdout.Bytes(), repo)
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("`git ls-remote --heads origin` timed out after %s (raise with %s)", limit, claimTimeoutEnv)
		}
		for l := range strings.SplitSeq(stderr.String(), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				return nil, fmt.Errorf("`git ls-remote --heads origin` failed: %s", l)
			}
		}
		return nil, fmt.Errorf("`git ls-remote --heads origin` failed: %v", err)
	}
	for l := range strings.SplitSeq(stdout.String(), "\n") {
		if f := strings.Fields(l); len(f) == 2 {
			branches = append(branches, strings.TrimPrefix(f[1], "refs/heads/"))
		}
	}
	return branches, nil
}

// advertised are the branches of a complete answer from deskgit; anything less must not read as no claims.
func advertised(raw []byte, repo string) (branches []string, err error) {
	type HeadsEnvelope struct {
		Schema   int      `json:"schema"`
		Repo     string   `json:"repo"`
		Complete bool     `json:"complete"`
		Heads    []string `json:"heads"`
	}
	var a HeadsEnvelope
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("cannot parse branch advertisement: %w", oldNames(err))
	}
	if a.Schema != 1 || a.Repo != repo || !a.Complete || a.Heads == nil {
		return nil, errors.New("branch advertisement is incomplete or does not match the requested repository/schema")
	}
	for _, head := range a.Heads {
		b, ok := strings.CutPrefix(head, "refs/heads/")
		if !ok || b == "" || slices.Contains(branches, b) {
			return nil, errors.New("invalid or repeated branch in advertisement")
		}
		branches = append(branches, b)
	}
	return branches, nil
}
