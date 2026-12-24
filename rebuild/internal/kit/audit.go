package kit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	ResultLocal        = "local" // changed only this host
	ResultOK           = "ok"
	ResultNoop         = "noop"
	ResultRefused      = "refused"
	ResultDisabled     = "disabled"
	ResultRateLimited  = "ratelimited"
	ResultUnverifiable = "unverifiable"
	ResultUnwritten    = "unwritten"
	ResultDryRun       = "dryrun"
	ResultContended    = "contended"
)

func ResultForError(err error) string {
	switch ExitCodeOf(err) {
	case ExitOK:
		return ResultOK
	case ExitDisabled:
		return ResultDisabled
	case ExitRateLimited:
		return ResultRateLimited
	case ExitRefused:
		return ResultRefused
	}
	return ResultUnverifiable
}

// Entry is one line of the audit log.
type Entry struct {
	TS         string  `json:"ts"`
	Tool       string  `json:"tool"`
	Verb       string  `json:"verb"`
	ArgsDigest string  `json:"argsDigest"`
	BodyDigest string  `json:"bodyDigest,omitempty"`
	Repo       string  `json:"repo"`
	PR         *int    `json:"pr"`
	HeadSHA    *string `json:"headSHA"`
	Result     string  `json:"result"`
	Detail     string  `json:"detail"`
	SourceSHA  string  `json:"sourceSHA"`
	BuiltAt    string  `json:"builtAt"`
	SessionTag string  `json:"sessionTag"`
	Title      string  `json:"title,omitempty"`
}

const (
	auditFile = "audit.jsonl"
	// auditMaxLine bounds one line, so that a corrupt log cannot exhaust memory.
	auditMaxLine = 4 << 20

	// VerdictIssueTool and DeskrunReadTool are budgets of their own, not binaries.
	VerdictIssueTool = "verifyloop-verdict"
	DeskrunReadTool  = "deskrun-read"

	recoverAdvice = " — run `deskaudit recover` (quarantines the bad %s and carries good entries forward; " +
		"a plain move resets the budget + idempotency)"
)

var auditTools = strings.Fields(`cellctl clusterguard commsgw commsloop deskack deskadvisory deskapps deskaudit
	deskautolane deskavatar deskboard deskboot deskcalibrate deskclaim deskclaim-ref deskclose deskcomms deskdecision
	deskdigest deskdisable deskdispatch deskdisposition deskevidence deskfile deskfleet deskflip deskgit deskgitlab
	deskinbox deskinstall deskkube desklabel deskmanifest deskmerge deskmigrate deskmonitor deskpathguard deskperf
	deskpins deskpost deskpr deskpreflight deskprovenance deskpushguard deskread deskrebaseline deskreconcile
	deskrelease deskreply deskrestamp deskroster deskrun deskrun-read deskscanbody deskscanuntrusted desksourceguard
	desksupervise desktick desktoken deskusage deskverdict deskversion deskwt fanoutloop issueboard muhar opmetrics
	repohardenguard reviewloop scanloop untrustcorpus upgrade-assay verifyloop verifyloop-verdict writeguard`)

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

// canonicalTool maps a renamed or suffixed binary to the tool whose budget it spends.
func canonicalTool(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	for _, k := range []string{key, strings.ToLower(key)} {
		if in(k, auditTools...) {
			return k, true
		}
	}
	found := ""
	for _, word := range nonWord.Split(strings.ToLower(key), -1) {
		if word == found || !in(word, auditTools...) {
			continue
		}
		if found != "" {
			return "", false
		}
		found = word
	}
	return found, found != ""
}

func canonicalToolOr(raw string) string {
	if c, ok := canonicalTool(raw); ok {
		return c
	}
	return raw
}

func requireTool(raw string) (string, error) {
	if c, ok := canonicalTool(raw); ok {
		return c, nil
	}
	return "", Unverifiable("audit tool key "+strconv.Quote(raw)+" resolves to no known desk tool, so its outward-write "+
		"budget cannot be attributed — a variant or renamed binary must not run the write gate under an "+
		"unregistered key (register the tool in audittoolkey.go, or invoke the canonical binary). Known tools: "+
		strings.Join(auditTools, ", "), nil)
}

// SessionTag names the agent session behind this process.
func SessionTag() string {
	return or(or(or(strings.TrimSpace(os.Getenv("DESK_SESSION")), os.Getenv("CLAUDE_CODE_SESSION_ID")),
		os.Getenv("CLAUDE_SESSION_ID")), "unknown")
}

