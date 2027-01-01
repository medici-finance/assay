// Package cli is the command line: one table of commands, one table of flags, and the glue
// between the tree and what is asked of it. Everything that decides lives elsewhere.
//
// Every command answers with its exit code: yes, no, or could not check.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/statusgen/child"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Exit codes. A caller that sees Unchecked must not read it as either answer.
const (
	Yes       = 0
	No        = 1
	Unchecked = 2
	Refused   = 5 // the trust configuration, a migration, or this build for the repository, was refused
)

// Command is one row of the table. It is reached by its name, or by its flag spelling.
type Command struct {
	Name  string
	Flag  string // the older spelling: --flag selects the command
	Takes string // the flags it reads, beyond the common ones
	Doc   string
	Run   func(*Call) int
	Here  bool   // whoever asks is on this computer, and nothing of the answer goes into the repository
	Write bool   // it changes the repository, so a flag it does not know stops it
	Args  int    // how many positional arguments it takes; -1 = any
	Gone  string // why it cannot run: what replaced it
}

// Call is one invocation. Nothing below it touches the process.
type Call struct {
	Options
	Command  *Command
	Args     []string
	Version  string
	Ctx      context.Context
	In       io.Reader
	Out, Err io.Writer
	Env      []string
	// Ask runs a read of the forge; nil = the installed read verb.
	Ask func(ctx context.Context, name string, args ...string) ([]byte, error)
	Now time.Time // zero = the time of each read
	set map[string]bool

	told  map[string]bool // problems of other briefs that were shown
	trees []*tree.Tree    // what this call read

	receipt *forge.Receipt // of its reads of the forge, when --inputs asks
}

// Main runs the process's own command line. After a Ctrl-C it ends by that signal, so that no caller
// takes what it said for an answer.
func Main(version string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c := &Call{Version: version, Ctx: ctx, In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Env: os.Environ()}
	code := c.Do(os.Args[1:])
	if ctx.Err() == nil {
		return code
	}
	stop()
	child.End(syscall.SIGINT)
	return Unchecked
}

// Do runs one command line.
func (c *Call) Do(args []string) int {
	out := &outlet{Writer: c.Out}
	c.Out = out
	code := c.do(args)
	for _, t := range c.trees {
		if err := t.Broken(); err != nil { // somebody asked for it after the tree was there
			code = max(code, c.fail("%s: not everything was read, so this may be wrong: %v", t.Root, err))
			break
		}
	}
	if out.err != nil {
		return c.fail("the answer could not be written: %v", out.err)
	}
	return code
}

func (c *Call) do(args []string) int {
	table := commands()
	c.set = map[string]bool{}
	name := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name, args = args[0], args[1:]
		i := slices.IndexFunc(table, func(x Command) bool { return x.Name == name })
		if i < 0 {
			return c.fail("there is no command %q; run `statusgen help`", name)
		}
		if c.Command = &table[i]; c.Command.Gone != "" { // its flags are gone with it
			return c.fail("%s %s", name, c.Command.Gone)
		}
	}
	for _, r := range replaced {
		for name := range strings.FieldsSeq(r.names) {
			if r.in == onEnv && c.env(name) != "" {
				c.note("%s is set and nothing reads it: %s", name, r.instead)
			}
		}
	}
	fs := c.flags(table)
	for { // flags and positional arguments may come in any order
		err := fs.Parse(args)
		if errors.Is(err, flag.ErrHelp) {
			c.help(table)
			return Yes
		}
		if err != nil {
			return Unchecked // the flag package has said what is wrong
		}
		if fs.NArg() == 0 {
			break
		}
		c.Args, args = append(c.Args, fs.Arg(0)), fs.Args()[1:]
	}
	refused := Yes
	fs.Visit(func(f *flag.Flag) {
		c.set[f.Name] = true
		if why, ok := f.Value.(gone); ok {
			refused = c.fail("--%s %s", f.Name, why)
		}
	})
	if refused != Yes {
		return refused
	}
	if c.Command == nil {
		name = c.pick(table)
	}
	if c.Command.Gone != "" {
		return c.fail("%s %s", c.Command.Name, c.Command.Gone)
	}
	if code := c.misused(name != ""); code != Yes {
		return code
	}
	if n := c.Command.Args; n >= 0 && len(c.Args) > n {
		return c.fail("unexpected argument %q", c.Args[n])
	}
	if len(c.Roots) == 0 {
		c.Roots = []string{"."}
	}
	return c.Command.Run(c)
}

