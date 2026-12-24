package cli

import (
	"context"
	"flag"
	"slices"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// The flags every command accepts to describe the work it is part of. They never affect what a command does.
var perfNames = []string{"perf-profile", "perf-session-id", "perf-agent-id", "perf-parent-agent-id",
	"perf-parent-invocation-id", "perf-loop-role", "perf-role", "perf-work"}

type perfKey struct{}

func BindPerformance(cmd *cobra.Command) {
	fs := cmd.PersistentFlags()
	for _, name := range perfNames {
		if fs.Lookup(name) != nil {
			continue
		}
		if name == "perf-work" {
			fs.StringArray(name, nil, "local performance work reference (bounded JSON object; repeats replace inherited work)")
		} else {
			fs.String(name, "", "optional local performance context (never operational authority)")
		}
	}
}

func perfSet(in *perfrec.ContextInput, name, value string) {
	if name == "perf-work" {
		in.Work, in.WorkPresent = append(in.Work, value), true
		return
	}
	*map[string]*perfrec.Value{
		"perf-profile": &in.Profile, "perf-session-id": &in.SessionID, "perf-agent-id": &in.AgentID,
		"perf-parent-agent-id": &in.ParentAgentID, "perf-parent-invocation-id": &in.ParentInvocationID,
		"perf-loop-role": &in.DeskRole, "perf-role": &in.Role,
	}[name] = perfrec.Value{Value: value, Present: true}
}

func PerformanceInput(cmd *cobra.Command) perfrec.ContextInput {
	var in perfrec.ContextInput
	fs := cmd.Root().PersistentFlags()
	for _, name := range perfNames {
		f := fs.Lookup(name)
		if f == nil || !f.Changed {
			continue
		}
		if name == "perf-work" {
			in.Work, _ = fs.GetStringArray(name)
			in.WorkPresent = true
		} else {
			perfSet(&in, name, f.Value.String())
		}
	}
	return in
}

// PerformanceContext is the attribution selected for the running command.
func PerformanceContext(cmd *cobra.Command) (perfrec.Context, bool) {
	if cmd.Context() == nil {
		return perfrec.Context{}, false
	}
	c, ok := cmd.Context().Value(perfKey{}).(perfrec.Context)
	return c, ok
}

func performanceSelection(root *cobra.Command, sink func(perfrec.Context)) func(*cobra.Command) {
	selected := sync.OnceValue(func() perfrec.Context {
		c := perfrec.ResolveContext(PerformanceInput(root))
		if sink != nil {
			sink(c)
		}
		return c
	})
	return func(cmd *cobra.Command) {
		parent := cmd.Context()
		if parent == nil {
			parent = context.Background()
		}
		cmd.SetContext(context.WithValue(parent, perfKey{}, selected()))
	}
}

type perfFlag struct {
	in   *perfrec.ContextInput
	name string
}

func (v perfFlag) String() string     { return "" }
func (v perfFlag) Set(s string) error { perfSet(v.in, v.name, s); return nil }

// GoPerformance adds the same flags to a standard flag set. Call the result once the flags are parsed.
func GoPerformance(fs *flag.FlagSet, sink func(perfrec.Context)) func() {
	in := &perfrec.ContextInput{}
	for _, name := range perfNames {
		fs.Var(perfFlag{in, name}, name, "optional local performance context")
	}
	return sync.OnceFunc(func() {
		if sink != nil {
			sink(perfrec.ResolveContext(*in))
		}
	})
}

// ManualPerformance consumes arg when it is one of these flags, for commands that walk their own arguments.
func ManualPerformance(in *perfrec.ContextInput, arg string, next func() string) bool {
	name, value, equals := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
	if !strings.HasPrefix(arg, "--") || !slices.Contains(perfNames, name) {
		return false
	}
	if !equals {
		value = next()
	}
	perfSet(in, name, value)
	return true
}
