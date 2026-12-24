// deskmigrate applies the migrations between two releases to a tree.
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/release"
)

const help = `deskmigrate — the version migration runner.

  deskmigrate --from vX.Y.Z --to vX.Y.Z --root <dir> [--dry-run] [--notes]
  deskmigrate --version

Selects the ordered migrations under <root>/migrations whose [from,to] span lies
within [--from,--to] and applies them idempotently (or previews under --dry-run).

Every run prints the number of migrations SELECTED and the number of planned file
actions, so an empty selection is legible rather than silent.

Exit codes:
  0  applied, or a clean no-op (nothing to do, or already migrated)
  5  refused (bad version range; or no migration covers the span while the tree
     still carries schema: brief-v1 files — the migrations were never vendored in;
     or a command line deskmigrate cannot parse)
  6  could-not-run (a migration file is unreadable or malformed)`

func main() {
	cli.Main("deskmigrate", func() *cobra.Command {
		return cli.Single("deskmigrate", "the version migration runner", help, run,
			cli.Binding{Key: "from", Kind: cli.String, Flag: "from", Default: "", Usage: "from-version (vX.Y.Z)"},
			cli.Binding{Key: "to", Kind: cli.String, Flag: "to", Default: "", Usage: "to-version (vX.Y.Z)"},
			cli.Binding{Key: "root", Kind: cli.String, Flag: "root", Default: ".", Usage: "adopter repo root to migrate"},
			cli.Binding{Key: "dry-run", Kind: cli.Bool, Flag: "dry-run", Default: false, Usage: "preview only; write nothing"},
			cli.Binding{Key: "notes", Kind: cli.Bool, Flag: "notes", Default: false, Usage: "also print each migration's human what-changed body"})
	})
}

func run(cmd *cobra.Command, v *cli.Values) error {
	from, to := v.String("from"), v.String("to")
	if from == "" || to == "" {
		fmt.Fprintln(os.Stderr, "deskmigrate: --from and --to are required")
		return cli.HelpOnError(cmd)
	}
	if err := kit.StartupGuarded(); err != nil {
		return err
	}
	err := migrate(from, to, v.String("root"), v.Bool("dry-run"), v.Bool("notes"))
	if err != nil {
		kit.PrintError(os.Stderr, err)
	}
	return kit.Exit(kit.ExitCodeOf(err))
}

func migrate(from, to, root string, dryRun, notes bool) error {
	dir := filepath.Join(root, release.MigrationsDir)
	all, err := release.LoadMigrations(dir)
	if err != nil {
		return err
	}
	selected, err := release.SelectMigrations(all, from, to)
	if err != nil {
		return err
	}
	mode := "apply"
	if dryRun {
		mode = "dry-run"
	}
	fmt.Printf("%s: %d migration(s) selected for %s -> %s (migrations dir %s)\n", mode, len(selected), from, to, dir)
	if len(selected) == 0 {
		return nothingSelected(from, to, root, dir, len(all))
	}
	for _, m := range selected {
		fmt.Printf("  migration %s (%s -> %s)\n", m.ID, m.From, m.To)
		if notes {
			fmt.Printf("    what changed:\n      %s\n\n", strings.ReplaceAll(m.Notes, "\n", "\n      "))
		}
	}
	actions, err := release.RunMigrations(root, selected, dryRun)
	if err != nil {
		return err
	}
	for _, a := range actions {
		fmt.Printf("  [%s] %s\n", a.Migration, a.Desc)
	}
	fmt.Printf("  %d planned file action(s)\n", len(actions))
	return nil
}

// nothingSelected is a clean no-op only when the tree has no file still on the old brief schema.
func nothingSelected(from, to, root, dir string, known int) error {
	old, err := briefV1Files(root)
	if err != nil {
		return kit.Unverifiable(fmt.Sprintf("deskmigrate: could-not-check whether %s carries brief-v1 files: %v", root, err), nil)
	}
	if len(old) == 0 {
		fmt.Printf("no migrations for %s -> %s (clean no-op) — 0 planned file action(s)\n", from, to)
		return nil
	}
	fmt.Printf("  0 planned file action(s)\n")
	hint := dir + " holds no migration for this span (vendor the release's migrations/ directory into the tree — copy the " +
		"migration files shipped with the target version under " + dir + " — then re-run)."
	if known > 0 {
		hint = dir + " holds migrations, but none falls in this span: the brief-v1 -> brief-v2 migration (0001, v0.28.0 -> v1.0.0) " +
			"lies outside it, so re-running with the same span cannot help. " +
			"Run `statusgen migrate brief-v1-to-v2 --root .` (add --dry-run to preview) from the tree root; it needs " +
			"docs/streams/graph-repos.yaml (schema graph-repos-v1, a cell, and a `self` alias naming this repo) written first, " +
			"and refuses (exit 5) without it."
	}
	example := old[0]
	if rel, err := filepath.Rel(root, example); err == nil {
		example = rel
	}
	return kit.Refusedf("deskmigrate: refusing a silent no-op — no migration covers %s -> %s, but %s carries %d file(s) still on "+
		"`schema: brief-v1` (e.g. %s).\n  %s\n  Exiting non-zero so this is not read as a completed migration.",
		from, to, root, len(old), example, hint)
}

var reBriefV1 = regexp.MustCompile(`(?m)^schema:\s*"?brief-v1"?\s*$`)

func briefV1Files(root string) (found []string, err error) {
	base := filepath.Join(root, "docs", "streams")
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	err = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return err
		}
		raw, err := os.ReadFile(path)
		if reBriefV1.Match(raw) {
			found = append(found, path)
		}
		return err
	})
	slices.Sort(found)
	return found, err
}
