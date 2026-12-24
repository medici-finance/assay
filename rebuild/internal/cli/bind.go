package cli

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Source says where a setting's value came from.
type Source int

const (
	Unset Source = iota
	Default
	Env
	Flag
)

func (s Source) String() string { return [...]string{"unset", "default", "env", "flag"}[s] }

type Kind int

const (
	String Kind = iota
	Bool
	Int
	Duration
	StringArray
)

// Binding declares one setting. Without Order, a flag beats the environment, which beats the default.
type Binding struct {
	Key        string
	Kind       Kind
	Usage      string
	Flag       string
	Short      string
	Persistent bool
	Hidden     bool
	Env        []string // the first one that is set wins, even when it is empty
	Default    any
	Order      []Source
	Secret     bool // must not be a flag: credentials never travel on a command line
}

type Set struct {
	cmd      *cobra.Command
	bindings []Binding
}

func Declare(cmd *cobra.Command, bindings ...Binding) *Set {
	for i, b := range bindings {
		if b.Secret && b.Flag != "" {
			panic(fmt.Sprintf("cli: key %q is Secret and cannot be a flag: credentials never travel on argv", b.Key))
		}
		if len(b.Order) == 0 {
			bindings[i].Order = []Source{Flag, Env, Default}
		}
		if b.Flag == "" {
			continue
		}
		fs := cmd.Flags()
		if b.Persistent {
			fs = cmd.PersistentFlags()
		}
		switch b.Kind {
		case String:
			d, _ := b.Default.(string)
			fs.StringP(b.Flag, b.Short, d, b.Usage)
		case Bool:
			d, _ := b.Default.(bool)
			fs.BoolP(b.Flag, b.Short, d, b.Usage)
		case Int:
			d, _ := b.Default.(int)
			fs.IntP(b.Flag, b.Short, d, b.Usage)
		case Duration:
			d, _ := b.Default.(time.Duration)
			fs.DurationP(b.Flag, b.Short, d, b.Usage)
		case StringArray:
			d, _ := b.Default.([]string)
			fs.StringArrayP(b.Flag, b.Short, d, b.Usage)
		}
		fs.Lookup(b.Flag).Hidden = b.Hidden
	}
	return &Set{cmd, bindings}
}

type Inputs struct {
	LookupEnv func(string) (string, bool) // nil means the process environment
}

type resolved struct {
	src  Source
	v    any
	kind Kind
}

type Values struct{ vals map[string]resolved }

// Resolve reads every setting after the command line was parsed.
func (s *Set) Resolve(in Inputs) (*Values, error) {
	if in.LookupEnv == nil {
		in.LookupEnv = os.LookupEnv
	}
	out := &Values{map[string]resolved{}}
	for _, b := range s.bindings {
		r := resolved{kind: b.Kind}
		for _, src := range b.Order {
			v, ok, err := s.read(b, src, in.LookupEnv)
			if err != nil {
				return nil, fmt.Errorf("setting %q from %s: not a valid %s", b.Key, src,
					[...]string{"string", "bool", "int", "duration", "string list"}[b.Kind])
			}
			if ok {
				r.src, r.v = src, v
				break
			}
		}
		out.vals[b.Key] = r
	}
	return out, nil
}

func (s *Set) read(b Binding, src Source, lookup func(string) (string, bool)) (v any, ok bool, err error) {
	switch src {
	case Default:
		return b.Default, b.Default != nil, nil
	case Env:
		for _, name := range b.Env {
			if raw, ok := lookup(name); ok {
				v, err = parseEnv(b.Kind, raw)
				return v, true, err
			}
		}
	case Flag:
		fs := s.cmd.Flags()
		if fs.Lookup(b.Flag) == nil {
			fs = s.cmd.PersistentFlags()
		}
		if f := fs.Lookup(b.Flag); f != nil && f.Changed {
			v, err = flagValue(b, fs)
			return v, true, err
		}
	}
	return nil, false, nil
}

func parseEnv(k Kind, raw string) (any, error) {
	switch k {
	case Bool:
		return strconv.ParseBool(raw)
	case Int:
		n, err := strconv.ParseInt(raw, 0, strconv.IntSize)
		return int(n), err
	case Duration:
		return time.ParseDuration(raw)
	case StringArray:
		return []string{raw}, nil
	}
	return raw, nil
}

func flagValue(b Binding, fs *pflag.FlagSet) (any, error) {
	switch b.Kind {
	case Bool:
		return fs.GetBool(b.Flag)
	case Int:
		return fs.GetInt(b.Flag)
	case Duration:
		return fs.GetDuration(b.Flag)
	case StringArray: // GetStringArray would drop a lone empty element
		if sv, ok := fs.Lookup(b.Flag).Value.(pflag.SliceValue); ok {
			return sv.GetSlice(), nil
		}
		return fs.GetStringArray(b.Flag)
	}
	return fs.GetString(b.Flag)
}

func get[T any](v *Values, key string, k Kind) T {
	r, ok := v.vals[key]
	if !ok || r.kind != k {
		panic(fmt.Sprintf("cli: key %q was not declared with the kind it is read as", key))
	}
	t, _ := r.v.(T)
	return t
}

func (v *Values) IsSet(key string) bool             { return v.Source(key) != Unset }
func (v *Values) String(key string) string          { return get[string](v, key, String) }
func (v *Values) Bool(key string) bool              { return get[bool](v, key, Bool) }
func (v *Values) Int(key string) int                { return get[int](v, key, Int) }
func (v *Values) Duration(key string) time.Duration { return get[time.Duration](v, key, Duration) }
func (v *Values) Strings(key string) []string {
	return slices.Clone(get[[]string](v, key, StringArray))
}

func (v *Values) Source(key string) Source {
	r, ok := v.vals[key]
	if !ok {
		panic(fmt.Sprintf("cli: key %q was never declared", key))
	}
	return r.src
}
