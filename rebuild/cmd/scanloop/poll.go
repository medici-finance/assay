package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	envMonitor  = "ASSAY_INBOUND_MONITOR"
	envStateDir = "INBOUND_MONITOR_STATE_DIR"
	oracle      = "inbound-monitor.sh"
)

// event is an issue that changed. The handoff fields are what its recorded judgment comes to.
type event struct {
	repo                    string
	number                  int
	at                      time.Time
	state, route, successor string
	seenBefore              bool // presented again from an earlier poll
}

func (e event) id() string { return fmt.Sprintf("%s#%d", e.repo, e.number) }

// report is what one poll said.
type report struct {
	events                                        []event
	bursts, degraded, unparsed, deferred, retired []string
	retire                                        func([]intakeObservation) error
}

func (r *report) blind() bool { return len(r.degraded) > 0 || len(r.bursts) > 0 }

func parseReport(out string) *report {
	r := &report{}
	for line := range strings.SplitSeq(out, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		key, rest, _ := strings.Cut(line, ":")
		rest = strings.TrimSpace(rest)
		e, ok := parseEvent(rest)
		switch {
		case !strings.Contains(line, ":"):
			r.unparsed = append(r.unparsed, line)
		case key == "MONITOR-ARMED":
		case key == "MONITOR-DEGRADED":
			r.degraded = append(r.degraded, rest)
		case key == "INBOUND-BURST":
			r.bursts = append(r.bursts, rest)
		case key == "INBOUND" && ok:
			r.events = append(r.events, e)
		default:
			r.unparsed = append(r.unparsed, line)
		}
	}
	return r
}

// parseEvent reads "owner/repo#N TIME ...". An unreadable time is left out.
func parseEvent(s string) (e event, ok bool) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return e, false
	}
	var number string
	e.repo, number, _ = strings.Cut(fields[0], "#")
	n, err := strconv.Atoi(number)
	if err != nil || n <= 0 || !strings.Contains(e.repo, "/") {
		return e, false
	}
	e.number = n
	if len(fields) > 1 {
		if t, err := time.Parse(time.RFC3339, fields[1]); err == nil {
			e.at = t.UTC()
		}
	}
	return e, true
}

// baselines says which repositories the poller has a baseline for: without one it is blind to a repository.
type baselines struct {
	dir                       string
	seeded, unseeded, foreign []string
}

func (b baselines) String() string {
	if len(b.seeded) == 0 {
		return "NOT ARMED (no repo has a baseline)"
	}
	return fmt.Sprintf("ARMED for %d/%d rostered repo(s)", len(b.seeded), len(b.seeded)+len(b.unseeded))
}

func stateFile(repo string) string { return strings.ReplaceAll(repo, "/", "__") + ".state" }

func readBaselines(dir string, scope []string) (b baselines, err error) {
	b.dir = dir
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return b, kit.Unverifiable("scanloop: cannot read the monitor state dir "+dir, err)
	}
	present := map[string]bool{}
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".state"); ok && !e.IsDir() {
			present[strings.ReplaceAll(name, "__", "/")] = true
		}
	}
	for _, repo := range scope {
		if present[repo] {
			b.seeded = append(b.seeded, repo)
		} else {
			b.unseeded = append(b.unseeded, repo)
		}
	}
	for repo := range present {
		if !slices.Contains(scope, repo) {
			b.foreign = append(b.foreign, repo)
		}
	}
	slices.Sort(b.seeded)
	slices.Sort(b.unseeded)
	slices.Sort(b.foreign)
	return b, nil
}

// poller is the deskmonitor verb at path or, when script is set, the older shell script run by the bash at path.
type poller struct{ script, path string }

func (p poller) String() string {
	if p.script != "" {
		return fmt.Sprintf("%s — PARITY MODE, the bash oracle via %s", p.script, p.path)
	}
	return "deskmonitor inbound — the desk verb at " + p.path
}

func findPoller(root, explicit string) (p poller, err error) {
	if strings.TrimSpace(explicit) == "" && strings.TrimSpace(os.Getenv(envMonitor)) == "" {
		if p.path, err = exec.LookPath("deskmonitor"); err != nil {
			return poller{}, kit.Unverifiable("scanloop: the inbound poller `deskmonitor inbound"+
				"` is not on PATH — the inbound surface is unreadable, which is COULD-NOT-CHECK, never an empty "+
				"queue. Install the desk-tools release (it ships deskmonitor beside scanloop), or arm the "+
				"parity oracle explicitly with --monitor <path to "+oracle+"> or "+envMonitor+".", err)
		}
		return p, nil
	}
	if p.script, err = findOracle(root, explicit); err != nil {
		return poller{}, err
	}
	if p.path, err = exec.LookPath("bash"); err != nil {
		return poller{}, kit.Unverifiable("scanloop: PARITY MODE (--monitor / "+envMonitor+") arms the "+
			"bash oracle "+p.script+", but no `bash` is on PATH — the inbound surface is unreadable, which is "+
			"COULD-NOT-CHECK. Drop --monitor and unset "+envMonitor+" to arm the `deskmonitor "+
			"inbound` verb, which needs no shell.", err)
	}
	return p, nil
}

