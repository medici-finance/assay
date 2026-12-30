package brief

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/tree"
)

const topology = "topology.yaml"

// ErrRiskPaths: the repository's own risk paths are there and cannot be read, so nobody can say that a change is off them.
var ErrRiskPaths = errors.New("the risk paths in " + topology + " cannot be read")

// RiskPaths are those that the repository adds to the general ones: in topology.yaml of the commit, under repo, and in the roster.
func RiskPaths(ctx context.Context, dir, commit, repo string) ([]string, error) {
	c, _ := tree.ReadConfig(nil) // what is wrong with the roster does not matter here: its risk paths are given all the same
	out := c.RiskPaths
	name, err := git(ctx, dir, "ls-tree", "--name-only", "--end-of-options", commit, topology)
	if err != nil || name == "" {
		return out, err
	}
	text, err := git(ctx, dir, "show", "--end-of-options", commit+":"+topology)
	if err != nil {
		return nil, err
	}
	var f struct {
		Repos []struct {
			Slug  string   `yaml:"slug"`
			Paths []string `yaml:"risk_path_triggers"`
		} `yaml:"repos"`
	}
	if err := yaml.Unmarshal([]byte(text), &f); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRiskPaths, err)
	}
	for _, r := range f.Repos {
		if strings.EqualFold(r.Slug, repo) {
			out = append(out, r.Paths...)
		}
	}
	return out, nil
}
