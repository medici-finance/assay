// Package knob reads the tuning settings that the environment gives as ASSAY_DESK_<NAME> or ASSAY_DESK_<NAME>__<ROLE>.
// One bad setting refuses them all, so a mistyped limit never quietly means the default.
package knob

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	envPrefix = "ASSAY_DESK_"
	roleSep   = "__"
	day       = 24 * time.Hour
)

// A knob counts things unless duration is set. An off knob is a limit that 0 switches off.
type knob struct {
	def, min, max          int64
	duration, perRole, off bool
}

func limit() knob                    { return knob{max: 10000, perRole: true, off: true} }
func count(def, min, max int64) knob { return knob{def: def, min: min, max: max} }
func span(def, min, max time.Duration) knob {
	return knob{def: int64(def), min: int64(min), max: int64(max), duration: true}
}

func (k knob) role() knob {
	k.perRole = true
	return k
}

var table = map[string]knob{
	"issue.file.rate":             limit(),
	"issue.file.window":           span(day, time.Hour, 30*day).role(),
	"issue.file.bound_per_pr":     limit(),
	"write.rate.per_pr_hour":      limit(),
	"write.rate.per_repo_hour":    limit(),
	"write.bound.repo_hour":       count(60, 1, 10000),
	"evidence.unnumbered_cap":     limit(),
	"autolane.daily_cap":          limit(),
	"write.breaker.trip":          count(5, 1, 100),
	"write.breaker.cooldown":      span(15*time.Minute, time.Minute, day),
	"review.round_cap":            count(3, 1, 20),
	"pool.width":                  count(1, 0, 16).role(),
	"token.github.refresh_margin": span(10*time.Minute, time.Minute, 50*time.Minute),
	"key.github.max_age":          span(90*day, day, 730*day),
	"token.gitlab.pat_days":       count(7, 1, 365),
	"token.gitlab.expiry_warn":    span(48*time.Hour, time.Hour, 30*day),
	"token.gitlab.in_use_window":  span(day, time.Hour, 30*day),
	"lease.ttl":                   span(2*time.Hour, time.Minute, day),
	"lease.renew_every":           span(10*time.Minute, time.Minute, 12*time.Hour),
	"records.retention":           span(90*day, day, 3650*day),
	"forge.page_size":             count(100, 1, 100),
	"timeout.forge":               span(30*time.Second, time.Second, 10*time.Minute),
	"timeout.callout":             span(5*time.Second, time.Second, 10*time.Minute),
	"timeout.decide":              span(30*time.Second, time.Second, 10*time.Minute),
	"timeout.hook":                span(60*time.Second, time.Second, 10*time.Minute),
	"policy.window":               span(7*day, day, 90*day),
	"policy.stale_after":          count(4, 1, 52),
}

// Value is a knob as it applies to one role. String also says which setting won and which it beat.
type Value struct {
	N      int64
	knob   knob
	name   string
	layers []string
}

func (v Value) Duration() time.Duration { return time.Duration(v.N) }
func (v Value) Off() bool               { return v.knob.off && v.N == 0 }

func (v Value) String() string {
	return v.name + " = " + v.knob.format(v.N) + " (" + strings.Join(v.layers, "; ") + ")"
}

// Set is every setting of one environment.
type Set map[string]int64

func envName(s string) string {
	return strings.NewReplacer(".", "_", "-", "_").Replace(strings.ToUpper(s))
}

func suffix(role string) string {
	if role == "" {
		return ""
	}
	return "[" + role + "]"
}

func Read() (Set, error) {
	names := map[string]string{}
	for name := range table {
		names[envPrefix+envName(name)] = name
	}
	set, bad := Set{}, map[string]string{}
	for _, kv := range os.Environ() {
		env, raw, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(env, envPrefix) {
			continue
		}
		base, role, forRole := strings.Cut(env, roleSep)
		name, known := names[base]
		k := table[name]
		var err error
		switch {
		case !known:
			err = errors.New("env " + env + ": names no knob")
		case forRole:
			if role, err = roleOf(role); err == nil && !k.perRole {
				err = errors.New("knob " + name + " is not set per role")
			}
			if err != nil {
				err = fmt.Errorf("env %s: %w", env, err)
			}
		}
		delete(bad, env)
		if err == nil {
			set[env], err = k.parse(raw, "knob "+name+suffix(role)+": value %s from env "+env)
		}
		if err != nil {
			bad[env] = err.Error()
		}
	}
	if len(bad) > 0 {
		var lines []string
		for _, l := range bad {
			lines = append(lines, l)
		}
		slices.Sort(lines)
		return nil, errors.New(strings.Join(lines, "\n"))
	}
	if ttl, renew := set.value("lease.ttl", ""), set.value("lease.renew_every", ""); renew.N >= ttl.N {
		return nil, fmt.Errorf("knob lease.renew_every (%s) must be shorter than lease.ttl (%s)", renew, ttl)
	}
	return set, nil
}

var rolePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

func validRole(role string) error {
	if len(role) > 63 || !rolePattern.MatchString(role) {
		return fmt.Errorf("role %q: want lowercase words joined by single hyphens, at most 63 characters", role)
	}
	return nil
}

func roleOf(raw string) (string, error) {
	role := strings.ReplaceAll(strings.ToLower(raw), "_", "-")
	if err := validRole(role); err != nil {
		return "", fmt.Errorf("role suffix %q: %v", raw, err)
	}
	if raw != envName(role) {
		return "", fmt.Errorf("role suffix %q is not canonical; write it as %q", raw, envName(role))
	}
	return role, nil
}

func (s Set) Get(name, role string) (Value, error) {
	if k, ok := table[name]; !ok {
		return Value{}, fmt.Errorf("knob %q does not exist", name)
	} else if k.perRole {
		if err := validRole(role); err != nil {
			return Value{}, fmt.Errorf("knob %s is read per role: %v", name, err)
		}
	} else if role != "" {
		return Value{}, fmt.Errorf("knob %s is not per role; read it with an empty role", name)
	}
	return s.value(name, role), nil
}

func (s Set) value(name, role string) Value {
	k, env := table[name], envPrefix+envName(name)
	v := Value{N: k.def, knob: k, name: name + suffix(role)}
	won := false
	layer := func(label, source string, n int64, set bool) {
		switch {
		case set && !won:
			v.N, won = n, true
			v.layers = append(v.layers, label+source)
		case set:
			v.layers = append(v.layers, label+" "+k.format(n))
		case !strings.HasSuffix(label, "]"):
			v.layers = append(v.layers, label+" unset")
		}
	}
	if role != "" {
		own := env + roleSep + envName(role)
		n, ok := s[own]
		layer("env"+suffix(role), " "+own, n, ok)
	}
	n, ok := s[env]
	layer("env", " "+env, n, ok)
	layer("config", "", 0, false) // no command reads knobs from a file
	layer("default", "", k.def, true)
	return v
}

func (k knob) format(n int64) string {
	if !k.duration {
		return strconv.FormatInt(n, 10)
	}
	d := time.Duration(n)
	for _, u := range []struct {
		unit time.Duration
		name string
	}{{day, "d"}, {time.Hour, "h"}, {time.Minute, "m"}} {
		if d != 0 && d%u.unit == 0 {
			return fmt.Sprintf("%d%s", d/u.unit, u.name)
		}
	}
	if d%time.Second == 0 {
		return fmt.Sprintf("%ds", d/time.Second)
	}
	return d.String()
}

// parse reads one value; where is the start of its error, with a place for the value.
func (k knob) parse(raw, where string) (int64, error) {
	n, why := k.number(strings.TrimSpace(raw))
	if why != "" {
		return 0, fmt.Errorf(where+": %s", strconv.Quote(raw), why)
	}
	if n < k.min || n > k.max {
		return 0, fmt.Errorf(where+" is outside its bounds [%s, %s]", raw, k.format(k.min), k.format(k.max))
	}
	return n, nil
}

func (k knob) number(s string) (n int64, why string) {
	const unit = "want a duration with a unit, for example 90s, 15m, 2h or 90d"
	n, err := strconv.ParseInt(s, 10, 64)
	if !k.duration {
		if err != nil {
			return 0, "want a whole number"
		}
		return n, ""
	}
	if err == nil {
		return 0, "a bare number is ambiguous for a duration; add a unit (s, m, h or d)"
	}
	if days, ok := strings.CutSuffix(s, "d"); ok {
		if n, err = strconv.ParseInt(days, 10, 64); err != nil || n < 0 || n > 100000 {
			return 0, "want a whole number of days, for example 90d"
		}
		return n * int64(day), ""
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, unit
	}
	return int64(d), ""
}
