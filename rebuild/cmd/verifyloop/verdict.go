package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
	"github.com/medici-finance/assay/rebuild/internal/verdictsig"
	"github.com/medici-finance/assay/rebuild/internal/verifier"
)

// verdictRun runs the rows of the queue that need no judgement.
type verdictRun struct {
	perf                             *perfrec.Session
	root, repo, sha, runner, session string
	pem, unsigned                    string
	window                           time.Duration
	dry                              bool
}

// entry is one row's result in the payload.
type entry struct {
	Brief    string  `json:"brief"`
	Row      int     `json:"row"`
	Class    string  `json:"class"`
	Result   string  `json:"result"`
	Evidence string  `json:"evidence"`
	Session  session `json:"session"`
}

type session struct {
	ID         string `json:"id"`
	Transcript string `json:"transcript_sha256"`
	Runner     string `json:"runner"`
}

const defaultWindow = 5 * time.Minute

func verdict(args []string, perf *perfrec.Session) error {
	v := &verdictRun{perf: perf}
	fs := flag.NewFlagSet("verdict", flag.ContinueOnError)
	fs.StringVar(&v.root, "root", ".", "repo root to scan for the Awaiting queue")
	fs.StringVar(&v.repo, "repo", "", "owner/name (default: derived from git origin)")
	fs.StringVar(&v.sha, "sha", "", "commit SHA the rows ran against (default: git HEAD)")
	fs.StringVar(&v.runner, "runner", "", "runner identity stamped into provenance")
	fs.StringVar(&v.session, "session", "", "runner session id (default: CLAUDE_SESSION_ID)")
	fs.StringVar(&v.pem, "pem", "", "verifier private-key PEM (default: VERIFIER_PEM, else <config-home>/verifier-app.pem)")
	fs.DurationVar(&v.window, "window", defaultWindow, "batch flush window")
	fs.BoolVar(&v.dry, "dry-run", false, "compose + sign + print the would-be body without filing")
	fs.StringVar(&v.unsigned, "unsigned-out", "", "write the canonical verdict-v1 payload to this new file UNSIGNED and print its sha256; "+
		"resolves and reads no key; sign it on the key-holding host with deskverdict sign --expect-sha256")
	if err := fs.Parse(args); err != nil {
		return kit.RefusedWithCause("verifyloop verdict: bad flags", err)
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if !given["unsigned-out"] {
		return v.signed()
	}
	if v.unsigned == "" {
		return kit.Refused("verifyloop verdict: --unsigned-out was given an empty path — name the NEW file to write the unsigned payload to, " +
			"or drop the flag for the signed path")
	}
	for _, bad := range []string{"pem", "dry-run", "window"} {
		if given[bad] {
			return kit.Refusedf("verifyloop verdict: --unsigned-out does not combine with --%s — the keyless mode reads no key, "+
				"files nothing and composes ONE payload per run; drop --%s", bad, bad)
		}
	}
	return v.keyless()
}

// identify fills in what the flags left out.
func (v *verdictRun) identify() {
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", v.root}, args...)...)
		cmd.Env = verifier.LaunchEnv()
		out, err := cmd.CombinedOutput()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	if v.repo == "" {
		if _, path, ok := strings.Cut(strings.TrimSuffix(git("config", "--get", "remote.origin.url"), ".git"), "github.com"); ok {
			if parts := strings.Split(strings.TrimLeft(path, ":/"), "/"); len(parts) >= 2 {
				v.repo = strings.Join(parts[len(parts)-2:], "/")
			}
		}
	}
	if v.sha == "" {
		v.sha = git("rev-parse", "HEAD")
	}
	if v.session == "" {
		v.session = kit.SessionTag()
	}
	if v.runner == "" {
		v.runner = "verify-desk-engine"
	}
}

func (v *verdictRun) queue() ([]*item, error) {
	defer v.perf.Phase("queue-scan")()
	items, _, err := board(v.root)
	if err != nil {
		return nil, kit.Unverifiable("cannot read the Awaiting queue", err)
	}
	return items, nil
}

const couldNotRun = 127

// ran is one row that was run.
type ran struct {
	brief, output string
	row           verifyRow
	exit          int
}

func (v *verdictRun) run(it *item) (out []ran) {
	defer v.perf.Phase("rows")()
	raw, err := os.ReadFile(filepath.Join(v.root, it.brief))
	if err != nil || it.brief == "" {
		return nil
	}
	for _, r := range below(verifyRows(plainSection(string(raw)))) {
		if !r.byRunner() {
			continue
		}
		one := ran{brief: it.brief, row: r}
		if why := r.refused(); why != "" {
			one.exit, one.output = couldNotRun, "could-not-run: "+why
		} else {
			cmd := exec.Command("sh", "-c", r.command())
			cmd.Dir, cmd.Env = v.root, verifier.LaunchEnv()
			text, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				one.exit = exit.ExitCode()
			} else if err != nil {
				one.exit = 1
			}
			one.output = string(text)
		}
		out = append(out, one)
	}
	return out
}

func (v *verdictRun) payload(rows []ran, now time.Time) ([]byte, error) {
	now = now.UTC()
	entries := make([]entry, len(rows))
	for i, r := range rows {
		result := "PASS"
		if r.exit != 0 {
			result = "FAIL"
		}
		entries[i] = entry{r.brief, r.row.number, r.row.class, result,
			fmt.Sprintf("| %d | %s | `%s` | exit %d | %s | %s |", r.row.number, r.row.class,
				strings.ReplaceAll(r.row.command(), "|", `\|`), r.exit, now.Format(time.DateOnly), v.runner),
			session{v.session, kit.Sha256Hex([]byte(r.output)), v.runner}}
	}
	raw, err := json.Marshal(map[string]any{"schema": "verdict-v1", "repo": v.repo, "ts": now.Format(time.RFC3339), "head": v.sha, "entries": entries})
	if err != nil {
		return nil, fmt.Errorf("marshal verdict payload: %w", err)
	}
	return verdictsig.Canonical(raw)
}

