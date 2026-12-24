package board

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

// The forge, for a row of an admitted run: read only, with one short-lived credential made for the run's repository,
// and only where the row declares it or its command asks for it.

const mintWait = 2 * time.Minute

// runCredential is made when the first row needs it and revoked when the run ends.
type runCredential struct {
	repo, why         string
	make              sync.Once
	dir, path, secret string
	err               error
}

var attestedRepoRe = regexp.MustCompile(`^Verification-Attestation: ([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+)#[0-9]+ `)

func credentialFor(attestation string) *runCredential {
	if m := attestedRepoRe.FindStringSubmatch(attestation); m != nil {
		return &runCredential{repo: m[1]}
	}
	return &runCredential{why: "the attestation names no owner/name repository to narrow it to"}
}

func (c *runCredential) get() (path, secret string, err error) {
	c.make.Do(func() { c.path, c.secret, c.err = c.mint() })
	return c.path, c.secret, c.err
}

func (c *runCredential) mint() (path, secret string, err error) {
	if c.repo == "" {
		return "", "", errors.New(c.why)
	}
	if c.dir, err = os.MkdirTemp("", "verifyrun-read-"); err != nil {
		return "", "", fmt.Errorf("cannot make the run's private credential directory: %v", err)
	}
	path = filepath.Join(c.dir, "read-credential")
	printed, err := askDesktoken(c.repo, path)
	if err != nil {
		return "", "", fmt.Errorf("the verifier mint failed: %v", err)
	}
	if strings.TrimSpace(printed) != path {
		err = errors.New("the verifier mint printed a path other than the one asked for")
	} else if secret, err = readRunToken(path); err == nil {
		return path, secret, nil
	}
	// What was made and cannot be used must not live on.
	if info, bad := os.Lstat(path); bad == nil && info.Mode().IsRegular() {
		raw, _ := os.ReadFile(path)
		if left := strings.TrimSpace(string(raw)); left != "" && !strings.ContainsAny(left, " \t\r\n") {
			revokeToken(left)
		}
	}
	return "", "", err
}

func askDesktoken(repo, path string) (string, error) {
	if _, err := exec.LookPath("desktoken"); err != nil {
		return "", errors.New("no desktoken on PATH to mint it with")
	}
	ctx, cancel := context.WithTimeout(context.Background(), mintWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, "desktoken", "verifier", "--repo", repo, "--read-only-out", path)
	cmd.Env = envWithout(os.Environ(), append(slices.Concat(dotcomTokens, enterpriseTokens), runTokenEnv)...)
	var said strings.Builder
	cmd.Stderr = &said
	out, err := cmd.Output()
	detail := strings.TrimSpace(said.String())
	if len(detail) > 300 {
		detail = detail[:300] + "..."
	}
	if err != nil && detail != "" {
		return "", fmt.Errorf("%v: %s", err, detail)
	}
	return string(out), err
}

func (c *runCredential) close(stderr io.Writer) {
	if c.secret != "" {
		if err := revokeToken(c.secret); err != nil {
			fmt.Fprintf(stderr, "statusgen verifyrun: the run's read-only credential could not be revoked (%v); it expires on its own within the hour\n", err)
		}
	}
	if c.dir != "" {
		os.RemoveAll(c.dir)
	}
}