// pick finds the command a flag names, or a name that follows the flags; without either it is
// the board. It returns the name when there was one.
func (c *Call) pick(table []Command) (name string) {
	c.Command = &table[0]
	if len(c.Args) > 0 {
		if i := slices.IndexFunc(table, func(x Command) bool { return x.Name == c.Args[0] }); i >= 0 {
			name, c.Command, c.Args = c.Args[0], &table[i], c.Args[1:]
			return name
		}
	}
	for i := range table {
		if f := table[i].Flag; f != "" && c.set[f] {
			c.Command = &table[i]
			return ""
		}
	}
	return name
}

// misused finds flags the command does not read. In the older spelling callers pass flags along
// that never mattered, so there it is only said. A command that writes stops: its caller may have
// meant one that only reads.
func (c *Call) misused(strict bool) int {
	known := strings.Fields(c.Command.Takes + " " + common + " " + c.Command.Flag)
	var extra []string
	for name := range c.set {
		if why := swapped(c.Command.Name, name); why != "" {
			return c.fail("--%s %s", name, why)
		}
		if !slices.Contains(known, name) {
			extra = append(extra, "--"+name)
		}
	}
	if len(extra) == 0 {
		return Yes
	}
	slices.Sort(extra)
	if !strict && c.Command.Write {
		spelled := "without a command statusgen writes STATUS.md; it"
		if c.Command.Flag != "" {
			spelled = "--" + c.Command.Flag
		}
		return c.fail("%s does not take %s, so nothing was written", spelled, strings.Join(extra, ", "))
	}
	if !strict {
		c.note("%s has no effect here", strings.Join(extra, ", "))
		return Yes
	}
	return c.fail("%s does not take %s", c.Command.Name, strings.Join(extra, ", "))
}

func (c *Call) help(table []Command) {
	if c.Command != nil {
		c.print("statusgen %s: %s\n\nFlags:\n", c.Command.Name, c.Command.Doc)
		fs := c.flags(table)
		for _, name := range strings.Fields(c.Command.Takes + " " + common) {
			if f := fs.Lookup(name); f != nil {
				c.print("  --%-26s %s\n", name, f.Usage)
			}
		}
		return
	}
	c.print("usage: statusgen <command> [flags]\n\nExit codes: 0 yes, 1 no, 2 could not check.\nWithout a command it writes STATUS.md.\n\nCommands:\n")
	for _, x := range table {
		if x.Gone == "" && x.Doc != "" {
			c.print("  %-22s %s\n", x.Name, x.Doc)
		}
	}
	c.print("\nThe same commands as flags, for scripts that use them so:\n")
	for _, x := range table {
		if x.Gone == "" && x.Flag != "" {
			c.print("  --%-26s %s\n", x.Flag, x.Name)
		}
	}
	c.print("\nFlags:\n")
	c.flags(table).VisitAll(func(f *flag.Flag) {
		if f.Usage != "" {
			c.print("  --%-26s %s\n", f.Name, f.Usage)
		}
	})
}

// fail says why nothing was checked.
func (c *Call) fail(format string, a ...any) int {
	c.warn("statusgen: "+format+"\n", a...)
	for _, x := range a {
		if err, ok := x.(error); ok && errors.As(err, new(refusal)) {
			return Refused
		}
	}
	return Unchecked
}

func (c *Call) note(format string, a ...any) { c.warn("NOTICE: "+format+"\n", a...) }

func (c *Call) say(format string, a ...any) { c.print(format+"\n", a...) }

// print is part of the answer; Do fails the command when any of it cannot be written.
func (c *Call) print(format string, a ...any) { _, _ = fmt.Fprintf(c.Out, format, a...) }

// warn has nowhere to report its own failure.
func (c *Call) warn(format string, a ...any) { _, _ = fmt.Fprintf(c.Err, format, a...) }

// outlet remembers that a write failed: a cut-off answer with exit 0 would read as a whole one.
type outlet struct {
	io.Writer
	err error
}

func (w *outlet) Write(b []byte) (int, error) {
	n, err := w.Writer.Write(b)
	if err != nil {
		w.err = err
	}
	return n, err
}

func (c *Call) env(name string) string {
	for _, kv := range slices.Backward(c.Env) {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			return v
		}
	}
	return ""
}
