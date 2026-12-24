package kit

import "os"

type namedError struct {
	name string
	error
}

func (e namedError) Error() string { return e.name + ": " + e.error.Error() }
func (e namedError) Unwrap() error { return e.error }

// Named makes what run fails with start with the command's name. The stop flags' refusal, which comes first, does not.
func Named(name string, run func([]string) error) func([]string) error {
	return func(args []string) error {
		if err := run(args); err != nil {
			return namedError{name, err}
		}
		return nil
	}
}

// StartupOrHelp is Startup for a command whose help screen shows no roster values.
func StartupOrHelp(args []string) bool {
	if !UsageHelp(args) {
		return Startup(os.Stderr)
	}
	SetToolClass(ClassForTool(false))
	EchoConfigHelpNotice(os.Stderr)
	return CheckVerbActivation(os.Stderr)
}
