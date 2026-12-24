package cellcache

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// EnvPolicy carries the policy to every program that uses the cache.
const EnvPolicy = "ASSAY_GO_CACHE_POLICY"

// Resolve reads the policy of a cell's cache from its settings. It is nil if the cell has none.
func Resolve(cell string, get func(string) string) (*Policy, error) {
	switch get("CELL_GO_CACHE") {
	case "", "off":
		return nil, nil
	case "on":
	default:
		return nil, errors.New("CELL_GO_CACHE must be on or off")
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil, errors.New("managed Go cache requires macOS or Linux; this platform is unsupported")
	}
	dir, err := filepath.EvalSymlinks(cell)
	if err == nil {
		dir, err = filepath.Abs(dir)
	}
	if err != nil {
		return nil, err
	}
	p := &Policy{Root: filepath.Join(dir, "go-cache"), Domain: DomainFor(dir), Budget: 8 << 30, Floor: 10 << 30,
		BuildMaxAge: int64(buildAge / time.Second), GoTmp: true}
	if v := get("CELL_GO_CACHE_ROOT"); v != "" {
		p.Root = v
	}
	if v := get("CELL_GO_CACHE_BYTES"); v != "" {
		if p.Budget, err = strconv.ParseInt(v, 10, 64); err != nil || p.Budget <= 0 {
			return nil, errors.New("CELL_GO_CACHE_BYTES must be a positive byte count")
		}
	}
	if v := get("CELL_GO_CACHE_MIN_FREE"); v != "" {
		if p.Floor, err = strconv.ParseUint(v, 10, 64); err != nil {
			return nil, errors.New("CELL_GO_CACHE_MIN_FREE must be a nonnegative byte count")
		}
	}
	age := func(key string, to *int64) error {
		v := get(key)
		if v == "" {
			return nil
		}
		d, err := time.ParseDuration(v)
		if err != nil || d < leastTrimAge || d%time.Second != 0 {
			return fmt.Errorf("%s must be a whole-second duration of at least %s", key, leastTrimAge)
		}
		*to = int64(d / time.Second)
		return nil
	}
	if err := age("CELL_GO_CACHE_BUILD_MAX_AGE", &p.BuildMaxAge); err != nil {
		return nil, err
	}
	if v := get("CELL_GO_CACHE_LOW_WATER_PERCENT"); v != "" {
		if p.LowWaterPercent, err = strconv.ParseInt(v, 10, 64); err != nil || p.LowWaterPercent <= 0 || p.LowWaterPercent >= highPercent {
			return nil, fmt.Errorf("CELL_GO_CACHE_LOW_WATER_PERCENT must be a whole percentage above 0 and below %d", highPercent)
		}
	}
	if err := age("CELL_GO_CACHE_TRIM_MIN_AGE", &p.TrimMinAge); err != nil {
		return nil, err
	}
	switch get("CELL_GO_TRIMPATH") {
	case "", "on":
		p.GoFlags = "-trimpath"
	case "off":
	default:
		return nil, errors.New("CELL_GO_TRIMPATH must be on or off")
	}
	return p, p.Validate()
}

// believed is how old a measurement may be for a launch; zero is any age.
func (p Policy) believed() time.Duration { return time.Duration(p.MeasurementMaxAge) * time.Second }

// Env is what a program that uses the cache must have in its environment, exactly.
func (p Policy) Env() []string {
	b, _ := json.Marshal(p)
	env := []string{EnvPolicy + "=" + string(b), "GOCACHE=" + filepath.Join(p.Root, "build"),
		"GOMODCACHE=" + filepath.Join(p.Root, "mod"), "GOPATH=" + filepath.Join(p.Root, "gopath")}
	if p.GoTmp {
		env = append(env, "GOTMPDIR="+filepath.Join(p.Root, tmpDir))
	}
	if p.GoFlags != "" {
		env = append(env, "GOFLAGS="+p.GoFlags)
	}
	return env
}

// WithFlags puts the policy's own flags behind those of the user, which win.
func (p Policy) WithFlags(users string) Policy {
	flags := strings.Fields(users)
	if p.GoFlags == "" || len(flags) == 0 {
		return p
	}
	name := func(flag string) string {
		name, _, _ := strings.Cut(strings.TrimLeft(flag, "-"), "=")
		return name
	}
	given := len(flags)
	for _, own := range strings.Fields(p.GoFlags) {
		if !slices.ContainsFunc(flags[:given], func(f string) bool { return name(f) == name(own) }) {
			flags = append(flags, own)
		}
	}
	p.GoFlags = strings.Join(flags, " ")
	return p
}

// FromEnv reads the policy that an environment names; the last one counts.
func FromEnv(env []string) (*Policy, error) {
	value := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, EnvPolicy+"="); ok {
			value = v
		}
	}
	if value == "" {
		return nil, nil
	}
	p := &Policy{}
	if err := json.Unmarshal([]byte(value), p); err != nil {
		return nil, fmt.Errorf("invalid managed cache policy: %w", err)
	}
	return p, p.Validate()
}
