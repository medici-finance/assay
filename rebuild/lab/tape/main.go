// Command tape records real runs of the desk tools with their forge traffic, and replays
// one recorded run against the old and the new build side by side.
//
//	tape record  -out DIR -bin OLD  SPEC.json...     run for real, keep the tape
//	tape compare -old OLD -new NEW [-j N] [-v|-secret] CASE...
//	tape show    CASE
//	tape import  -out DIR -keys FILE CASE...         take runs saved by assay-record on a live machine
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: tape record|import|compare|show")
		os.Exit(2)
	}
	base := os.Getenv("TAPE_ROOT")
	if base == "" {
		base = "/home/user/assay-lab"
	}
	lab := Lab{Mirror: base + "/mirror.git", Trees: base + "/trees", Scratch: base + "/scratch"}
	fsx := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	out := fsx.String("out", "", "directory for recorded cases")
	oldBin := fsx.String("old", "/home/user/base/clock", "old binaries")
	newBin := fsx.String("new", "", "new binaries; a tool absent here falls back to the old one")
	jobs := fsx.Int("j", 3, "parallel cases")
	verbose := fsx.Bool("v", false, "print every difference, not only the first three")
	secret := fsx.Bool("secret", false, "sealed set: print pass or fail counts only")
	timeout := fsx.Duration("timeout", 6*time.Minute, "per run")
	stable := fsx.Bool("stable", false, "with record: keep a case only if the old build replays it identically twice")
	expect := fsx.Bool("expect", false, "with record: store the old build's result in the case")
	keys := fsx.String("keys", "", "with import: JSON of lab home files (throwaway App keys) to stand in for the ones that are never saved")
	summary := fsx.String("json", "", "write a JSON summary here")
	fsx.Parse(os.Args[2:])
	switch os.Args[1] {
	case "show":
		c, err := loadCase(fsx.Arg(0))
		check(err)
		fmt.Printf("%s %s\nsource=%s commit=%s note=%s requests=%d\n", c.Tool, strings.Join(c.Args, " "), c.Source, c.Commit, c.Note, len(c.Tape))
		for _, e := range c.Tape {
			fmt.Printf("  %s %.200s -> %d (%d bytes)\n", e.Method, e.URL, e.Status, len(e.Response))
		}
		r, _, err := lab.run(c, []string{*oldBin}, true, *timeout)
		check(err)
		fmt.Printf("--- exit %d\n--- stdout\n%s\n--- stderr\n%s\n--- files %d\n", r.Exit, r.Stdout, r.Stderr, len(r.Files))
		for k, v := range r.Files {
			fmt.Printf("* %s\n%.2000s\n", k, v)
		}
	case "record":
		var specs []Case
		for _, f := range fsx.Args() {
			b, err := os.ReadFile(f)
			check(err)
			var s []Case
			check(json.Unmarshal(b, &s))
			specs = append(specs, s...)
		}
		each(specs, *jobs, func(c Case) {
			if c.Clock == 0 {
				c.Clock = time.Now().Unix()
			}
			_, tape, err := lab.run(c, []string{*oldBin}, false, *timeout)
			if err != nil {
				fmt.Printf("FAIL %s: %v\n", c.ID, err)
				return
			}
			c.Tape = tape
			if *stable {
				a, _, e1 := lab.run(c, []string{*oldBin}, true, *timeout)
				b, _, e2 := lab.run(c, []string{*oldBin}, true, *timeout)
				if e1 != nil || e2 != nil {
					fmt.Printf("UNSTABLE %s: %v %v\n", c.ID, e1, e2)
					return
				}
				if d := diff(a, b); len(d) > 0 || len(a.Misses) > 0 {
					fmt.Printf("UNSTABLE %s misses=%d %s\n", c.ID, len(a.Misses), strings.Join(d, "\n"))
					return
				}
				fmt.Printf("ok %s exit=%d requests=%d\n", c.ID, a.Exit, len(tape))
			}
			if *expect {
				r, _, err := lab.run(c, []string{*oldBin}, true, *timeout)
				if err != nil {
					fmt.Printf("FAIL %s: %v\n", c.ID, err)
					return
				}
				c.Expect = r
			}
			check(saveCase(filepath.Join(*out, c.ID+".json.gz"), c))
		})
	case "import":
		var stand map[string]string
		if *keys != "" {
			b, err := os.ReadFile(*keys)
			check(err)
			check(json.Unmarshal(b, &stand))
		}
		var cases []Case
		live := map[string]Live{}
		for _, f := range expand(fsx.Args()) {
			c, l, err := loadLive(f)
			check(err)
			live[c.ID] = l
			for k, v := range stand {
				if _, ok := c.Home[k]; !ok && strings.HasSuffix(k, ".pem") {
					if c.Home == nil {
						c.Home = map[string]string{}
					}
					c.Home[k] = v
				}
			}
			cases = append(cases, c)
		}
		each(cases, *jobs, func(c Case) {
			why := live[c.ID].replays(lab, c, *oldBin, *timeout)
			if why != "" {
				fmt.Printf("SKIP %s: %s\n", c.ID, strings.ReplaceAll(why, "\n", "\n   "))
				return
			}
			check(saveCase(filepath.Join(*out, c.ID+".json.gz"), c))
			fmt.Printf("ok %s exit=%d requests=%d\n", c.ID, live[c.ID].Exit, len(c.Tape))
		})
	case "compare":
		var cases []Case
		for _, f := range expand(fsx.Args()) {
			c, err := loadCase(f)
			check(err)
			cases = append(cases, c)
		}
		type row struct {
			Case, Tool, Source, Verdict string
			Diffs                       []string `json:",omitempty"`
			OldMs, NewMs                int64
		}
		var mu sync.Mutex
		var rows []row
		each(cases, *jobs, func(c Case) {
			r := row{Case: c.ID, Tool: c.Tool, Source: c.Source, Verdict: "same"}
			a, e1 := c.Expect, error(nil)
			if a == nil {
				a, _, e1 = lab.run(c, []string{*oldBin}, true, *timeout)
			}
			b, _, e2 := lab.run(c, []string{*newBin, *oldBin}, true, *timeout)
			switch {
			case e1 != nil:
				r.Verdict, r.Diffs = "could-not-check", []string{e1.Error()}
			case e2 != nil:
				r.Verdict, r.Diffs = "different", []string{e2.Error()}
			default:
				r.OldMs, r.NewMs = a.Wall.Milliseconds(), b.Wall.Milliseconds()
				if r.Diffs = diff(a, b); len(r.Diffs) > 0 {
					r.Verdict = "different"
				}
			}
			mu.Lock()
			defer mu.Unlock()
			rows = append(rows, r)
			if *secret {
				return
			}
			fmt.Printf("%-9s %s  old %dms new %dms\n", r.Verdict, r.Case, r.OldMs, r.NewMs)
			n := len(r.Diffs)
			if !*verbose && n > 3 {
				n = 3
			}
			for _, d := range r.Diffs[:n] {
				fmt.Println("   " + strings.ReplaceAll(d, "\n", "\n   "))
			}
		})
		sort.Slice(rows, func(i, j int) bool { return rows[i].Case < rows[j].Case })
		tally := map[string][2]int{}
		bad := 0
		for _, r := range rows {
			t := tally[r.Tool]
			t[1]++
			if r.Verdict == "same" {
				t[0]++
			} else {
				bad++
			}
			tally[r.Tool] = t
		}
		var ts []string
		for t := range tally {
			ts = append(ts, t)
		}
		sort.Strings(ts)
		for _, t := range ts {
			fmt.Printf("%s: %d of %d the same\n", t, tally[t][0], tally[t][1])
		}
		if *summary != "" {
			if *secret {
				for i := range rows {
					rows[i].Diffs = nil
				}
			}
			b, _ := json.MarshalIndent(rows, "", " ")
			check(os.WriteFile(*summary, b, 0o644))
		}
		if bad > 0 {
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "tape: unknown verb", os.Args[1])
		os.Exit(2)
	}
}

func each(cs []Case, n int, f func(Case)) {
	ch := make(chan Case)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			for c := range ch {
				f(c)
			}
		})
	}
	for _, c := range cs {
		ch <- c
	}
	close(ch)
	wg.Wait()
}

func expand(args []string) (out []string) {
	for _, a := range args {
		if fi, err := os.Stat(a); err == nil && fi.IsDir() {
			m, _ := filepath.Glob(a + "/*.json.gz")
			out = append(out, m...)
		} else {
			out = append(out, a)
		}
	}
	return out
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "tape:", err)
		os.Exit(1)
	}
}
