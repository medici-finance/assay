package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// gateinputs.go — what a clean decision gate was judged on, kept from preparation to the write.
//
// The gate reads the whole board twice, which takes minutes on a large tree and a busy computer. The
// write window holds the lock that every desk writer needs, so it does not judge again: it asks whether
// anything the answer rests on has changed. The answer is never used when something has, or when that
// cannot be told.
//
//	the write, what it replaces, the branch's board, what lands beside it, the home's commit → pin
//	the forge's answers, the roster, origin, the clones and boards beside the home          → statusgen gate-inputs
//	the target branch                                                                       → decisionGateBranchBoardFn, and the conditional write

// judgement is what one clean run of the decision gate was judged on. The zero value stands for none.
type judgement struct {
	pin     string
	receipt []byte // what statusgen wrote to --inputs
}

// gateBasis names all of it in a refusal.
const gateBasis = "what the decision-gate verdict rests on"

// decisionGateSameFn is the seam that the write window calls. setupFake stubs it to "nothing changed".
var decisionGateSameFn = decisionGateSame

// gatePin is a digest of what this program gives the gate to judge.
func gatePin(root, target string, replaced []byte, replacedExists bool, content []byte, board, with []boardEdit) (string, error) {
	head, err := landingHead(root)
	if err != nil || head == "" {
		return "", deskkit.Unverifiable("cannot read the commit that "+root+" is at", err)
	}
	name, email, err := deskkit.RoleWorktreeCommitIdentity("verifier")
	if err != nil {
		name, email = "", ""
	}
	raw, err := json.Marshal([]any{head, name, email, target, replaced, replacedExists, content, board, with})
	if err != nil {
		return "", deskkit.Unverifiable("cannot record what the decision gate is given", err)
	}
	return deskkit.Sha256Hex(raw), nil
}

// decisionGateSame returns nil only when all that options.judged was judged on is as it was.
func decisionGateSame(root, target string, replaced []byte, replacedExists bool, content []byte, board []boardEdit, options childOptions) error {
	was := options.judged
	if was == nil || was.pin == "" || len(was.receipt) == 0 {
		return deskkit.Unverifiable("nothing says what the decision gate was judged on", nil)
	}
	pin, err := gatePin(root, target, replaced, replacedExists, content, board, options.with)
	if err != nil {
		return err
	}
	if pin != was.pin {
		return deskkit.Refused("the landing home or the write is not the one that was judged")
	}
	dir, err := os.MkdirTemp("", "deskevidence-gate-inputs-")
	if err != nil {
		return deskkit.Unverifiable("cannot compare what the decision gate was judged on", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	file := filepath.Join(dir, "inputs")
	if err := os.WriteFile(file, was.receipt, 0o600); err != nil {
		return deskkit.Unverifiable("cannot compare what the decision gate was judged on", err)
	}
	return statusgenGateInputs(root, file, options)
}

// statusgenGateInputs runs `statusgen gate-inputs --root <root> --inputs <file>`.
func statusgenGateInputs(root, file string, options childOptions) error {
	out, err := runGate(decisionGateWindowLimit(), auditInputs, root, options, "--inputs", file)
	if deskkit.IsUnverifiable(err) {
		return err
	}
	text := strings.TrimSpace(out)
	says := func(what string) bool { return strings.HasPrefix(text, what) || strings.Contains(text, "\n"+what) }
	var exit *exec.ExitError
	switch {
	case err == nil && says("unchanged: "):
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == 1 && says("CHANGED — "):
		return deskkit.Refused(text)
	}
	return deskkit.Unverifiable("statusgen gate-inputs could not compare what the decision gate at "+root+" was judged on: "+text, err)
}

// decisionGateLimit is how long the decision gate may run in preparation before it is killed. It took 77 s
// on a tree of 26,000 board files with more than sixty processes waiting for a core. Preparation holds
// only the lock of its own landing root: another landing in the same root gives up after lockWait
// and can be run again.
var decisionGateLimit = 5 * time.Minute

// decisionGateWaitDelay bounds how long a killed child's output pipes are drained after the kill: 2s, or
// an eighth of lockWait when that is shorter, so the drain never takes most of the child's share.
func decisionGateWaitDelay() time.Duration { return min(2*time.Second, lockWait/8) }

// decisionGateWindowLimit is how long the child of the write window may run before it is killed. This run
// then holds the audit lock, for which every other desk writer waits at most lockWait. The limit
// and the drain after the kill together are half of that.
func decisionGateWindowLimit() time.Duration { return lockWait/2 - decisionGateWaitDelay() }

// withLimit is context.WithTimeout, but for a test that has its own clock.
var withLimit = context.WithTimeout

// runGate runs one statusgen child for at most limit. A child that is killed has no answer, whatever it
// printed before.
func runGate(limit time.Duration, kind closureAudit, root string, options childOptions, args ...string) (string, error) {
	if _, err := exec.LookPath("statusgen"); err != nil {
		return "", deskkit.Unverifiable("statusgen is not on PATH — cannot run the decision-gate check (lifecycle-v1 §4.5) on this landing", err)
	}
	ctx, cancel := withLimit(context.Background(), limit)
	defer cancel()
	cmd := statusgenAudit(ctx, kind, root, options, args...)
	cmd.WaitDelay = decisionGateWaitDelay() // a grandchild may still hold the output pipes open
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", deskkit.Unverifiable(fmt.Sprintf("statusgen %s at %s did not finish within %s and was killed — could-not-check", kind, root, limit), ctx.Err())
	}
	return string(out), err
}
