package forge

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/forgeread"
)

// noRole is in the reason of a read that was not even tried, because this session names no role to
// read as. That is settled for the whole run of statusgen, and it says the same of every read.
const noRole = "cannot resolve the deskread App role to read "

// refusal keeps that reason, once a read has given it, for the reads that follow: each would start a
// program only to hear it again.
type refusal struct{ repo, why string }

// heard looks at what a read of one repository answered.
func (n *refusal) heard(repo string, raw []byte) {
	if n.why != "" || !strings.Contains(string(raw), noRole) {
		return
	}
	var env struct {
		Repos, Items, Commits []json.RawMessage
		Partial               []struct{ Repo, Reason string }
	}
	if json.Unmarshal(raw, &env) != nil || len(env.Repos)+len(env.Items)+len(env.Commits) > 0 || len(env.Partial) == 0 {
		return
	}
	for _, p := range env.Partial {
		if !strings.EqualFold(p.Repo, repo) || !strings.Contains(p.Reason, noRole+p.Repo+" ") || p.Reason != env.Partial[0].Reason {
			return
		}
	}
	n.repo, n.why = env.Partial[0].Repo, env.Partial[0].Reason
}

// answer is what deskread would print for args, or nil when it has to be asked.
func (n *refusal) answer(repo string, args []string) []byte {
	if n.why == "" || repo != n.repo {
		return nil
	}
	type one struct {
		Repo   string `json:"repo"`
		Number int    `json:"number,omitempty"`
		SHA    string `json:"sha,omitempty"`
		Reason string `json:"reason"`
	}
	var partial []one
	for i, a := range args {
		if i+1 == len(args) {
			break
		}
		switch a {
		case "--issue", "--change":
			at, number, _ := strings.Cut(args[i+1], "#")
			num, err := strconv.Atoi(number)
			if err != nil || at != n.repo {
				return nil
			}
			partial = append(partial, one{Repo: at, Number: num, Reason: n.why})
		case "--repo":
			if args[i+1] != n.repo {
				return nil
			}
		case "--sha":
			partial = append(partial, one{Repo: n.repo, SHA: args[i+1], Reason: n.why})
		}
	}
	if partial == nil {
		partial = []one{{Repo: n.repo, Reason: n.why}}
	}
	raw, err := json.Marshal(struct {
		Schema  int            `json:"schema"`
		Kind    string         `json:"kind"`
		Partial []one          `json:"partial"`
		Usage   map[string]int `json:"usage"`
	}{forgeread.EnvelopeSchema, args[0], partial, map[string]int{"requests": 0}})
	if err != nil {
		return nil
	}
	return raw
}
