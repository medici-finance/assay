package brief

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

const usage = `fleet briefs import --dir D [--commit C] [--repo OWNER/NAME] [--branches] [--json]
      briefs at a commit as jobs (--json: the jobs; else a summary)
      --branches also asks the remote for its branches: one named after a brief is a claim on it
`

// Main runs the briefs commands. Exit status: 0 done, 2 could not run.
func Main(args []string) int { return run(args, os.Stdout, os.Stderr) }

func run(args []string, out, errw io.Writer) int {
	fl := flag.NewFlagSet("briefs", flag.ContinueOnError)
	fl.SetOutput(errw)
	fl.Usage = func() { _, _ = fmt.Fprint(errw, usage) }
	dir := fl.String("dir", "", "")
	commit := fl.String("commit", "HEAD", "")
	repo := fl.String("repo", "", "")
	remote := fl.Bool("branches", false, "")
	asJSON := fl.Bool("json", false, "")
	if len(args) == 0 || args[0] != "import" {
		fl.Usage()
		return 2
	}
	if fl.Parse(args[1:]) != nil {
		return 2
	}
	if *dir == "" || fl.NArg() > 0 {
		fl.Usage()
		return 2
	}
	var branches []string
	var err error
	if *remote {
		var out string
		if out, err = git(context.Background(), *dir, "ls-remote", "--heads", "origin"); err == nil {
			branches = forge.BranchNames(out)
		}
	}
	var b *Board
	if err == nil {
		b, err = Read(context.Background(), *dir, *commit, *repo, branches)
	}
	if err == nil && *asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", " ")
		err = enc.Encode(b.Jobs())
	} else if err == nil {
		b.summarize(out)
	}
	if err != nil {
		_, _ = fmt.Fprintln(errw, "fleet briefs:", err)
		return 2
	}
	return 0
}
