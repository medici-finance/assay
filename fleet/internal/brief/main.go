package brief

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/api"
)

const usage = `fleet briefs import --dir D [--commit C] [--json]        briefs at a commit as jobs (--json: the jobs; else a summary)
fleet briefs transitions FILE [--dir D] [--commit C] [--json]   check a status log against the lifecycle rules;
                                                         with --dir also against the stamps recorded at that commit
`

// Main runs the briefs commands. Exit status: 0 done, 1 some transition differs, 2 could not run.
func Main(args []string) int { return run(args, os.Stdout, os.Stderr) }

func run(args []string, out, errw io.Writer) int {
	fail := func(err error) int { _, _ = fmt.Fprintln(errw, "fleet briefs:", err); return 2 }
	if len(args) == 0 {
		_, _ = fmt.Fprint(errw, usage)
		return 2
	}
	fl := flag.NewFlagSet("briefs", flag.ContinueOnError)
	fl.SetOutput(errw)
	fl.Usage = func() { _, _ = fmt.Fprint(errw, usage) }
	dir := fl.String("dir", "", "")
	commit := fl.String("commit", "HEAD", "")
	asJSON := fl.Bool("json", false, "")
	rest := args[1:]
	file := ""
	if args[0] == "transitions" && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		file, rest = rest[0], rest[1:]
	}
	if fl.Parse(rest) != nil {
		return 2
	}
	if file == "" {
		file = fl.Arg(0)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", " ")
	switch {
	case args[0] == "import" && *dir != "":
		sha, err := resolve(*dir, *commit)
		if err != nil {
			return fail(err)
		}
		all, err := ParseCommit(*dir, sha)
		if err != nil {
			return fail(err)
		}
		if !*asJSON {
			summarize(out, all)
			return 0
		}
		if err := enc.Encode(Jobs(all, sha)); err != nil {
			return fail(err)
		}
		return 0
	case args[0] == "transitions" && file != "":
		f, err := os.Open(file)
		if err != nil {
			return fail(err)
		}
		defer func() { _ = f.Close() }()
		var rep Replay
		if *dir == "" {
			rep, err = ReplayTransitions(f)
		} else {
			var all []Brief
			if all, err = ParseCommit(*dir, *commit); err == nil {
				rep, err = CheckTransitions(f, all)
			}
		}
		if err != nil {
			return fail(err)
		}
		if *asJSON {
			err = enc.Encode(rep)
		} else {
			for _, m := range rep.Moves {
				verdict := "allowed  " + strings.Join(m.Steps, " > ")
				if !m.Allowed {
					verdict = "differs  " + m.Reason
				}
				_, _ = fmt.Fprintf(out, "%d %s %s %s>%s  %s\n", m.Line, m.TS, m.Brief, m.From, m.To, verdict)
			}
			_, err = fmt.Fprintf(out, "%d first sightings, %d moves: %d allowed, %d differ\n", rep.Seeds, len(rep.Moves), rep.Allowed, rep.Differs)
		}
		if err != nil {
			return fail(err)
		}
		if rep.Differs > 0 {
			return 1
		}
		return 0
	}
	_, _ = fmt.Fprint(errw, usage)
	return 2
}

// Job mirrors control.NewJob.
type Job struct {
	Key       string      `json:"key"`
	Title     string      `json:"title"`
	BriefPath string      `json:"brief_path"`
	Brief     string      `json:"brief"`
	Checks    []api.Check `json:"checks"`
	Gate      string      `json:"gate"`
	Depends   []string    `json:"depends"`
	Done      string      `json:"done,omitempty"`  // commit that delivered it
	Built     bool        `json:"built,omitempty"` // landed, not verified: only its checks are owed
	Hold      string      `json:"hold,omitempty"`  // why it waits for the owner
	Waits     bool        `json:"-"`               // not startable yet, only because of other briefs
}

// Jobs turns the briefs at commit into fleet jobs. A withdrawn brief gets none, so nothing that depends on it runs.
//
// The fleet lets a job start once every key in depends is done, so done must mean exactly what satisfied a
// dependency before: verified or done, or gate human with a recorded pass. A brief that has only landed is marked built:
// it is not built again, its checks run on main, and its dependants wait for that.
func Jobs(all []Brief, commit string) []Job {
	byID := map[string]Brief{}
	for _, b := range all {
		byID[b.ID] = b
	}
	out := []Job{}
	for _, b := range all {
		if b.Status == "withdrawn" {
			continue
		}
		j := Job{Key: b.ID, Title: b.Title, BriefPath: b.Path, Brief: b.Text, Checks: b.Checks, Gate: b.Gate, Depends: []string{}}
		if j.Brief == "" {
			j.Brief = b.Title
		}
		if j.Checks == nil {
			j.Checks = []api.Check{}
		}
		if Unread(j.Checks) != "" {
			j.Gate = "human"
		}
		j.Depends = append(j.Depends, b.Depends...)
		v := Eligible(b, all)
		switch {
		case finished(b) || b.HumanPass:
			j.Done = b.Landed.SHA
			if j.Done == "" {
				j.Done = commit // landed before the searched history: true of this commit too
			}
		case b.Status == "implemented":
			j.Built, j.Hold = true, b.Hold
		case b.Status == "in-progress":
			j.Hold = "in progress under the old tools"
		default:
			j.Waits = v.Waiting
			if v.State != Startable && !v.Waiting {
				j.Hold = v.Reason
			}
			if b.Hold != "" && !strings.Contains(j.Hold, b.Hold) {
				j.Hold = strings.TrimPrefix(j.Hold+"; "+b.Hold, "; ")
			}
			if b.Schema == "" { // an old brief waits for its whole earlier wave
				j.Depends = append(j.Depends, v.On...)
			}
			for _, e := range b.Gates {
				if t, ok := byID[e.Ref]; ok && t.HumanPass && j.Hold == "" {
					j.Hold = "waits for the owner's sign-off of " + e.Ref
				}
				j.Depends = append(j.Depends, e.Ref)
			}
		}
		out = append(out, j)
	}
	return out
}

// summarize prints what could start now and what stops the rest.
func summarize(w io.Writer, all []Brief) {
	status, holds, waits := map[string]int{}, map[string]int{}, map[string]int{}
	var free, approve, held, waiting, other int
	for _, b := range all {
		status[b.Status]++
		if b.Status != "todo" {
			continue
		}
		v := Eligible(b, all)
		if v.Waiting {
			waiting++
			for _, id := range v.On {
				for _, o := range all {
					if o.ID == id {
						waits[o.Status]++
					}
				}
			}
		} else if v.State != Startable {
			other++
		}
		if v.State != Startable {
			continue
		}
		switch {
		case b.Hold != "":
			held++
			for _, k := range b.HoldKinds {
				holds[k]++
			}
		case b.Gate == "model":
			free++
			_, _ = fmt.Fprintln(w, "ready unattended:", b.ID, "tier", b.ExecTier)
		default:
			approve++
		}
	}
	_, _ = fmt.Fprintf(w, "%d briefs: %v\n", len(all), status)
	_, _ = fmt.Fprintf(w, "todo and startable now: %d run and land unattended, %d run and then need the owner's approval (gate human), %d need the owner first %v\n", free, approve, held, holds)
	_, _ = fmt.Fprintf(w, "todo and not startable: %d wait for other briefs (their states: %v), %d for another reason\n", waiting, waits, other)
}
