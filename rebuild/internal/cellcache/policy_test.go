package cellcache

import (
	"os"
	"runtime"
	"testing"
)

func TestPolicyLimits(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("no managed cache here")
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatal(err)
	}
	good := Policy{Root: root, Domain: DomainFor("/cell"), Budget: 1 << 30}
	for name, c := range map[string]struct {
		change func(*Policy)
		valid  bool
	}{
		"as made":            {func(*Policy) {}, true},
		"relative root":      {func(p *Policy) { p.Root = "cache" }, false},
		"the file system":    {func(p *Policy) { p.Root = "/" }, false},
		"unclean root":       {func(p *Policy) { p.Root += "/../x" }, false},
		"short domain":       {func(p *Policy) { p.Domain = "ab" }, false},
		"no budget":          {func(p *Policy) { p.Budget = 0 }, false},
		"build age too low":  {func(p *Policy) { p.BuildMaxAge = 60 }, false},
		"trim age too low":   {func(p *Policy) { p.TrimMinAge = 60 }, false},
		"trim age overflows": {func(p *Policy) { p.TrimMinAge = mostSeconds + 1 }, false},
		"low water too high": {func(p *Policy) { p.LowWaterPercent = highPercent }, false},
	} {
		p := good
		c.change(&p)
		if err := p.Validate(); (err == nil) != c.valid {
			t.Errorf("%s: %v", name, err)
		}
	}
}
