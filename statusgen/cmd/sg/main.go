// Command sg is the rebuild's temporary binary: enough to measure and compare.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/medici-finance/assay/statusgen/cli"
	"github.com/medici-finance/assay/statusgen/convert"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

type row struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	Wave         int      `json:"wave"`
	Effort       string   `json:"effort"`
	Gate         string   `json:"gate"`
	Verified     string   `json:"verified"`
	Reviewed     string   `json:"reviewed"`
	Depends      []string `json:"depends"`
	Value        string   `json:"value"`
	ExecTier     string   `json:"execTier"`
	HomedIn      string   `json:"homedIn"`
	Schema       string   `json:"schema"`
	StreamStatus string   `json:"streamStatus"`
}

// convertRepo is `sg convert --root DIR [--dry-run] [--report FILE] [--holds FILE]...`.
func convertRepo(args []string) error {
	f := flag.NewFlagSet("convert", flag.ExitOnError)
	root := f.String("root", ".", "repository root")
	dry := f.Bool("dry-run", false, "report what would change and write nothing")
	file := f.String("report", "", "write the report here instead of to stdout")
	o := convert.Options{}
	f.Func("holds", "a JSON list of remarks a person decided to hold briefs for; may be given more than once", func(file string) error {
		list, err := convert.ReadHolds(file)
		o.Holds = append(o.Holds, list...)
		return err
	})
	_ = f.Parse(args) // it exits on an error
	o.Dry = *dry
	r, err := convert.Run(context.Background(), *root, o)
	if err != nil {
		return err
	}
	if *file == "" {
		fmt.Print(r)
		return nil
	}
	return os.WriteFile(*file, []byte(r.String()), 0o644)
}

// measures are the verbs only this binary has; everything else is the real command line.
var measures = []string{"rows", "gaps", "links", "registers", "load"}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "convert" {
		if err := convertRepo(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "sg convert:", err)
			os.Exit(1)
		}
		return
	}
	if verb := os.Args[len(os.Args)-1]; !slices.Contains(measures, verb) && !slices.Contains(os.Args, "owners") {
		os.Exit(cli.Main("dev"))
	}
	var o tree.Options
	flag.StringVar(&o.Root, "root", ".", "repository root")
	flag.StringVar(&o.Rev, "rev", "", "read this commit instead of the working tree")
	flag.StringVar(&o.Base, "base", "", "also load the merge base with this ref")
	flag.StringVar(&o.Repo, "repo", "", "owner/name")
	flag.BoolVar(&o.Docs, "docs", false, "also read documents and links")
	flag.Parse()
	start := time.Now()
	t, err := tree.Load(context.Background(), o)
	took := time.Since(start)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sg:", err)
		os.Exit(1)
	}
	e := json.NewEncoder(os.Stdout)
	e.SetEscapeHTML(false)
	show := func(v any) {
		if err := e.Encode(v); err != nil {
			fmt.Fprintln(os.Stderr, "sg:", err)
			os.Exit(1)
		}
	}
	switch flag.Arg(0) {
	case "rows":
		out := []row{}
		for b := range t.Rows() {
			if b.Legacy == nil { // converted: there are no cells to show
				b.Legacy = &tree.Legacy{}
			}
			out = append(out, row{string(b.ID), b.Title, string(b.State.Status), b.Wave, b.Effort, b.Gate, b.Legacy.Verified, b.Legacy.Reviewed,
				b.Depends, b.Value, b.ExecTier, b.HomedIn, b.Schema, b.Stream.Status})
		}
		show(out)
	case "gaps":
		show(t.Gaps)
	case "links":
		for _, d := range t.Docs {
			for _, k := range d.Links {
				if k.OK != fact.Pass {
					fmt.Printf("%s:%d %s %s\n", d.Path, k.Line, k.Target, k.OK)
				}
			}
		}
	case "registers":
		show(t.Reg)
	case "owners": // <path> on the command line, its lines on standard input
		in := bufio.NewScanner(os.Stdin)
		for in.Scan() {
			c, err := t.LineOwner(flag.Arg(1), in.Text())
			if err != nil {
				fmt.Fprintln(os.Stderr, "sg:", err)
				os.Exit(1)
			}
			if c == nil {
				c = &tree.Commit{Hash: "-"}
			}
			fmt.Println(c.Hash)
		}
	case "load":
	default:
		fmt.Fprintln(os.Stderr, "usage: sg [flags] rows|gaps|links|registers|owners|load")
		os.Exit(2)
	}
	fmt.Fprintf(os.Stderr, "%d streams, %d briefs, %d commits, %d docs, %d gaps, %d ms\n",
		len(t.Streams), len(t.ByID), len(t.Git.Commits), len(t.Docs), len(t.Gaps), took.Milliseconds())
}