func revokeToken(secret string) error {
	req, err := http.NewRequest(http.MethodDelete, restBase+"/installation/token", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return errors.New("the forge was unreachable")
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

// throughForge runs a row, with the forge at hand where it is meant to have it.
func (p *rowRunner) throughForge(r VerifyRow, run func(*rowRunner) rowResult) (res rowResult) {
	lane, declared := "", "no"
	asks := strings.Contains(r.Command, "--acceptance-forge")
	switch e := readRowEnv(r.EnvCell); {
	case p.admitted.again:
		lane = "rule-51"
	case e.known && e.env == envForgeRead:
		lane, declared = "declared", "yes"
	case asks:
		lane = "acceptance-forge"
	default:
		return run(p)
	}
	refuse := func(why string) rowResult { return unrun("could-not-check: the row reads the forge, and %s", why) }
	cred := p.admitted.cred
	if cred == nil {
		return refuse("this run holds no verifier run-scoped read-only credential")
	}
	path, secret, err := cred.get()
	if err != nil {
		return refuse("the verifier's run-scoped read-only credential is unavailable: " + err.Error())
	}
	if _, err := readRunToken(path); err != nil {
		return refuse(err.Error())
	}
	var perms map[string]string
	raw, _ := os.ReadFile(path + ".perms")
	json.Unmarshal(raw, &perms)
	if perms["actions"] != "" {
		return refuse("the run credential's grant names actions, and this lane never reads Actions")
	}
	env := slices.Clone(p.environ())
	if declared == "no" || asks {
		env = append(env, runTokenEnv+"="+path)
	}
	record := fmt.Sprintf("forge-read: lane=%s declared=%s cred=%s repo=%s grant=%s cred-digest=sha256:%s", lane, declared, forgeRunCred, cred.repo,
		strings.Join(slices.Sorted(maps.Keys(perms)), ","), hexSum(secret)[:12])
	if declared == "no" {
		res = run(p.with(env))
		res.forge = record
		return res
	}
	comments := &runComments{repo: cred.repo, token: secret}
	sock, stop, err := serveRowRead(p.admitted.scratch, comments.read)
	if err != nil {
		return refuse("the run's row-read socket could not start: " + err.Error())
	}
	res = run(p.with(append(env, rowReadSocket+"="+sock)))
	res.forge = fmt.Sprintf("%s reads=%d could-not=%d", record, comments.reads.Load(), comments.couldNot.Load())
	if stop() != nil {
		res.forge += " socket-cleanup=failed"
	}
	return res
}

var pinRe = regexp.MustCompile(`^[A-Za-z0-9._+/-]+$`)

// lintWithForge runs a lint that was red offline once more with the forge at hand, and stamps the witness with what came of it.
func (p *rowRunner) lintWithForge(root string, w *rowRecord) (stamp, note string) {
	f := forgeRun{state: stateNotRun, code: "-", out: outputSum(nil), pin: Version, cred: forgeRunCred, sum: "-"}
	if !pinRe.MatchString(f.pin) {
		f.pin = "unstamped"
	}
	self, err := os.Executable()
	switch a := p.admitted; {
	case p.sandbox == sandboxNetns:
		note = "a network-none container cannot reach the forge; run the host lane"
	case a == nil || a.cred == nil:
		note = "the run is not admitted, so it holds no verifier read credential"
	case a.forgeRoster == nil:
		note = "no validated host roster or private row scratch for the pinned lint"
	case err != nil || self == "":
		note = fmt.Sprintf("cannot name this statusgen binary: %v", err)
	default:
		_, secret, err := a.cred.get()
		if err != nil {
			note = "the verifier read credential is unavailable: " + err.Error()
			break
		}
		f.sum = "sha256:" + hexSum(secret)[:12]
		inner, again := p.with(p.environ()), *a
		again.again, again.roster = true, a.forgeRoster
		inner.admitted, inner.reads = &again, nil
		res := inner.runRow(root, VerifyRow{VerificationRow: briefdoc.VerificationRow{Command: shellQuote(self) + " --root . --lint --acceptance-forge"}, Shell: "sh"}, nil)
		f.code, f.out = exitCell(res.exit), outputSum(res.output)
		switch out := string(res.output); {
		case res.unrun:
		case res.exit == 0 && hasLine(res.output, "LINT: PASS"):
			f.state = statePass
		case !strings.Contains(out, "could-not-check repository authority") && !strings.Contains(out, "human approval could not be corroborated"):
			f.state = stateFail
		}
		note = "--acceptance-forge " + f.state + " (rc " + f.code + ")"
		if res.unrun && res.why != "" {
			note += ": " + res.why
		}
	}
	stamp = fmt.Sprintf("rule51=%s forge-rc=%s forge-out=sha256:%s pin=%s cred=%s cred-digest=%s stamp=sha256:%s", f.state, f.code, f.out, f.pin, f.cred, f.sum,
		f.seal(w.id, oneSpaced(w.command), exitCell(w.exit), w.output, w.tree, w.date))
	return stamp, "rule-51 lane: " + note
}
