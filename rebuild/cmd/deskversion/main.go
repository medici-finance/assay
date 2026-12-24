// deskversion reads which release a repository is recorded against and whether its pins agree.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/release"
)

const help = `deskversion — the adopter version marker.

  deskversion --root <consumer-repo> [--releases <dir>] [--fetch] [--release-home <owner/repo>]
  deskversion --version

Reads the umbrella line + per-artifact lines from <root>/.assay-versions and
cross-checks them against the umbrella's composition: <releases>/<umbrella>.yaml
when authored, else derived from the release's checksums.txt — read from
<releases>/<umbrella>.checksums.txt when materialised, else — only under
--fetch — fetched from the release home for that tag, the URL printed to stderr
before contact. Without --fetch the tool never reaches the network.

Exit codes:
  0  known               — one umbrella version, consistent composition
  5  known-inconsistent  — records disagree (the report names which and how);
                           also a command line deskversion cannot parse
  6  could-not-determine — no/unreadable pin, no umbrella line, or unreadable
                           composition manifest (never "assume latest")`

func main() {
	cli.Main("deskversion", func() *cobra.Command {
		return cli.Single("deskversion", "the adopter version marker", help, run,
			cli.Binding{Key: "root", Kind: cli.String, Flag: "root", Default: ".", Usage: "consumer repo root holding .assay-versions"},
			cli.Binding{Key: "releases", Kind: cli.String, Flag: "releases", Default: "",
				Usage: "composition-manifest / materialised-checksums `dir` (default <root>/releases)"},
			cli.Binding{Key: "release-home", Kind: cli.String, Flag: "release-home", Default: release.DefaultHome,
				Usage: "release home `owner/repo` whose checksums.txt derives a composition"},
			cli.Binding{Key: "fetch", Kind: cli.Bool, Flag: "fetch", Default: false,
				Usage: "allow fetching checksums.txt from the release home (default: local files only)"})
	})
}

func run(_ *cobra.Command, v *cli.Values) error {
	if err := kit.StartupGuarded(); err != nil {
		return err
	}
	root := v.String("root")
	src := release.Source{Dir: v.String("releases"), Home: v.String("release-home"), Announce: os.Stderr}
	if src.Dir == "" {
		src.Dir = filepath.Join(root, release.ReleasesDir)
	}
	if v.Bool("fetch") {
		src.Fetch = release.HTTPFetch
	}
	m := release.ReadMarker(root, src)
	fmt.Print(m.Report())
	return kit.Exit(m.State.ExitCode())
}
