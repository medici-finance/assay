// deskavatar writes the App avatars of an organisation as SVG and PNG files.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/avatar"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func main() { os.Exit(kit.PerfRun("deskavatar", nil, os.Args[1:], run)) }

func run(args []string) int {
	fs := flag.NewFlagSet("deskavatar", flag.ContinueOnError)
	org := fs.String("org", "", "org login the avatars are hued from (required)")
	tier := fs.String("tier", "team", "avatar set: team (read+act+review) or family (role suite)")
	out := fs.String("out", "", "output directory (required)")
	sizeList := fs.String("sizes", "512", "comma-separated PNG sizes in px")
	picture := fs.String("avatar", "", "optional org avatar PNG used as the identity field")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: deskavatar --org <login> --tier <team|family> --out <dir> [--sizes 200,512,1000] [--avatar org.png]")
		fs.PrintDefaults()
	}
	if fs.Parse(args) != nil {
		return 2
	}
	if *org == "" || *out == "" {
		fs.Usage()
		return 2
	}
	fail := func(code int, a ...any) int {
		fmt.Fprintln(os.Stderr, append([]any{"deskavatar:"}, a...)...)
		return code
	}
	opts := avatar.Options{}
	var err error
	if opts.Sizes, err = parseSizes(*sizeList); err != nil {
		return fail(2, err)
	}
	if *picture != "" {
		if opts.Avatar, err = os.ReadFile(*picture); err != nil {
			return fail(2, "reading --avatar:", err)
		}
	}
	set, err := avatar.Generate(*org, *tier, opts)
	if lookAlike := new(avatar.ProofError); errors.As(err, &lookAlike) {
		return fail(kit.ExitRefused, err)
	} else if err != nil {
		return fail(1, err)
	}
	if err := write(set, opts.Sizes, *out); err != nil {
		return fail(1, err)
	}
	return 0
}

func write(set []avatar.Avatar, sizes []int, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, a := range set {
		if err := os.WriteFile(filepath.Join(dir, a.App+".svg"), a.SVG, 0o644); err != nil {
			return err
		}
		for _, size := range sizes {
			name := a.App + ".png"
			if len(sizes) > 1 {
				name = fmt.Sprintf("%s-%d.png", a.App, size)
			}
			if err := os.WriteFile(filepath.Join(dir, name), a.PNGs[size], 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func parseSizes(list string) (sizes []int, err error) {
	for word := range strings.SplitSeq(list, ",") {
		if word = strings.TrimSpace(word); word == "" {
			continue
		}
		n, err := strconv.Atoi(word)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("invalid size %q (want positive integers)", word)
		}
		if n > avatar.MaxRenderSize {
			return nil, fmt.Errorf("size %d exceeds the maximum %d px", n, avatar.MaxRenderSize)
		}
		sizes = append(sizes, n)
	}
	if len(sizes) == 0 {
		return nil, errors.New("no sizes given")
	}
	slices.Sort(sizes)
	return slices.Compact(sizes), nil
}
