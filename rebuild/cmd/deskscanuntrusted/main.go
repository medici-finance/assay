// deskscanuntrusted scans inbound text for exfiltration and injection before a model reads it.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/scan"
	"github.com/medici-finance/assay/rebuild/internal/untrustcorpus"
)

const usage = `deskscanuntrusted — deterministic inbound exfil + injection pre-scanner (Layer A).

USAGE:
  deskscanuntrusted --input <file|dir|->  [--format json|human] [--neutralized-out <path>]
  deskscanuntrusted --version

--input             a file (scan its bytes), a directory (a corpus.yaml manifest dir is
                    loaded through the brief-02 generator; otherwise each regular file is
                    scanned), or - for stdin.
--format            json (default) | human.
--neutralized-out   write the neutralised rendering (invisibles escaped, body fenced as
                    inert data) to this path. For a multi-document directory the renderings
                    are concatenated.

A desk stop returns 4 before reading input or writing a rendering.
Exit: 0 checked-clean · 3 checked-failed · 4 could-not-check (fail closed).`

const (
	exitUsage   = 2
	exitFailed  = 3
	exitNotDone = 4
)

func main() { os.Exit(kit.PerfRun("deskscanuntrusted", nil, os.Args[1:], run)) }

func run(args []string) int {
	misuse := func(format string, a ...any) int {
		fmt.Fprintf(os.Stderr, "deskscanuntrusted: "+format+"\n\n%s\n", append(a, usage)...)
		return exitUsage
	}
	flags := map[string]string{"--input": "", "--format": "json", "--neutralized-out": ""}
	showVersion := false
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		_, takesValue := flags[name]
		switch {
		case takesValue && inline:
			flags[name] = value
		case takesValue:
			if i++; i >= len(args) {
				return misuse("%s needs a value", name)
			}
			flags[name] = args[i]
		case args[i] == "--version" || args[i] == "-version":
			showVersion = true
		case args[i] == "-h" || args[i] == "--help" || args[i] == "help":
			fmt.Fprintln(os.Stderr, usage)
			return kit.ExitOK
		default:
			return misuse("unknown argument %q", args[i])
		}
	}
	if showVersion {
		fmt.Println(kit.VersionLine("deskscanuntrusted"))
		return kit.ExitOK
	}
	format := flags["--format"]
	if format != "json" && format != "human" {
		return misuse("--format must be json or human, got %q", format)
	}
	if flags["--input"] == "" {
		return misuse("--input is required")
	}
	fail := func(what string, err error) int {
		fmt.Fprintf(os.Stderr, "deskscanuntrusted: %s%v\n", what, err)
		return exitNotDone
	}
	if err := kit.Guard(); err != nil {
		return fail("could-not-check: ", err)
	}
	verdict, err := scanInput(flags["--input"])
	if err != nil {
		return fail("", err)
	}
	if out := flags["--neutralized-out"]; out != "" {
		if err := os.WriteFile(out, []byte(verdict.Neutralized), 0o600); err != nil {
			return fail("write neutralized-out: ", err)
		}
	}
	if format == "human" {
		fmt.Printf("overall: %s\n", verdict.Overall)
		for _, name := range scan.Families {
			f, markers := verdict.Families[name], "-"
			if len(f.Markers) > 0 {
				markers = strings.Join(f.Markers, ", ")
			}
			fmt.Printf("  %-10s %-16s %s\n", name, f.State, markers)
		}
	} else {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(verdict); err != nil {
			return fail("encode: ", err)
		}
	}
	return map[string]int{scan.StateFailed: exitFailed, scan.StateNotDone: exitNotDone}[verdict.Overall]
}

func scanInput(input string) (v scan.UntrustVerdict, err error) {
	docs, err := documents(input)
	if err != nil {
		return v, err
	}
	// One file keeps its markers in the order they were found; a directory's are sorted.
	if info, err := os.Stat(input); input == "-" || err == nil && !info.IsDir() {
		return scan.Untrusted(docs[0], scan.UntrustOptions{}), nil
	}
	v.Families = map[string]scan.FamilyResult{}
	var texts []string
	for _, doc := range docs {
		one := scan.Untrusted(doc, scan.UntrustOptions{})
		texts = append(texts, one.Neutralized)
		for name, f := range one.Families {
			sum := v.Families[name]
			sum.State = scan.WorseState(sum.State, f.State)
			sum.Markers = append(sum.Markers, f.Markers...)
			v.Families[name] = sum
		}
	}
	for name, f := range v.Families {
		slices.Sort(f.Markers)
		f.Markers = append([]string{}, slices.Compact(f.Markers)...)
		v.Families[name] = f
		v.Overall = scan.WorseState(v.Overall, f.State)
	}
	v.Neutralized = strings.Join(texts, "\n")
	return v, nil
}

// documents reads stdin, one file, the samples of a corpus directory, or every file of any other directory.
func documents(input string) (docs [][]byte, err error) {
	if input == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("read stdin: %w", err)
		}
		return [][]byte{b}, nil
	}
	info, err := os.Stat(input)
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", input, err)
	}
	if !info.IsDir() {
		b, err := os.ReadFile(input)
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", input, err)
		}
		return [][]byte{b}, nil
	}
	table := filepath.Join(input, untrustcorpus.File)
	if _, err := os.Stat(table); err == nil {
		samples, err := untrustcorpus.Load(table)
		if err != nil {
			return nil, fmt.Errorf("load corpus manifest %q: %w", input, err)
		}
		for _, s := range samples {
			docs = append(docs, []byte(s.Text))
		}
		return docs, nil
	}
	entries, err := os.ReadDir(input)
	if err != nil {
		return nil, fmt.Errorf("read dir %q: %w", input, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(input, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", e.Name(), err)
		}
		docs = append(docs, b)
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("no documents to scan under %q", input)
	}
	return docs, nil
}
