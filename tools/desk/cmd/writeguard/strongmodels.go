package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/deskcore/writepolicy"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

var (
	// The path rules of the guard read a target they can resolve; this reads one in quotes or
	// behind a variable of the shell itself.
	rosterWriteRe  = regexp.MustCompile(`(>|\btee\b[^|;&\n]*\s|\b(cp|mv|install)\b[^|;&\n]*\s|\b(sed|perl)\b[^|;&\n]*\s-\S*i[^|;&\n]*\s)\s*["']?[^\s"']*roster\.env\b`)
	repoVariableRe = regexp.MustCompile(`\bgh\b[^|;&\n]*\bvariable\s+(set|delete|remove)\b`)
	// The variables of a repository or an organisation, and those of an Environment.
	variablesAPIRe = regexp.MustCompile(`\b(actions|environments/[^/|;&\n]+)/variables\b`)
	apiWriteRe     = regexp.MustCompile(`(^|\s)(-X\s*|--method[= ]\s*)?(POST|PATCH|PUT|DELETE)\b|\s(-f|-F|--field|--raw-field|--input|-d|--data\S*)\b`)
)

// strongModelsRefusal keeps the list of strong models out of every session's hands: a session that
// could name its own model there would decide for itself whose verification counts.
func strongModelsRefusal(in hookInput, command string, call *classifiedCall) (Verdict, bool) {
	if !changesStrongModels(in, command, call) {
		return Verdict{}, false
	}
	return Verdict{Block: true, Reason: "writeguard: BLOCKED — only the owner says which models count as strong (" +
		trust.StrongModelsKey + "). Ask the owner to change it, in their own terminal and in the repository's Actions variables."}, true
}

func changesStrongModels(in hookInput, command string, call *classifiedCall) bool {
	named := strings.Contains(string(in.ToolInput), trust.StrongModelsKey)
	switch in.ToolName {
	case "Bash":
		if !named {
			return false
		}
		if rosterWriteRe.MatchString(command) || repoVariableRe.MatchString(command) || variablesAPIRe.MatchString(command) && apiWriteRe.MatchString(command) {
			return true
		}
		if call == nil {
			call = classifyCall(in.ToolName, command, in.Cwd)
		}
		_, out, _ := Config{SharedRoot: "/", Cwd: in.Cwd, SentinelPath: deskkit.ConfigHomePath()}.evaluateWith(call, in.ToolName, command)
		return out.Reason == writepolicy.SentinelDenied
	case "Edit", "MultiEdit":
		return named && isRoster(in.ToolInput)
	case "Write":
		var w struct {
			FilePath string `json:"file_path"`
			Content  string `json:"content"`
		}
		if json.Unmarshal(in.ToolInput, &w) != nil || !isRoster(in.ToolInput) {
			return false
		}
		old, err := os.ReadFile(w.FilePath)
		if err != nil && !os.IsNotExist(err) {
			return named
		}
		return strongModelLines(string(old)) != strongModelLines(w.Content)
	}
	return false
}

func isRoster(input json.RawMessage) bool {
	var f fileToolInput
	return json.Unmarshal(input, &f) == nil && filepath.Base(f.FilePath) == filepath.Base(deskkit.ConfigHomePath())
}

func strongModelLines(text string) string {
	var out []string
	for l := range strings.Lines(text) {
		if strings.Contains(l, trust.StrongModelsKey) {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return strings.Join(out, "\n")
}