// Log appends one entry to the audit log, filling in what the caller left out.
func Log(e Entry) error {
	if e.Result == "" {
		return Unverifiable("audit entry missing result (internal)", nil)
	}
	e.Tool, e.Title = canonicalToolOr(e.Tool), StripControl(e.Title)
	e.TS = or(e.TS, time.Now().UTC().Format(time.RFC3339))
	e.SessionTag = or(e.SessionTag, SessionTag())
	source, built := Version()
	e.SourceSHA, e.BuiltAt = or(e.SourceSHA, source), or(e.BuiltAt, built)
	dir, err := StateDir()
	if err != nil {
		return Unverifiable("cannot resolve desk-tools dir (HOME missing?)", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Unverifiable("cannot create desk-tools dir", err)
	}
	rotateAudit(dir)
	f, err := os.OpenFile(filepath.Join(dir, auditFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return Unverifiable("cannot open audit file", err)
	}
	defer f.Close()
	line, err := json.Marshal(e)
	if err != nil {
		return Unverifiable("cannot marshal audit entry", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		return Unverifiable("cannot append audit line", err)
	}
	return nil
}

// LogOutwardAct records a forge write. A successful one also renews the heartbeat, unless it is already stale.
func LogOutwardAct(e Entry) error {
	if state := renewHeartbeat(e.Result); state != "" {
		e.Detail = strings.TrimSpace(e.Detail + " | heartbeat=" + state)
	}
	return Log(e)
}

func renewHeartbeat(result string) string {
	if result != ResultOK {
		return ""
	}
	dir, err := StateDir()
	if err != nil {
		return "could-not-check"
	}
	path, now := filepath.Join(dir, "HEARTBEAT"), time.Now()
	switch fi, err := os.Stat(path); {
	case errors.Is(err, fs.ErrNotExist):
		return ""
	case err == nil && now.Sub(fi.ModTime()) > heartbeatStale:
		return "stale-not-renewed"
	case err != nil || os.Chtimes(path, now, now) != nil:
		return "could-not-check"
	}
	return "renewed"
}

// rotateAudit names a log last written on an earlier day after that day. A busy lock leaves it for the next writer.
func rotateAudit(dir string) {
	path := filepath.Join(dir, auditFile)
	day := func() string {
		if fi, err := os.Stat(path); err == nil {
			if d := fi.ModTime().UTC().Format(time.DateOnly); d < time.Now().UTC().Format(time.DateOnly) {
				return d
			}
		}
		return ""
	}
	if day() == "" {
		return
	}
	lock, err := acquireAudit(dir, LockSpec{Name: auditLockLabel, Probe: true})
	if err != nil {
		return
	}
	defer lock.Release()
	if d := day(); d != "" {
		_ = os.Rename(path, unusedPath(path+"."+d))
	}
}

// unusedPath is base, or base.1, base.2… when it is taken.
func unusedPath(base string) string {
	path := base
	for i := 1; ; i++ {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return path
		}
		path = fmt.Sprintf("%s.%d", base, i)
	}
}

var auditSegment = regexp.MustCompile(`^audit\.jsonl\.\d{4}-\d{2}-\d{2}(\.\d+)?$`)

// auditPaths lists the rotated logs, oldest first, then the live one.
func auditPaths() ([]string, error) {
	dir, err := StateDir()
	if err != nil {
		return nil, Unverifiable("cannot resolve audit path (HOME missing?)", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, Unverifiable("cannot list desk-tools dir", err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && auditSegment.MatchString(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return append(sorted(out), filepath.Join(dir, auditFile)), nil
}

func auditScanner(f *os.File) *bufio.Scanner {
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), auditMaxLine)
	return sc
}

// By reports a line that tool wrote, under any spelling of its name.
func (e Entry) By(tool string) bool { return canonicalToolOr(e.Tool) == tool }

// LoadEntries reads the whole audit log and refuses a malformed line.
func LoadEntries() ([]Entry, error) {
	paths, err := auditPaths()
	var all []Entry
	for _, p := range paths {
		if all, err = appendEntries(all, p); err != nil {
			return nil, err
		}
	}
	return all, err
}

func appendEntries(all []Entry, path string) ([]Entry, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, Unverifiable("cannot read audit file"+fmt.Sprintf(recoverAdvice, "content"), err)
	}
	defer f.Close()
	sc := auditScanner(f)
	for n := 1; sc.Scan(); n++ {
		raw := bytes.TrimSpace(sc.Bytes())
		if len(raw) == 0 {
			continue
		}
		var e Entry
		if err := json.Unmarshal(raw, &e); err != nil {
			where := ""
			if base := filepath.Base(path); base != auditFile {
				where = " of " + base
			}
			return nil, Unverifiable(fmt.Sprintf("malformed audit line %d%s"+recoverAdvice, n, where, "line"),
				OldNames(err, "type kit.", "type deskkit."))
		}
		all = append(all, e)
	}
	if err := sc.Err(); err != nil {
		return nil, Unverifiable("error scanning audit file", err)
	}
	return all, nil
}

func FirstTS() (string, error) {
	entries, err := LoadEntries()
	if err != nil || len(entries) == 0 {
		return "", err
	}
	return entries[0].TS, nil
}

func lastEntry() (Entry, bool) {
	paths, err := auditPaths()
	if err != nil {
		return Entry{}, false
	}
	for _, p := range slices.Backward(paths) {
		var e Entry
		var bad error
		found := false
		err := scanBackwards(p, func(line []byte) bool {
			bad, found = json.Unmarshal(line, &e), true
			return false
		})
		if found || err != nil && !errors.Is(err, fs.ErrNotExist) {
			return e, bad == nil && err == nil
		}
	}
	return Entry{}, false
}

// TailLines returns the last n raw lines, oldest first; present is false when there is no log at all.
func TailLines(n int) (lines []string, present bool, err error) {
	if n <= 0 {
		return nil, false, Refused("deskaudit tail: N must be a positive integer")
	}
	paths, err := auditPaths()
	if err != nil {
		return nil, false, err
	}
	for i := len(paths) - 1; i >= 0 && len(lines) < n; i-- {
		err := scanBackwards(paths[i], func(line []byte) bool {
			lines = append(lines, string(line))
			return len(lines) < n
		})
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, present, Unverifiable("cannot read audit file "+filepath.Base(paths[i]), err)
		}
		present = true
	}
	slices.Reverse(lines)
	return lines, present, nil
}

// scanBackwards calls fn with each non-blank line, last first, until fn returns false.
func scanBackwards(path string, fn func(line []byte) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	const block = 64 << 10
	var rest []byte
	for pos := fi.Size(); pos > 0; {
		n := min(pos, block)
		pos -= n
		chunk := make([]byte, n, int(n)+len(rest))
		if _, err := f.ReadAt(chunk, pos); err != nil {
			return err
		}
		rest = append(chunk, rest...)
		for {
			i := bytes.LastIndexByte(rest, '\n')
			if len(rest)-i-1 > auditMaxLine {
				return Unverifiable(fmt.Sprintf("audit line in %s exceeds %d bytes — run `deskaudit recover`", path, auditMaxLine), nil)
			}
			if i < 0 {
				break
			}
			if line := rest[i+1:]; len(bytes.TrimSpace(line)) > 0 && !fn(line) {
				return nil
			}
			rest = rest[:i]
		}
	}
	if len(bytes.TrimSpace(rest)) > 0 {
		fn(rest)
	}
	return nil
}

type AuditRecovery struct {
	Carried, Quarantined int
	QuarantinePath       string
	Rewrote              bool
}

// RecoverCorruptAudit moves unparseable lines to a side file and keeps the good ones in place.
func RecoverCorruptAudit() (AuditRecovery, error) {
	fail := func(what string, err error) (AuditRecovery, error) { return AuditRecovery{}, Unverifiable(what, err) }
	dir, err := StateDir()
	if err != nil {
		return fail("cannot resolve desk-tools dir (HOME missing?)", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fail("cannot create desk-tools dir", err)
	}
	lock, err := AcquireAuditLock(dir, AuditLockWait)
	if err != nil {
		return AuditRecovery{}, err
	}
	defer lock.Release()
	paths, err := auditPaths()
	if err != nil {
		return AuditRecovery{}, err
	}
	var out AuditRecovery
	var bad []string
	rewrite := map[string]string{}
	for _, path := range paths {
		f, err := os.Open(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fail("cannot read audit file for recovery: "+filepath.Base(path), err)
		}
		var good strings.Builder
		before := len(bad)
		sc := auditScanner(f)
		for sc.Scan() {
			var e Entry
			switch raw := bytes.TrimSpace(sc.Bytes()); {
			case len(raw) == 0:
			case json.Unmarshal(raw, &e) != nil:
				bad = append(bad, sc.Text())
			default:
				good.WriteString(sc.Text() + "\n")
				out.Carried++
			}
		}
		f.Close()
		if err := sc.Err(); err != nil {
			return fail("error scanning audit file for recovery: "+filepath.Base(path), err)
		}
		if len(bad) > before {
			rewrite[path] = good.String()
		}
	}
	if len(bad) == 0 {
		return out, nil
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	out.Quarantined, out.Rewrote = len(bad), true
	out.QuarantinePath = unusedPath(filepath.Join(dir, auditFile+".corrupt-"+stamp))
	if err := os.WriteFile(out.QuarantinePath, []byte(strings.Join(bad, "\n")+"\n"), 0o600); err != nil {
		return fail("cannot write quarantine sidecar", err)
	}
	for _, path := range paths {
		body, changed := rewrite[path]
		if !changed {
			continue
		}
		base := filepath.Base(path)
		tmp := filepath.Join(dir, "."+base+".recover-"+stamp)
		if err := os.WriteFile(tmp, []byte(body), 0o600); err != nil {
			return fail("cannot write recovered audit file: "+base, err)
		}
		if err := os.Rename(tmp, path); err != nil {
			_ = os.Remove(tmp)
			return fail("cannot replace audit file with recovered copy: "+base, err)
		}
	}
	return out, nil
}
