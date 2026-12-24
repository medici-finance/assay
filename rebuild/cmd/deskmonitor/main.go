// deskmonitor polls open issues or open changes and prints what is new since its last run.
package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func main() {
	kit.Main(kit.Command{Name: "deskmonitor", NoStartup: true, NoGuard: true, Report: kit.PrintError, Run: run})
}

func run(args []string) error {
	os.Unsetenv("GH_TOKEN") // it reads as this session's App or as a token file, never as whoever started it
	os.Unsetenv("GITHUB_TOKEN")
	kit.SetToolClass(kit.ClassForTool(false))
	if !kit.CheckVerbActivation(os.Stderr) {
		return kit.Exit(kit.ExitUnverifiable)
	}
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return kit.Exit(1)
	}
	verb, args := args[0], args[1:]
	help := len(args) > 0 && (args[0] == "-h" || args[0] == "--help")
	var err error
	switch verb {
	case "inbound":
		if help {
			fmt.Print(inboundUsage)
			return nil
		}
		err = inbound(args)
	case "pr":
		if help {
			fmt.Print(prUsage)
			return nil
		}
		if len(args) == 0 || args[0] != "--from-review" {
			kit.EchoEffectiveConfig(os.Stderr)
		}
		err = changes(args)
	case "-h", "--help", "help":
		fmt.Print(usage)
	case "--version", "version":
		fmt.Println(kit.VersionLine("deskmonitor"))
	default:
		fmt.Fprintf(os.Stderr, "deskmonitor: unknown poller %q\n\n%s", verb, usage)
		return kit.Exit(1)
	}
	if err == nil || errors.Is(err, errDegraded) {
		return err
	}
	fmt.Fprintf(os.Stderr, "deskmonitor %s: %s\n", verb, diagnostic(err))
	return kit.Exit(1)
}

// errDegraded ends a run in which some repository could not be read, after its line has been printed.
var errDegraded = kit.Exit(2)

type precondition string

func (p precondition) Error() string { return string(p) }

func refuse(format string, a ...any) error { return precondition(fmt.Sprintf(format, a...)) }

func diagnostic(err error) string {
	var p precondition
	if errors.As(err, &p) {
		return strings.ReplaceAll(string(p), "\n", " ")
	}
	return strings.ReplaceAll(strings.ReplaceAll(err.Error(), "\r", ""), "\n", " ")
}

type knob struct {
	env, name string
	value     *int // holds the default
}

func readKnobs(knobs ...knob) error {
	for _, k := range knobs {
		raw := os.Getenv(k.env)
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || strings.Trim(raw, "0123456789") != "" {
			return refuse("%s must be a non-negative integer, got '%s'", k.name, raw)
		}
		*k.value = n
	}
	return nil
}

const noRepos = "no repos to query (no repo args, no ./.assay/repos.txt, and no "

var repoSlug = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// repositories come from the arguments, else from .assay/repos.txt, else from the checkout's origin.
func repositories(args []string) (repos []string, err error) {
	file := filepath.Join(".", ".assay", "repos.txt")
	var raw []string
	if st, err := os.Stat(file); len(args) > 0 {
		raw = strings.Split(strings.Join(args, "\n"), "\n")
	} else if err == nil && st.Mode().IsRegular() {
		b, _ := os.ReadFile(file)
		raw = slices.DeleteFunc(strings.Split(string(b), "\n"), regexp.MustCompile(`^[[:space:]]*(#|$)`).MatchString)
	} else {
		raw = strings.Split(origin(), "\n")
	}
	for _, r := range raw {
		if strings.TrimSpace(r) != "" {
			repos = append(repos, r)
		}
	}
	if len(repos) == 0 {
		fmt.Println("MONITOR-DEGRADED: " + noRepos + "usable git origin remote)")
		return nil, refuse(noRepos + "git origin remote found)")
	}
	for _, r := range repos {
		if !repoSlug.MatchString(r) {
			err := refuse("invalid repo '%s' (expected owner/name)", withoutUser(r))
			fmt.Printf("MONITOR-DEGRADED: %s\n", diagnostic(err))
			return nil, err
		}
	}
	return repos, nil
}

var (
	originURL = regexp.MustCompile(`(?s)^(?:https|http|git|ssh|git\+ssh)://(?:[^/@]*@)?github\.com(?::[0-9]+)?/(.*)$`)
	originSCP = regexp.MustCompile(`(?s)^(?:[^/@:]*@)?github\.com:(.*)$`)
	scheme    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)
)

