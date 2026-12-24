package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// auditor runs the installed statusgen, which judges the tree that a landing would leave behind.
type auditor struct {
	acceptance bool // the audits may read human approvals from the forge
	cred       forge.RoleCredential
	renew      func() error
}

type audit struct {
	verb  string
	args  []string
	stdin []byte
	limit time.Duration // 0 for none
}

// auditVerbs only read: none of them runs a row's command.
var auditVerbs = []string{"--lint", "--decision-gate", "brief", "verifyclosure", "verifyflip", "evidenceverdict"}

type answer struct {
	out, errs string // a verb that is a flag has both in out
	err       error
	late      error
}

// exited is the exit code of a statusgen that failed by itself; ok is false when it never ran or its answer cannot be used.
func (a answer) exited() (code int, ok bool) {
	if e, is := a.err.(*exec.ExitError); is {
		return e.ExitCode(), true
	}
	return 0, false
}

const killGrace = 2 * time.Second

// A read of a human approval that the credential did not open makes the whole audit incomplete.
var refusedRead = regexp.MustCompile(`(?:could-not-check human authority: |human approval could not be corroborated: |` +
	`unresolvable-link(?:: | — ))(?:comment [0-9]+ on [^\s:]+|issue [^\s:#]+#[0-9]+): HTTP 401\b`)

func (a *auditor) run(root string, q audit) (r answer) {
	if !slices.Contains(auditVerbs, q.verb) {
		return answer{err: kit.Unverifiable("unsupported statusgen closure audit", nil)}
	}
	argv, together := []string{q.verb, "--root", root}, strings.HasPrefix(q.verb, "--")
	if together {
		argv = []string{"--root", root, q.verb}
	}
	argv = append(argv, q.args...)
	bin := filepath.Join(kit.DefaultDeskToolsBin, "statusgen")
	if err := kit.TrustedExecutable(bin); err != nil {
		return answer{err: kit.Unverifiable("cannot verify installed statusgen", err)}
	}
	token := "stored-login-refused"
	if a.acceptance {
		argv = append(argv, "--acceptance-forge")
		if a.renew != nil {
			if err := a.renew(); err != nil {
				return answer{err: kit.Unverifiable("cannot renew the verifier credential for a host audit", err)}
			}
		}
		if token = a.cred.Token; strings.TrimSpace(token) == "" {
			return answer{err: kit.Unverifiable("host audit requires a minted verifier credential; ambient forge credentials are not used", nil)}
		}
		if a.cred.Resolution.Kind != kit.ForgeGitHub {
			return answer{err: kit.Unverifiable("host audit requires GitHub verifier custody; an unknown or foreign-forge credential is not "+
				"forwarded", nil)}
		}
	}
	ctx := context.Background()
	if q.limit > 0 {
		var stop func()
		ctx, stop = context.WithTimeout(ctx, q.limit)
		defer stop()
	}
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Dir, cmd.Env = os.TempDir(), append(auditEnv(), "GH_TOKEN="+token, "GH_HOST=github.com")
	if q.stdin != nil {
		cmd.Stdin = bytes.NewReader(q.stdin)
	}
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if together {
		cmd.Stderr = &out
	}
	if q.verb == "--decision-gate" {
		cmd.WaitDelay = killGrace
	}
	err := cmd.Run()
	r = answer{out: out.String(), errs: errs.String(), err: err, late: ctx.Err()}
	if a.acceptance {
		for _, line := range strings.Split(r.out+"\n"+r.errs, "\n") {
			if refusedRead.MatchString(line) {
				r.err = kit.Unverifiable("could-not-check: the verifier App installation credential was refused on a human-approval read, so "+
					"this audit is incomplete and none of its lines are counted as findings. Re-run; if a fresh credential is refused too, check "+
					"the verifier App installation. statusgen said: "+strings.TrimSpace(line), nil)
				break
			}
		}
	}
	return r
}

