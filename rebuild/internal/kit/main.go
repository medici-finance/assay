package kit

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// Command is one binary. Main does everything around Run in the order README.md gives.
type Command struct {
	Name  string
	Verbs []string // the verbs a performance record may name
	// Usage is printed for help (exit 0) and for no arguments (exit 5). When empty, Run sees every argument itself.
	Usage string
	// NoStartup leaves the roster echo and the activation check to Run, through Startup, or out.
	NoStartup bool
	// NoGuard skips the stop flags and the unpinned warning, NeedsLoop also refuses a session without a known loop.
	NoGuard, NeedsLoop bool
	// NoRelease drops the release tag from the version line.
	NoRelease bool
	// Trace accepts --trace anywhere before "--".
	Trace bool
	// Report prints a failure; ReportError when nil.
	Report func(io.Writer, error)
	// Admit may still refuse once the stop flags are clear, before the unpinned warning.
	Admit func(args []string) error
	Run   func(args []string) error
	// RunMeasured replaces Run for a command whose flags select the context of its performance record.
	RunMeasured func(args []string, selected func(perfrec.Context)) error
}

// Main runs c as this process and never returns.
func Main(c Command) {
	if c.RunMeasured == nil {
		os.Exit(PerfRun(c.Name, c.Verbs, os.Args[1:], c.run))
	}
	ctx := perfrec.ResolveContext(perfrec.ContextInput{})
	os.Exit(PerfRunMeasured(c.Name, c.Verbs, os.Args[1:], func(args []string, s *perfrec.Session) (int, perfrec.Context) {
		c.Run = func(args []string) error {
			return c.RunMeasured(args, func(p perfrec.Context) {
				if ctx = p; s != nil {
					s.SelectContext(p)
				}
			})
		}
		return c.run(args), ctx
	}))
}

func (c Command) run(args []string) int {
	if !c.NoStartup && !Startup(os.Stderr) {
		return ExitUnverifiable
	}
	err := c.prologue(args)
	if err == nil {
		if c.Trace {
			args = TakeTraceFlag(args)
		}
		err = c.Run(args)
	}
	if _, silent := exitOf(err); err != nil && !silent {
		if c.Report != nil {
			c.Report(os.Stderr, err)
		} else {
			ReportError(os.Stderr, err)
		}
	}
	return ExitCodeOf(err)
}

func (c Command) prologue(args []string) error {
	if c.Usage != "" {
		if len(args) == 1 && in(args[0], "--version", "-version") {
			fmt.Println(c.VersionLine())
			return Exit(ExitOK)
		}
		if len(args) == 0 || in(args[0], "-h", "--help", "help") {
			fmt.Fprintln(os.Stderr, c.Usage)
			if len(args) == 0 {
				return Exit(ExitRefused)
			}
			return Exit(ExitOK)
		}
	}
	if c.NoGuard {
		return nil
	}
	if err := Guard(); err != nil {
		return err
	}
	if c.NeedsLoop {
		if err := RequireLoopIdentity(c.Name); err != nil {
			return err
		}
	}
	if c.Admit != nil {
		if err := c.Admit(args); err != nil {
			return err
		}
	}
	WarnIfUnpinned(os.Stderr)
	return nil
}

// VersionLine is what --version prints.
func (c Command) VersionLine() string {
	if c.NoRelease {
		sha, built := Version()
		return fmt.Sprintf("%s sourceSHA=%s builtAt=%s", c.Name, sha, built)
	}
	return VersionLine(c.Name)
}

// Startup selects the write class, echoes the roster and checks activation. On false the command exits 6.
func Startup(w io.Writer) bool {
	SetToolClass(ClassForTool(false))
	EchoEffectiveConfig(w)
	return CheckVerbActivation(w)
}

func isHelp(arg string) bool { return in(arg, "-h", "-help", "--help") }

// HelpOnly is "<verb> --help" and nothing more.
func HelpOnly(args []string) bool { return len(args) == 2 && !isHelp(args[0]) && isHelp(args[1]) }

func UsageHelp(args []string) bool {
	return len(args) > 0 && in(args[0], "help", "-h", "--help") || HelpOnly(args)
}

// ErrHelpRequested ends a verb whose help has been printed.
var ErrHelpRequested = &DeskError{Code: ExitOK, Msg: "help requested"}

func IsHelpRequest(err error) bool {
	return errors.Is(err, flag.ErrHelp) || errors.Is(err, ErrHelpRequested)
}

// StartupGuarded is Startup, the stop flags and the unpinned warning, for tools that parse their flags first.
// It prints what it refuses.
func StartupGuarded() error {
	if !Startup(os.Stderr) {
		return Exit(ExitUnverifiable)
	}
	if err := Guard(); err != nil {
		PrintError(os.Stderr, err)
		return Exit(ExitCodeOf(err))
	}
	WarnIfUnpinned(os.Stderr)
	return nil
}