func briefs(rows []ran) int {
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.brief] = true
	}
	return len(seen)
}

// signed prints a signed payload for each batch of rows. Nothing runs without a key to sign with.
func (v *verdictRun) signed() error {
	signer := verdictsig.Roles[0]
	key := v.pem
	if key == "" {
		key = strings.TrimSpace(os.Getenv(signer.PEMEnv))
	}
	if key == "" {
		path, searched, found := kit.FindConfigFile(signer.PEMFile)
		if !found {
			return kit.Unverifiable("verify signing envelope RED: cannot find the verifier private key — set VERIFIER_PEM=<file>, "+
				"or place verifier-app.pem in one of: "+strings.Join(searched, ", ")+". Nothing signed, nothing filed.", nil)
		}
		key = path
	}
	v.identify()
	items, err := v.queue()
	if err != nil {
		return err
	}
	if v.window <= 0 {
		v.window = defaultWindow
	}
	var batch []ran
	var since time.Time
	any := false
	for i, it := range items {
		rows := v.run(it)
		if len(batch) == 0 && len(rows) > 0 {
			since = time.Now()
		}
		batch = append(batch, rows...)
		if len(batch) == 0 || i < len(items)-1 && time.Since(since) < v.window {
			continue
		}
		stop := v.perf.Phase("sign")
		err := v.emit(batch, kit.ExpandHome(key))
		stop()
		if err != nil {
			return kit.Unverifiable("cannot sign verdict payload (verify signing key envelope)", err)
		}
		any, batch = true, nil
	}
	if !any {
		fmt.Println("verdict runner: no runner-executed (check/check:ci) rows in the Awaiting queue — nothing to sign")
	}
	return nil
}

func (v *verdictRun) emit(rows []ran, keyFile string) error {
	payload, err := v.payload(rows, time.Now())
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(keyFile)
	if err != nil {
		return fmt.Errorf("cannot read verifier key at %s: %w", keyFile, err)
	}
	key, err := verdictsig.PrivateKey(raw)
	if err != nil {
		return fmt.Errorf("%w (%s)", err, keyFile)
	}
	body, err := verdictsig.Body(payload, key, role)
	if err != nil {
		return err
	}
	tail := "dry-run: not filed"
	if !v.dry {
		tail = "filing a verify-verdict issue is the autonomous cutover (gate: human, BLOCKED-ON-HUMAN) — not filed"
	}
	fmt.Printf("%s\nsigned verdict for %d row(s) across %d brief(s) (window %s) — %s\n", body, len(rows), briefs(rows), v.window, tail)
	return nil
}

// keyless writes one payload over all rows to a new file, for the host that holds the key to sign.
func (v *verdictRun) keyless() error {
	path := v.unsigned
	flagged := "verdict runner: --unsigned-out " + path
	if _, err := os.Lstat(path); err == nil {
		return kit.Refused(flagged + " already exists — refusing to replace it; nothing composed, nothing written")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return kit.Unverifiable("verdict runner: cannot check --unsigned-out "+path+" before composing; nothing composed, nothing written", err)
	}
	v.identify()
	items, err := v.queue()
	if err != nil {
		return err
	}
	var rows []ran
	for _, it := range items {
		rows = append(rows, v.run(it)...)
	}
	if len(rows) == 0 {
		fmt.Println("verdict runner: no runner-executed (check/check:ci) rows in the Awaiting queue — nothing to compose")
		return nil
	}
	data, err := v.payload(rows, time.Now())
	if err != nil {
		return kit.Unverifiable("cannot canonicalise the verdict payload; nothing written", err)
	}
	data = append(data, '\n')
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return kit.RefusedWithCause(flagged+" appeared while the rows ran — refusing to replace it; the existing entry is untouched and "+
			"nothing was written", err)
	}
	if err != nil {
		return kit.Unverifiable("verdict runner: cannot create --unsigned-out "+path+"; nothing written", err)
	}
	created, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return discard(path, "verdict runner: could not identify the --unsigned-out "+path+" it created; nothing written, nothing signed, no digest printed",
			"is no longer the empty file it created", "empty", err, func(now os.FileInfo) bool { return now.Mode().IsRegular() && now.Size() == 0 })
	}
	_, err = f.Write(data)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return discard(path, "verdict runner: writing --unsigned-out "+path+" failed; nothing signed, no digest printed",
			"no longer names the file it created", "partial", err, func(now os.FileInfo) bool { return os.SameFile(created, now) })
	}
	fmt.Printf("unsigned verdict payload for %d row(s) across %d brief(s) written to %s sha256=%s — NOT signed; "+
		"sign it on the key-holding host with deskverdict sign --expect-sha256 <this digest>, "+
		"taking repo, head and time bounds from the host's own dispatch record\n", len(rows), briefs(rows), path, kit.Sha256Hex(data))
	return nil
}

// discard removes the file it made after a failure, but nothing that has taken its place.
func discard(path, failed, gone, what string, cause error, ours func(os.FileInfo) bool) error {
	if now, err := os.Lstat(path); err != nil || !ours(now) {
		failed += " — " + path + " " + gone + ", so it removed nothing"
	} else if err := os.Remove(path); err != nil {
		failed += fmt.Sprintf(" — and removing the %s file %s failed (%v); remove it by hand", what, path, err)
	} else {
		failed += " — the " + what + " file it created was removed"
	}
	return kit.Unverifiable(failed, cause)
}
