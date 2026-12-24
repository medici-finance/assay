// writeguard is the hook that runs before a tool call and refuses writes to the shared checkout.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/writepolicy"
)

const (
	hooksFile    = "/opt/desk-tools/etc/hooks.yaml"
	inputLimit   = 8 << 20
	defaultClaim = 12 * time.Hour
)

func main() {
	os.Exit(kit.PerfRun("writeguard", nil, os.Args[1:], func([]string) int {
		kit.SetToolClass(kit.ClassForTool(false))
		if err := cellIdentity(); err != nil {
			return deny(err.Error())
		}
		kit.EchoEffectiveConfigUnsurfaced(os.Stderr)
		if !kit.CheckVerbActivation(os.Stderr) {
			return kit.ExitUnverifiable
		}
		// Input it cannot read, or a checkout it cannot find, is none of its business: the call goes ahead.
		if refusal, err := judge(os.Stdin); err == nil && refusal != "" {
			return deny(refusal)
		}
		return kit.ExitOK
	}))
}

func cellIdentity() error {
	if _, inCell := os.LookupEnv(kit.EnvCellIdentityHome); !inCell {
		return nil
	}
	if err := kit.CheckCellIdentityHomeAt(os.Getenv(kit.EnvConfigHome)); err != nil {
		return err
	}
	return kit.LoadCellIdentityConfig()
}

func deny(reason string) int {
	type decision struct {
		Event    string `json:"hookEventName"`
		Decision string `json:"permissionDecision"`
		Reason   string `json:"permissionDecisionReason"`
	}
	out, _ := json.Marshal(map[string]decision{"hookSpecificOutput": {"PreToolUse", "deny", reason}})
	fmt.Println(string(out))
	return kit.ExitOK
}

