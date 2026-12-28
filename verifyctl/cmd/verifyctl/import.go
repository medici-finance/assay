package main

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/verifyctl/importer"
)

// importBrief converts a brief's Verify table into check files. Rows it cannot convert
// are printed and listed in the checks directory; they are not an error.
func importBrief(args []string) error {
	im := &importer.Importer{Siblings: map[string]importer.Sibling{}, Guards: map[string]string{}}
	fl := flag.NewFlagSet("import", flag.ExitOnError)
	brief := fl.String("brief", "", "brief to import, relative to -root")
	fl.StringVar(&im.Root, "root", ".", "checkout of the repository the brief is in")
	fl.StringVar(&im.Repo, "repo", "", "owner/name of that repository")
	out := fl.String("out", "", "checkout the files are written to; default -root")
	base := fl.String("base", "", "delivery base commit; leave out if it is not recorded")
	head := fl.String("head", "", "delivery head commit; without it no delivery.yaml is written")
	tools := fl.String("tools", "", "file listing the runner image's programs; default the built-in list")
	fl.StringVar(&im.Image, "image", "verify-runner", "runner image name")
	fl.DurationVar(&im.Timeout, "timeout", 10*time.Minute, "timeout of every check")
	amend := fl.String("amend", "", "JSON file {row: {command, expect, reason}} that replaces cells of rows which are wrong as they stand")
	fl.Func("sibling", "owner/name@at, a repository checks may read as ../name. at is pin:<file> or main. Its checkout is beside -root. Repeatable", func(s string) error {
		repo, at, ok := strings.Cut(s, "@")
		if !ok || at == "" {
			return fmt.Errorf("%q is not owner/name@at", s)
		}
		im.Siblings[filepath.Base(repo)] = importer.Sibling{Repo: repo, At: at}
		return nil
	})
	fl.Func("guard", "row=reason, a check that may already pass at the base. Repeatable", func(s string) error {
		row, why, ok := strings.Cut(s, "=")
		if !ok || strings.TrimSpace(why) == "" {
			return fmt.Errorf("%q is not row=reason", s)
		}
		im.Guards[row] = why
		return nil
	})
	_ = fl.Parse(args)
	if *brief == "" || im.Repo == "" {
		return fmt.Errorf("-brief and -repo are required")
	}
	if *base != "" && *head == "" {
		return fmt.Errorf("-base needs -head")
	}
	root, err := filepath.Abs(im.Root)
	if err != nil {
		return err
	}
	im.Root = root
	for name, s := range im.Siblings {
		s.Dir = filepath.Join(filepath.Dir(root), name)
		im.Siblings[name] = s
	}
	list := importer.DefaultTools
	if *tools != "" {
		raw, err := os.ReadFile(*tools)
		if err != nil {
			return err
		}
		list = string(raw)
	}
	im.Tools = importer.ParseTools(list)
	if *out == "" {
		*out = root
	}

	if *amend != "" {
		raw, err := os.ReadFile(*amend)
		if err != nil {
			return err
		}
		if err := yaml.UnmarshalStrict(raw, &im.Amend); err != nil {
			return fmt.Errorf("%s: %w", *amend, err)
		}
	}

	text, err := os.ReadFile(filepath.Join(root, *brief))
	if err != nil {
		return err
	}
	res, err := im.Import(filepath.ToSlash(filepath.Clean(*brief)), string(text))
	if err != nil {
		return err
	}
	var delivery *importer.Delivery
	if *head != "" {
		delivery = &importer.Delivery{Base: *base, Head: *head}
	}
	stale, err := res.Write(*out, delivery)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(res.Files)) {
		fmt.Printf("wrote %s/%s\n", res.Dir, name)
	}
	for _, id := range res.Main {
		fmt.Printf("main %s reads a repository that no pin covers\n", id)
	}
	for _, r := range res.Skipped {
		for _, why := range r.Reasons {
			fmt.Printf("row %s not converted (%s): %s\n", r.ID, why.Kind, why.Detail)
		}
	}
	if delivery == nil {
		fmt.Println("no delivery.yaml: the delivering change was not given, so nothing will run")
	}
	if len(stale) > 0 {
		return fmt.Errorf("these files are no longer produced by the brief; delete them if that is intended: %s", strings.Join(stale, " "))
	}
	return nil
}
