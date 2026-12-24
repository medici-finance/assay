// deskadvisory runs a repository's check list over the private fork that holds an advisory's fix.
package main

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

//go:embed checkdefs
var checkdefs embed.FS

func main() {
	kit.Main(kit.Command{Name: "deskadvisory", Usage: usage, Run: run, Report: kit.PrintError})
}

func run(args []string) error {
	if args[0] != "check" {
		fmt.Fprintf(os.Stderr, "deskadvisory: unknown subcommand %q\n\n%s\n", args[0], usage)
		return kit.Exit(kit.ExitRefused)
	}
	return kit.Named("deskadvisory", func(args []string) error {
		if len(args) != 2 {
			return kit.Refused("usage: deskadvisory check <base-repo> <ghsa-id>")
		}
		return check(args[0], args[1])
	})(args[1:])
}

func check(repo, id string) error {
	if !kit.IsAllowedRepo(repo) {
		return kit.Refusedf("refused: %s is not in the desk-tools repo set", repo)
	}
	fork, err := privateFork(repo, id)
	if err != nil {
		return kit.Refused(err.Error())
	}
	sha, err := forkHead(fork)
	if err != nil {
		return kit.Unverifiable("cannot resolve fork head", err)
	}
	checks, err := loadChecks(repo)
	if err != nil {
		return kit.Unverifiable("cannot load check list", err)
	}
	dir, err := fetchFork(fork, sha)
	if err != nil {
		return kit.Unverifiable("cannot fetch advisory tree", err)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "deskadvisory: warning: cannot clean up temp dir %s: %v\n", dir, err)
		}
	}()
	coverage, err := runChecks(checks, dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "deskadvisory: FAIL %s @ %s\n", id, sha)
		return kit.Unverifiable("checks failed", err)
	}
	fmt.Printf("deskadvisory: PASS %s @ %s -- %s\n", id, sha, coverage)
	return nil
}

// token is the caller's own: advisories are read as the person at the gate, not as an App.
func token() (string, error) {
	if t := cmp.Or(os.Getenv("GH_TOKEN"), os.Getenv("GITHUB_TOKEN")); t != "" {
		return t, nil
	}
	out, err := exec.Command("gh", "auth", "token").Output()
	if err != nil {
		return "", fmt.Errorf("no GH_TOKEN, GITHUB_TOKEN, or gh auth token available: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func get(path string) ([]byte, error) {
	t, err := token()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("GET", forge.GitHubAPI+"/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+t)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	what := "GitHub API " + path
	body, err := forge.ReadBody(resp.Body, what)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s: read response: %w", what, err)
	case resp.StatusCode >= 400:
		return nil, fmt.Errorf("%s returned %d: %s", what, resp.StatusCode, body)
	case len(bytes.TrimSpace(body)) == 0:
		return nil, fmt.Errorf("%s returned %d with an empty body", what, resp.StatusCode)
	}
	return body, nil
}

func getJSON(path string, out any, unread, unparsed string) error {
	body, err := get(path)
	if err != nil {
		return fmt.Errorf("%s: %w", unread, err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%s: %w", unparsed, err)
	}
	return nil
}

// These types and their tags show in the error for a malformed answer.
type (
	advisoryResponse struct {
		State string `json:"state"`
		Fork  struct {
			FullName string `json:"full_name"`
		} `json:"private_fork"`
	}
	repoResponse struct {
		Private bool   `json:"private"`
		Branch  string `json:"default_branch"`
	}
	branchResponse struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
)

func privateFork(repo, id string) (string, error) {
	var advisory advisoryResponse
	err := getJSON("repos/"+repo+"/security-advisories/"+id, &advisory, "cannot fetch advisory", "cannot parse advisory response")
	if err != nil {
		if strings.Contains(err.Error(), "returned 404") {
			err = errors.New("advisory could not be resolved or access was denied")
		}
		return "", err
	}
	switch advisory.State {
	case "", "draft", "triage":
	default:
		return "", fmt.Errorf("advisory %s is in state %q; a temporary private fork exists only "+
			"while an advisory is draft or triage -- there is nothing to check at this state", id, advisory.State)
	}
	if advisory.Fork.FullName == "" {
		return "", fmt.Errorf("advisory %s has no private fork", id)
	}
	return advisory.Fork.FullName, nil
}

func forkHead(fork string) (string, error) {
	var repo repoResponse
	if err := getJSON("repos/"+fork, &repo, "cannot fetch fork repo info", "cannot parse fork repo info"); err != nil {
		return "", err
	}
	if !repo.Private {
		return "", fmt.Errorf("fork %s is not private", fork)
	}
	var branch branchResponse
	if err := getJSON("repos/"+fork+"/branches/"+repo.Branch, &branch, "cannot resolve fork head SHA", "cannot parse fork branch info"); err != nil {
		return "", err
	}
	if branch.Commit.SHA == "" {
		return "", fmt.Errorf("fork %s has no commit SHA on branch %s", fork, repo.Branch)
	}
	return branch.Commit.SHA, nil
}

func fetchFork(fork, sha string) (string, error) {
	t, err := token()
	if err != nil {
		return "", fmt.Errorf("cannot resolve credential for fetch: %w", err)
	}
	dir, err := os.MkdirTemp("", "deskadvisory-*")
	if err != nil {
		return "", fmt.Errorf("cannot create temp directory: %w", err)
	}
	if err := (git.Remote{URL: "https://github.com/" + fork + ".git", Token: t}).FetchTree("+refs/heads/*:refs/remotes/tpf/*", sha, dir); err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("cannot fetch from fork: %w", err)
	}
	return dir, nil
}

// loadChecks reads the list from the repository, never from the fork, else the one built in.
func loadChecks(repo string) ([]checkSpec, error) {
	var file struct{ Content, Encoding string }
	if err := getJSON("repos/"+repo+"/contents/.deskadvisory.json", &file, "", ""); err == nil && file.Encoding == "base64" {
		clean := strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(file.Content)
		if raw, err := base64.StdEncoding.DecodeString(clean); err == nil {
			return parseChecks(raw)
		}
	}
	path := "checkdefs/" + repo + ".json"
	raw, err := checkdefs.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("no check list found: .deskadvisory.json not in base repo %s, and %s not found in this repo", repo, path)
	}
	return parseChecks(raw)
}