// judge returns why the call is refused, or "".
func judge(stdin io.Reader) (refusal string, err error) {
	data, err := io.ReadAll(io.LimitReader(stdin, inputLimit))
	if err != nil {
		return "", err
	}
	var in struct {
		Cwd       string          `json:"cwd"`
		ToolName  string          `json:"tool_name"`
		ToolInput json.RawMessage `json:"tool_input"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return "", err
	}
	target := ""
	if in.ToolName == "Bash" {
		var bash struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal(in.ToolInput, &bash); err != nil {
			return "", err
		}
		target = bash.Command
		if os.Getenv("DESK_LOOP") != "" || os.Getenv("DESK_SESSION") != "" {
			if writepolicy.ReadsForgeToken(target) {
				return fmt.Sprintf(tokenRefusal, target), nil
			}
			if writepolicy.ReadsOutsideGh(target) {
				return fmt.Sprintf(filterRefusal, target), nil
			}
		}
	}
	home := os.Getenv("CLAUDE_PROJECT_DIR")
	if home == "" {
		home = in.Cwd
	}
	if home == "" {
		return "", errors.New("no project dir")
	}
	common, err := git.CommonDir(home)
	if err != nil || filepath.Base(common) != ".git" {
		return "", errors.Join(err, errors.New("unexpected git common dir layout: "+common))
	}
	p := writepolicy.Policy{SharedRoot: filepath.Dir(common), ProjectDir: home, Cwd: in.Cwd, Hooks: hooksFile}
	if in.Cwd != "" {
		p.CwdTop, _ = kit.Toplevel(in.Cwd)
	}
	switch in.ToolName {
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
		var file struct {
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
		}
		if err := json.Unmarshal(in.ToolInput, &file); err != nil {
			return "", err
		}
		if target = file.FilePath; target == "" {
			target = file.NotebookPath
		}
	case "Bash":
	default:
		return "", nil
	}
	if target == "" {
		return "", nil
	}
	p.Sentinel, _ = claimFile()
	return weigh(p, in.ToolName, target), nil
}

func weigh(p writepolicy.Policy, tool, target string) string {
	switch d, kind := p.CheckHumanOnly(tool, target); d {
	case writepolicy.ClaimFile:
		file := claimFileShown()
		return fmt.Sprintf(claimRefusal, kind, file, target, filepath.Dir(file), file, file, claimLasts())
	case writepolicy.HooksFile:
		return "writeguard: BLOCKED — only a human operator may change the desk hooks configuration"
	}
	if claimed(p) && p.SharedHomed() {
		return ""
	}
	d, kind, applies := p.CheckShared(tool, target)
	switch {
	case d == writepolicy.SharedWrite && p.SharedHomed():
		file := claimFileShown()
		return fmt.Sprintf(sharedHomedRefusal, p.SharedRoot, kind, target, filepath.Dir(file), p.SharedRoot, file, claimLasts()) +
			"\n" + evasionGuidance
	case d == writepolicy.SharedWrite:
		home := p.Home()
		return fmt.Sprintf(sharedRefusal, home, kind, p.SharedRoot, target, home) + "\n" + evasionGuidance
	case applies && tool == "Bash":
		return askCallout(p, target)
	}
	return ""
}

// The claim that lets a session homed in the shared checkout write there. Only a human can make it: with a variable
// in their own shell, or with a file that no tool call may write.

func claimLasts() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("WRITEGUARD_SHARED_OK_TTL")); err == nil && d > 0 {
		return d
	}
	return defaultClaim
}

func claimFile() (string, error) {
	if p := os.Getenv("WRITEGUARD_SHARED_OK_FILE"); p != "" {
		return p, nil
	}
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "assay", "writeguard-shared-ok"), nil
}

func claimFileShown() string {
	if p, err := claimFile(); err == nil {
		return p
	}
	return "~/.config/assay/writeguard-shared-ok"
}

func claimed(p writepolicy.Policy) bool {
	if os.Getenv("WRITEGUARD_SHARED_OK") != "" {
		return true
	}
	if p.Sentinel == "" {
		return false
	}
	info, err := os.Stat(p.Sentinel)
	if err != nil || info.IsDir() || time.Since(info.ModTime()) > claimLasts() {
		return false
	}
	body, err := os.ReadFile(p.Sentinel)
	return err == nil && p.ClaimCovers(string(body))
}

// askCallout lets the operator's own program refuse a command near the shared checkout. No answer is a refusal.
func askCallout(p writepolicy.Policy, command string) string {
	path := kit.EffectiveConfig().WriteguardCallout
	if path == "" {
		return ""
	}
	failure := func(detail string) string {
		return fmt.Sprintf(calloutFailure, path, detail, "allow", "block", kit.EnvWriteguardCallout)
	}
	request, _ := json.Marshal(struct {
		Version    int    `json:"version"`
		Tool       string `json:"tool"`
		Command    string `json:"command"`
		Cwd        string `json:"cwd"`
		SharedRoot string `json:"shared_root"`
	}{1, "Bash", command, p.Cwd, p.SharedRoot})
	res, err := kit.Callout{Path: path}.Run(string(request))
	if err != nil {
		detail := err.Error()
		if res.Stderr != "" {
			detail += "\n  callout stderr: " + firstLines(res.Stderr, 5)
		}
		return failure(detail)
	}
	answer := strings.TrimSpace(res.Stdout)
	verdict, reason, _ := strings.Cut(answer, " ")
	switch strings.ToLower(strings.TrimSpace(verdict)) {
	case "allow":
		return ""
	case "block":
		if reason = strings.TrimSpace(reason); reason == "" {
			reason = "(the callout gave no reason)"
		}
		return fmt.Sprintf(calloutRefusal, path, reason, command)
	}
	if answer == "" {
		answer = "(nothing)"
	}
	return failure(fmt.Sprintf("it printed %q, which is neither %q nor %q", firstLines(answer, 3), "allow", "block"))
}

func firstLines(s string, n int) string {
	lines := strings.SplitN(strings.TrimSpace(s), "\n", n+1)
	if len(lines) > n {
		lines[n] = "  …"
	}
	return strings.Join(lines, "\n")
}
