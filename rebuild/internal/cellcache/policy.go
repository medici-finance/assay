// Package cellcache keeps a cell's managed Go caches inside the space their policy allows, and removes the ones whose cell is
// gone. A cache root holds build, mod, gopath and tmp, and beside them the files that this package owns: owner, lock,
// report.json and one active- record for each consumer.
package cellcache

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"time"
)

const schema = "cell-go-cache-v1"

// Policy is what a cache was given when it was made. The zero of an optional limit stands for its default.
type Policy struct {
	Root              string `json:"root"`
	Domain            string `json:"domain"`
	Budget            int64  `json:"budget_bytes"`
	Floor             uint64 `json:"minimum_free_bytes"`
	BuildMaxAge       int64  `json:"build_max_age_seconds,omitempty"`
	LowWaterPercent   int64  `json:"low_water_percent,omitempty"`
	TrimMinAge        int64  `json:"trim_min_age_seconds,omitempty"`
	GoFlags           string `json:"goflags,omitempty"`
	MeasurementMaxAge int64  `json:"measurement_max_age_seconds,omitempty"`
	GoTmp             bool   `json:"gotmpdir,omitempty"`
}

const (
	highPercent   = 75
	leastTrimAge  = 2 * time.Hour
	buildAge      = 24 * time.Hour
	mostSeconds   = math.MaxInt64 / int64(time.Second)
	leastTrimSecs = int64(leastTrimAge / time.Second)
)

func seconds(n int64, otherwise time.Duration) time.Duration {
	if n == 0 {
		return otherwise
	}
	return time.Duration(n) * time.Second
}

// BuildAge is how long an unused compiler-cache entry stays.
func (p Policy) BuildAge() time.Duration { return seconds(p.BuildMaxAge, buildAge) }

// MinAge is how long an entry is safe from any trim.
func (p Policy) MinAge() time.Duration { return seconds(p.TrimMinAge, leastTrimAge) }

func (p Policy) highWater() int64 { return p.Budget / 4 * 3 }

func (p Policy) lowWater() int64 {
	percent := p.LowWaterPercent
	if percent == 0 {
		percent = 60
	}
	return p.Budget / 100 * percent
}

// freeNeed wraps around for an absurd floor; callers compare it with Floor.
func (p Policy) freeNeed() uint64 { return p.Floor + uint64(p.Budget/4) }

func (p Policy) Validate() error {
	domain, err := hex.DecodeString(p.Domain)
	badAge := func(n int64) bool { return n != 0 && (n < leastTrimSecs || n > mostSeconds) }
	switch {
	case runtime.GOOS != "darwin" && runtime.GOOS != "linux":
		return errors.New("managed Go cache requires macOS or Linux")
	case !filepath.IsAbs(p.Root) || filepath.Clean(p.Root) != p.Root || filepath.Dir(p.Root) == p.Root:
		return errors.New("cache root must be a clean absolute directory")
	case err != nil || len(domain) != sha256.Size || p.Budget <= 0:
		return errors.New("invalid cache domain or budget")
	case badAge(p.BuildMaxAge):
		return fmt.Errorf("build cache trim age must be at least %s", leastTrimAge)
	case p.LowWaterPercent < 0 || p.LowWaterPercent >= highPercent:
		return fmt.Errorf("cache low-water mark must be above 0%% and below %d%% of the budget", highPercent)
	case badAge(p.TrimMinAge):
		return fmt.Errorf("cache trim safety floor must be at least %s", leastTrimAge)
	case p.MeasurementMaxAge < 0 || p.MeasurementMaxAge > mostSeconds:
		return errors.New("cache measurement freshness bound must be a nonnegative number of seconds")
	}
	return validatePath(p.Root)
}

// DomainFor is the trust domain of the cell in a directory whose links are resolved.
func DomainFor(cell string) string {
	sum := sha256.Sum256([]byte(cell))
	return hex.EncodeToString(sum[:])
}