// findOracle looks for the script where it was named, or else in root's plugin tree and in those of the checkouts beside it.
func findOracle(root, explicit string) (string, error) {
	var tried []string
	found := func(p string) bool {
		if p == "" {
			return false
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		tried = append(tried, p)
		st, err := os.Stat(p)
		return err == nil && !st.IsDir()
	}
	if strings.TrimSpace(explicit) != "" {
		if !found(explicit) {
			return "", kit.Refused("scanloop: --monitor " + explicit + " does not exist. " +
				"The poller is WRAPPED, never copied — point at the one the plugin tree ships.")
		}
		return tried[0], nil
	}
	inTree := filepath.Join("plugins", "assay", "scripts", oracle)
	places := []string{os.Getenv(envMonitor), filepath.Join(root, inTree)}
	if abs, err := filepath.Abs(root); err == nil {
		beside, _ := os.ReadDir(filepath.Dir(abs))
		for _, e := range beside {
			if p := filepath.Join(filepath.Dir(abs), e.Name()); e.IsDir() && p != abs {
				places = append(places, filepath.Join(p, inTree))
			}
		}
	}
	for _, p := range places {
		if found(p) {
			return tried[len(tried)-1], nil
		}
	}
	return "", kit.Unverifiable("scanloop: cannot locate "+oracle+
		" — the inbound surface is unreadable, which is COULD-NOT-CHECK, never an empty queue. "+
		"Searched: "+strings.Join(tried, ", ")+
		". Pass --monitor <path> or set "+envMonitor+".", nil)
}

// identity is how the poller reads each owner's repositories: the token files to hand it, and the owners whose credential
// was refused.
type identity struct {
	files   []string // OWNER=PATH
	refused []string
}

func findIdentity(scope []string, out io.Writer) (id identity) {
	lines, files := map[string]string{}, map[string]string{}
	role, _, roleErr := cred.SessionRole("scanloop")
	for _, repo := range scope {
		owner, _, ok := strings.Cut(repo, "/")
		if _, seen := lines[owner]; seen || !ok || owner == "" {
			continue
		}
		if roleErr != nil {
			lines[owner] = fmt.Sprintf("gh keyring fallback (no App role resolvable for this session: %s)", roleErr)
			continue
		}
		c, err := forge.ResolveRoleCredential(role, forge.RepoOf(repo), "")
		path, why := strings.TrimSpace(c.Path), ""
		switch {
		case err != nil:
			why = err.Error()
		case path == "":
			why = fmt.Sprintf("the forge-aware resolver named no custody file for the %s credential (%s)", role, c.Resolution.Kind)
		case c.Resolution.Kind == kit.ForgeGitHub:
			files[owner] = path
			lines[owner] = fmt.Sprintf("the %s App token (--token-file token file %s)", role, path)
			continue
		default:
			lines[owner] = fmt.Sprintf("the %s %s custody credential (%s, %s), resolved by the forge-aware resolver; the poller reads it "+
				"through the same resolver under this session's role (no --token-file: that hand-off is GitHub-only)",
				role, c.Resolution.Kind, path, c.Resolution.Source)
			continue
		}
		id.refused = append(id.refused, owner+" ("+why+")")
		lines[owner] = fmt.Sprintf("REFUSED by the forge-aware resolver (%s) — COULD-NOT-CHECK, this pass cannot exit clean", why)
	}
	for _, owner := range kit.SortedKeys(lines) {
		fmt.Fprintf(out, "poller identity: %s — %s\n", owner, lines[owner])
	}
	for _, owner := range kit.SortedKeys(files) {
		id.files = append(id.files, owner+"="+files[owner])
	}
	slices.Sort(id.refused)
	return id
}

func (p poller) poll(dir string, scope []string, files []string) (*report, error) {
	if len(scope) == 0 {
		return nil, kit.Unverifiable("scanloop: the intake SCAN scope is empty — "+
			"an empty sweep is never a clean, empty board", nil)
	}
	name, args := "deskmonitor", []string{"inbound"}
	if p.script != "" {
		name, args = "bash", []string{p.script}
	}
	for _, f := range files {
		args = append(args, "--token-file", f)
	}
	cmd := exec.Command(name, append(args, scope...)...)
	cmd.Env = append(os.Environ(), envStateDir+"="+dir)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		code = -1
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			code, err = exit.ExitCode(), nil
		}
	}
	if code != 0 && code != 2 { // 2: some repositories were degraded, and it said which
		return nil, kit.Unverifiable(fmt.Sprintf("scanloop: the inbound monitor exited %d — the inbound surface could not be read: %s",
			code, strings.TrimSpace(string(out))), err)
	}
	return parseReport(string(out)), nil
}