func withoutUser(url string) string {
	if at := strings.LastIndex(url, "@"); at >= 0 {
		return scheme.FindString(url) + url[at+1:]
	}
	return url
}

func origin() string {
	out, err := exec.Command("git", "remote", "get-url", "origin").Output()
	if err != nil {
		return ""
	}
	u := strings.TrimRight(string(out), "\r\n")
	if m := originURL.FindStringSubmatch(u); m != nil {
		u = m[1]
	} else if m := originSCP.FindStringSubmatch(u); m != nil {
		u = m[1]
	}
	return strings.TrimSuffix(strings.TrimRight(u, "/"), ".git")
}

var tokenFile = regexp.MustCompile(`^([A-Za-z0-9._-]+)=(.+)$`)

// tokenFiles takes --token-file OWNER=PATH out of the arguments and reads the token of each owner.
func tokenFiles(args []string) (tokens map[string]string, rest []string, err error) {
	files := map[string]string{}
	for i := 0; i < len(args); i++ {
		if args[i] != "--token-file" {
			rest = append(rest, args[i])
			continue
		}
		if i++; i >= len(args) || args[i] == "" {
			return nil, nil, refuse("--token-file needs a value (OWNER=PATH)")
		}
		m := tokenFile.FindStringSubmatch(args[i])
		if m == nil {
			return nil, nil, refuse("--token-file '%s' — expected OWNER=PATH (an installation token belongs to one owner's installation)", args[i])
		}
		owner := strings.ToLower(m[1])
		if files[owner] != "" {
			return nil, nil, refuse("--token-file for owner '%s' given twice", owner)
		}
		files[owner] = m[2]
	}
	tokens = map[string]string{}
	for _, owner := range slices.Sorted(maps.Keys(files)) {
		if tokens[owner], err = readToken(owner, files[owner]); err != nil {
			return nil, nil, err
		}
	}
	return tokens, rest, nil
}

func readToken(owner, path string) (string, error) {
	target, fi, err := cred.Lstat(path, false)
	if errors.Is(err, os.ErrNotExist) {
		return "", refuse("cannot read --token-file %s for owner '%s' (no such file)", path, owner)
	} else if err != nil {
		return "", refuse("--token-file %s is group/world accessible or not a plain file; it must be 0600 (%v)", path, err)
	}
	if !fi.Mode().IsRegular() {
		return "", refuse("--token-file %s is not a regular file", path)
	}
	if err := cred.OwnerOnly(target, fi); err != nil {
		return "", refuse("--token-file %s is group/world accessible; it must be 0600 (%v)", path, err)
	}
	b, err := os.ReadFile(target)
	if err != nil {
		return "", refuse("cannot read --token-file %s", path)
	}
	token := strings.Join(strings.Fields(string(b)), "")
	if token == "" {
		return "", refuse("--token-file %s is empty", path)
	}
	return token, nil
}

// reader opens one repository, with its owner's token file when one was given.
func reader(slug string, tokens map[string]string) (forge.Forge, error) {
	repo := forge.RepoOf(slug)
	owner := strings.ToLower(repo.Owner)
	role := "token-file"
	if _, given := tokens[owner]; !given {
		var err error
		if role, _, err = cred.SessionRole("deskmonitor"); err != nil {
			return nil, kit.Unverifiable("no --token-file for owner '"+owner+"' and no App role resolvable for this session — deskmonitor "+
				"reads as an explicit token file or this session's minted App token, never an inherited GH_TOKEN or an ambient gh identity", err)
		}
	}
	forge.Minter = func(role string, repo forge.Repo) (string, error) {
		if token, given := tokens[strings.ToLower(repo.Owner)]; given {
			return token, nil
		}
		token, _, err := cred.RoleToken(role, repo.Slug())
		return token, err
	}
	f, _, err := forge.Open(repo, role)
	return f, err
}

func rateLimited(err error) bool {
	var api *forge.APIError
	var desk *kit.DeskError
	if errors.As(err, &api) {
		return forge.RateLimited(err)
	}
	if !errors.As(err, &desk) || desk.Err != nil {
		return false
	}
	text, ok := strings.CutPrefix(desk.Msg, "review-queue GraphQL error: ")
	return ok && forge.RateLimitText.MatchString(text)
}

func pause(seconds int) { time.Sleep(time.Duration(seconds) * time.Second) }
