// desksourceguard refuses to compile a desk-tools source tree that is not the pinned commit.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const usage = `desksourceguard — refuse to compile a desk-tools source tree that is not the pinned commit

  desksourceguard --source <dir> [--repo-root <dir>] [--platform <os-arch>]

  --source     the materialised assay checkout (the directory holding .git),
               as produced by the consumer's desk-tools install action
  --repo-root  the consumer repo root that holds .assay-versions (default ".")
  --platform   override the artifact suffix (default: this binary's os-arch)

Exit: 0 pinned source agrees · 5 a check failed · 6 a precondition was unreadable.
`

const sourceArtifact = "desk-tools-source"

var (
	reCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)
	reStamp  = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
)

func main() { os.Exit(kit.PerfRun("desksourceguard", nil, os.Args[1:], run)) }

func run(args []string) int {
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-version") {
		fmt.Println(kit.VersionLine("desksourceguard"))
		return kit.ExitOK
	}
	fs := flag.NewFlagSet("desksourceguard", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	source := fs.String("source", "", "materialised assay checkout")
	repoRoot := fs.String("repo-root", ".", "consumer repo root holding .assay-versions")
	platform := fs.String("platform", "", "artifact platform suffix (default: this binary's)")
	if fs.Parse(args) != nil {
		return kit.ExitUnverifiable
	}
	if *source == "" {
		fmt.Fprint(os.Stderr, usage)
		fmt.Fprintln(os.Stderr, "desksourceguard: --source is required — there is nothing to verify without it")
		return kit.ExitUnverifiable
	}
	err := error(nil)
	if *platform == "" {
		*platform, err = hostPlatform()
	}
	if err == nil {
		err = verify(*source, filepath.Join(*repoRoot, kit.AssayVersionsFile), *platform)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "desksourceguard: "+err.Error())
	}
	return kit.ExitCodeOf(err)
}

func hostPlatform() (string, error) {
	for _, part := range []struct {
		name, value string
		published   []string
	}{{"GOARCH", runtime.GOARCH, []string{"amd64", "arm64"}}, {"GOOS", runtime.GOOS, []string{"linux", "darwin"}}} {
		if !slices.Contains(part.published, part.value) {
			return "", kit.Unverifiable("unsupported "+part.name+" "+part.value+
				" — no desk-tools artifact is published for it, so no pin can be read", nil)
		}
	}
	return runtime.GOOS + "-" + runtime.GOARCH, nil
}

type pin struct{ artifact, tag, digest string }

// readPin returns the pin of the first of names that the file has a line for.
func readPin(file string, names ...string) (*pin, error) {
	for _, name := range names {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, kit.Unverifiable("cannot read "+file+" — the pin file is the only record of which release this consumer runs", err)
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, name+" ") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 3 {
				return nil, kit.Unverifiable(fmt.Sprintf("malformed %q pin in %s: %q — expected `<artifact> <tag> <digest>`", name, file, line), nil)
			}
			return &pin{name, fields[1], fields[2]}, nil
		}
	}
	return nil, nil
}

func verify(source, file, platform string) error {
	names := kit.DeskToolsPlatformArtifacts(platform)
	if len(names) == 0 {
		return kit.Unverifiable(fmt.Sprintf("no desk-tools binary pin can be read for platform %q from %s — it is not an `<os>-<arch>` "+
			"token, so it names no desk-tools release line", platform, file), nil)
	}
	binaries, err := readPin(file, names...)
	if err != nil {
		return err
	}
	if binaries == nil {
		return kit.Unverifiable(fmt.Sprintf("no %s pin in %s (looked for the lines %s)", names[0], file, strings.Join(names, ", ")), nil)
	}
	tree, err := readPin(file, sourceArtifact)
	if err != nil {
		return err
	}
	stamp := kit.SourceSHA
	switch {
	case tree == nil:
		return kit.Unverifiable("no "+sourceArtifact+" pin in "+file, nil)
	case tree.tag != binaries.tag:
		return kit.Refusedf("pin split: %s names tag %s but %s names tag %s in %s. The source and the binaries must come from ONE "+
			"release; bump both lines together.", sourceArtifact, tree.tag, binaries.artifact, binaries.tag, file)
	case !reCommit.MatchString(tree.digest):
		return kit.Unverifiable(fmt.Sprintf("%s pin in %s holds %q, which is not a full 40-hex commit SHA. An abbreviated or non-SHA "+
			"anchor can be re-resolved, which is the whole point of the pin.", sourceArtifact, file, tree.digest), nil)
	case stamp == "":
		return kit.Unverifiable("this desksourceguard binary carries no SourceSHA stamp — it is an unstamped local build "+
			"(`go run`/`go build` without the release -ldflags), so it cannot bind the source pin to a hash-verified artifact. "+
			"Run the binary from the pinned release tarball.", nil)
	case !reStamp.MatchString(stamp):
		return kit.Unverifiable(fmt.Sprintf("this binary's SourceSHA stamp %q is not >=7 hex characters — too weak to bind a commit", stamp), nil)
	case !strings.HasPrefix(tree.digest, stamp):
		return kit.Refusedf("binary/source pin disagreement: the sha256-verified desk-tools binaries were built from commit %s…, but %s "+
			"pins commit %s in %s. The pinned source is NOT the source these binaries came from.", stamp, sourceArtifact, tree.digest, file)
	}
	head, err := headOf(source)
	if err != nil {
		return kit.Unverifiable("cannot resolve HEAD of the materialised source at "+source+
			" — without it the compiled tree cannot be identified", err)
	}
	if err := checkCommit(source, head); err != nil {
		return err
	}
	if head != tree.digest {
		return kit.Refusedf("SOURCE PIN MISMATCH: the tree materialised at %s is commit %s, but %s pins %s (tag %s) in %s.\n"+
			"A release tag is a mutable ref. Either that tag has been REPOINTED since the pin was reviewed — in which case the tree "+
			"about to be compiled is not the reviewed one, and this is a supply-chain event, not a chore — or the pin is stale and "+
			"must be bumped deliberately. This guard refuses rather than compile an unreviewed tree.",
			source, head, sourceArtifact, tree.digest, tree.tag, file)
	}
	fmt.Printf("desksourceguard: OK — %s at %s\n", tree.tag, head)
	fmt.Printf("  source pin (%s)   : %s\n", file, tree.digest)
	fmt.Printf("  materialised HEAD    : %s\n", head)
	fmt.Printf("  binary stamp SourceSHA: %s (from the sha256-verified tarball)\n", stamp)
	return nil
}

func checkCommit(dir, head string) error {
	if reCommit.MatchString(head) {
		return nil
	}
	return kit.Unverifiable(fmt.Sprintf("git reported a HEAD that is not a 40-hex commit for %s: %q", dir, head), nil)
}

func headOf(dir string) (string, error) {
	repo, err := git.Open(dir)
	if err != nil {
		return "", err
	}
	return repo.Resolve("HEAD")
}
