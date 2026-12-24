package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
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

// claims reads origin's branches, which a lint never does.
func (v *View) claims() claims {
	if v.Mode == "lint" {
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
		if issueBranchRe.MatchString(b) {
			c.holdIssue(v, b)
		}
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

// holdIssue claims the placeholder briefs of an issue; placeholders are not rebuilt, so none may be there.
func (c claims) holdIssue(v *View, _ string) {
	if slices.ContainsFunc(v.streams, func(s *Stream) bool {
		return slices.ContainsFunc(s.Briefs, func(b Brief) bool { return b.Schema == placeholderV1 })
	}) {
		gap("claims of placeholder briefs")
	}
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
	if os.Getenv("DESK_LOOP") != "" {
		gap("branch claims read through a desk role")
	}
	limit := 10 * time.Second
	if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv(claimTimeoutEnv))); err == nil && d > 0 {
		limit = d
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", v.root, "ls-remote", "--heads", "origin")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so that a transport helper dies with git
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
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