func auditEnv() []string {
	env := []string{"PATH=" + kit.DeskPath, "KUBECONFIG=" + os.DevNull}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "TMPDIR", "LANG", "DESK_LOOP", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM",
		"GIT_CONFIG_SYSTEM"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// onPath refuses early when there is no statusgen at all.
func onPath(absent string) error {
	if _, err := exec.LookPath("statusgen"); err != nil {
		return kit.Unverifiable(absent, err)
	}
	return nil
}

func trim(s string) string { return strings.TrimSpace(s) }

// lint lists the PROBLEM lines of the tree at root.
func (a *auditor) lint(root string) (problems []string, err error) {
	if err := onPath("statusgen is not on PATH — cannot check this landing for introduced PROBLEMs"); err != nil {
		return nil, err
	}
	r := a.run(root, audit{verb: "--lint"})
	if _, exited := r.exited(); r.err != nil && !exited {
		return nil, kit.Unverifiable("could not run statusgen --lint at "+root, r.err)
	}
	said := ""
	for _, line := range strings.Split(r.out, "\n") {
		t := trim(line)
		if strings.HasPrefix(t, "PROBLEM:") {
			problems = append(problems, t)
		} else if said == "" && (strings.HasPrefix(t, "statusgen:") || strings.HasPrefix(t, "LINT: FAIL")) {
			said = ": " + t
		}
	}
	if r.err != nil && problems == nil {
		return nil, kit.Unverifiable("statusgen --lint could not evaluate "+root+" for the landing PROBLEM-diff — it exited nonzero with no PROBLEM "+
			"lines, meaning the root has no evaluable docs/streams tree (an incomplete or absent checkout of the target repo), so a clean report "+
			"cannot be trusted"+said, nil)
	}
	return problems, nil
}

const (
	gateRefused = " REFUSED — "
	gateLimit   = 28 * time.Second // with the grace, half of what a caller waits for a lock
)

// decisionGate lists the briefs that moved, against base, past a gate no human has ruled on.
func (a *auditor) decisionGate(root, base string) (refused []string, err error) {
	if err := onPath("statusgen is not on PATH — cannot run the decision-gate check (lifecycle-v1 §4.5) on this landing"); err != nil {
		return nil, err
	}
	r := a.run(root, audit{verb: "--decision-gate", args: []string{"--decision-gate-base", base}, limit: gateLimit})
	if r.late != nil {
		return nil, kit.Unverifiablef(r.late, "statusgen --decision-gate at %s did not finish within %s and was killed — could-not-check", root, gateLimit)
	}
	if r.err == nil {
		return nil, nil
	}
	code, exited := r.exited()
	if !exited {
		return nil, kit.Unverifiable("could not run statusgen --decision-gate at "+root, r.err)
	}
	if strings.Contains(r.out, "flag provided but not defined") {
		return nil, kit.Unverifiable("the statusgen on PATH predates the decision-gate hold (no --decision-gate flag) — upgrade statusgen to the "+
			"release that ships this deskevidence; a landing is never let through unchecked", r.err)
	}
	for _, line := range strings.Split(r.out, "\n") {
		if strings.Contains(trim(line), gateRefused) {
			refused = append(refused, trim(line))
		}
	}
	if code == 1 && refused != nil {
		for _, l := range refused {
			if strings.HasPrefix(l, "(board)"+gateRefused) {
				return nil, kit.Unverifiable("statusgen --decision-gate could not judge "+root+": "+l, r.err)
			}
		}
		return refused, nil
	}
	msg := "statusgen --decision-gate could not evaluate " + root + " (exit nonzero with no REFUSED line)"
	if t := trim(r.out); t != "" {
		msg += ": " + t[strings.LastIndex(t, "\n")+1:]
	}
	return nil, kit.Unverifiable(msg, r.err)
}

// closure checks that brief stands as verified, with its Evidence attributed, and returns its file.
func (a *auditor) closure(root, brief string) (file string, err error) {
	r := a.run(root, audit{verb: "brief", args: []string{"--json", "--check-verified", "--check-attribution", brief}, limit: 2 * time.Minute})
	if r.err != nil {
		if code, _ := r.exited(); code == 1 {
			return "", kit.Refused("verified outcome refused: " + trim(r.errs))
		}
		return "", kit.Unverifiable("cannot validate verified closure for "+brief+": "+trim(r.errs), r.err)
	}
	var info struct {
		Key  string `json:"key"`
		File string `json:"file"`
	}
	if err := json.Unmarshal([]byte(r.out), &info); err != nil || info.Key != brief {
		return "", kit.Unverifiable("invalid statusgen brief response for "+brief, err)
	}
	if !strings.HasPrefix(info.File, "docs/streams/") || path.Clean(info.File) != info.File || strings.Contains(info.File, `\`) {
		return "", kit.Unverifiablef(nil, "invalid closure source path %q", info.File)
	}
	return info.File, nil
}

// ask runs a verb whose exit code is its answer: 0 yes, 1 no. why is what it said.
func (a *auditor) ask(root string, q audit, of string, failed func(root string) string) (yes bool, why string, err error) {
	at, err := filepath.Abs(root)
	if err != nil {
		return false, "", kit.Unverifiable("cannot resolve an absolute path for the landing root "+root, err)
	}
	r := a.run(at, q)
	out, errs := trim(r.out), trim(r.errs)
	if r.err == nil {
		return true, out, nil
	}
	code, exited := r.exited()
	switch {
	case !exited:
		return false, "", kit.Unverifiable("could not run statusgen "+q.verb+" for "+of+" at "+at, r.err)
	case code == 1 && out != "":
		return false, out, nil
	case code == 1:
		return false, errs, nil
	case errs == "":
		errs = out
	}
	return false, "", kit.Unverifiable(failed(at)+errs, nil)
}

// verifiedStands asks whether brief presents a verified closure that lint accepts.
func (a *auditor) verifiedStands(root, brief string) (bool, string, error) {
	if err := onPath("statusgen is not on PATH — cannot check whether " + brief + " presents a lint-valid verified closure before landing its " +
		"verified sidecar row"); err != nil {
		return false, "", err
	}
	return a.ask(root, audit{verb: "verifyclosure", args: []string{"--brief", brief}}, brief, func(root string) string {
		return "statusgen verifyclosure could not evaluate whether " + brief + " presents a lint-valid verified closure at " + root +
			" — a verified sidecar row cannot be trusted without it: "
	})
}

// admitsVerdict asks whether the Evidence of brief may take this run's verdict: the given word, or else what the
// change adds.
func (a *auditor) admitsVerdict(root, brief, word string, c update) (bool, string, error) {
	if err := onPath("statusgen is not on PATH — cannot check whether this run's verdict may be appended to " + brief + "'s Evidence"); err != nil {
		return false, "", err
	}
	args := []string{"--brief-path", brief}
	if word != "" {
		args = append(args, "--verdict", word)
	} else {
		fail := func(err error) (bool, string, error) {
			return false, "", kit.Unverifiable("cannot stage the brief text for the verdict check", err)
		}
		dir, err := os.MkdirTemp("", "deskevidence-verdict-")
		if err != nil {
			return fail(err)
		}
		defer os.RemoveAll(dir)
		stage := func(name string, text []byte) error {
			file := filepath.Join(dir, name+".md")
			args = append(args, "--"+name, file)
			return os.WriteFile(file, text, 0o600)
		}
		if err := stage("after", c.new); err != nil {
			return fail(err)
		}
		if c.exists {
			if err := stage("before", c.old); err != nil {
				return fail(err)
			}
		}
	}
	return a.ask(root, audit{verb: "evidenceverdict", args: args}, brief, func(root string) string {
		return "statusgen evidenceverdict could not evaluate whether this run's verdict may be appended to " + brief + " at " + root + ": "
	})
}

// flip has statusgen derive the verified stamp of brief, and write it unless dry.
func (a *auditor) flip(root, brief, sha, runner string, dry bool) (readme, stamp string, err error) {
	if err := onPath("flip: statusgen is not on PATH"); err != nil {
		return "", "", err
	}
	args := []string{"--brief", brief, "--sha", sha, "--runner", runner}
	if dry {
		args = append(args, "--dry-run")
	}
	r := a.run(root, audit{verb: "verifyflip", args: args})
	if r.err != nil {
		if code, _ := r.exited(); code == 1 {
			return "", "", kit.Refused("flip: " + trim(r.errs))
		}
		return "", "", kit.Unverifiable("flip: statusgen verifyflip could not check: "+trim(r.errs), r.err)
	}
	for _, line := range strings.Split(r.out, "\n") {
		if v, ok := strings.CutPrefix(line, "readme: "); ok {
			readme = trim(v)
		}
		if v, ok := strings.CutPrefix(line, "verified-stamp: "); ok {
			stamp = trim(v)
		}
	}
	if readme == "" || stamp == "" {
		return "", "", kit.Unverifiable("flip: statusgen verifyflip printed no readme/stamp (an older statusgen?)", nil)
	}
	return readme, stamp, nil
}

type outcomeFlipPlan struct {
	Readme  string
	Updated []byte
}

// planFlip has statusgen write the board that records the verified outcome in record, bound to an Evidence line.
func (a *auditor) planFlip(root, brief, source, runner, line string, record []byte) (plan outcomeFlipPlan, err error) {
	r := a.run(root, audit{verb: "verifyflip", stdin: record, limit: 2 * time.Minute,
		args: []string{"--brief", brief, "--sha", source, "--runner", runner, "--dry-run", "--plan-outcome", line}})
	if r.err != nil {
		if code, _ := r.exited(); code == 1 {
			return plan, kit.Refused("cannot plan verified transition: " + trim(r.errs))
		}
		return plan, kit.Unverifiable("cannot plan verified transition: "+trim(r.errs), r.err)
	}
	if err := json.Unmarshal([]byte(r.out), &plan); err != nil {
		return plan, kit.Unverifiable("invalid statusgen outcome flip plan", err)
	}
	return plan, nil
}
