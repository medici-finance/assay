package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// configName is the adopter file deskkube reads from the config home. Every cluster-specific
// value lives there; the tool itself names no cluster, namespace or path.
const configName = "deskkube.env"

// Config keys. Unknown keys are refused, so a misspelt switch is never silently ignored.
const (
	keyKubeconfig = "DESKKUBE_KUBECONFIG"
	keyKubectl    = "DESKKUBE_KUBECTL"
	keyNamespaces = "DESKKUBE_NAMESPACES"
	keyTestNS     = "DESKKUBE_TEST_NAMESPACE"
	keyWrites     = "DESKKUBE_WRITES"
)

// config is the adopter's deskkube.env, parsed and checked.
type config struct {
	file       string   // the deskkube.env that was read
	kubeconfig string   // absolute path of the desk kubeconfig
	kubectl    string   // absolute path of the real kubectl
	globs      []string // namespace globs (path.Match syntax) the desk may read
	testNS     string   // the one namespace writes may target
	writes     bool     // the write switch; off unless the file says on
}

// loadConfig reads deskkube.env from the config home. Every failure is unverifiable (exit 6):
// without the adopter's values there is nothing to check a call against.
func loadConfig() (*config, error) {
	p, searched, found := deskkit.FindConfigFile(configName)
	if !found {
		return nil, deskkit.Unverifiable(fmt.Sprintf("no %s in the config home (searched %s)", configName, strings.Join(searched, ", ")), nil)
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, deskkit.Unverifiable("cannot stat "+p, err)
	}
	if err := checkPrivate(p, fi, false); err != nil {
		return nil, deskkit.Unverifiable(err.Error(), nil)
	}
	b, err := os.ReadFile(p) // #nosec G304 -- the adopter's own config file in the config home
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read "+p, err)
	}
	c, err := parseConfig(b)
	if err != nil {
		return nil, deskkit.Unverifiable(p+": "+err.Error(), nil)
	}
	c.file = p
	return c, nil
}

// parseConfig parses KEY=VALUE lines: '#' comments, blank lines and a leading "export " are
// tolerated, one pair of surrounding quotes is trimmed.
func parseConfig(b []byte) (*config, error) {
	vals := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("line %d is not KEY=VALUE", n)
		}
		k, v = strings.TrimSpace(k), trimQuotes(strings.TrimSpace(v))
		switch k {
		case keyKubeconfig, keyKubectl, keyNamespaces, keyTestNS, keyWrites:
		default:
			return nil, fmt.Errorf("line %d: unknown key %q", n, k)
		}
		if _, dup := vals[k]; dup {
			return nil, fmt.Errorf("line %d: %s is set twice", n, k)
		}
		vals[k] = v
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	c := &config{
		kubeconfig: expandHome(vals[keyKubeconfig]),
		kubectl:    expandHome(vals[keyKubectl]),
		testNS:     vals[keyTestNS],
	}
	for _, g := range strings.FieldsFunc(vals[keyNamespaces], func(r rune) bool { return r == ',' || r == ' ' }) {
		if _, err := path.Match(g, ""); err != nil {
			return nil, fmt.Errorf("%s: bad glob %q", keyNamespaces, g)
		}
		c.globs = append(c.globs, g)
	}
	switch strings.ToLower(vals[keyWrites]) {
	case "", "off", "false", "0", "no":
	case "on", "true", "1", "yes":
		c.writes = true
	default:
		return nil, fmt.Errorf("%s must be on or off, not %q", keyWrites, vals[keyWrites])
	}
	for _, req := range []struct{ key, val string }{{keyKubeconfig, c.kubeconfig}, {keyKubectl, c.kubectl}} {
		if req.val == "" {
			return nil, fmt.Errorf("%s is not set", req.key)
		}
		if !filepath.IsAbs(req.val) {
			return nil, fmt.Errorf("%s must be an absolute path", req.key)
		}
	}
	if len(c.globs) == 0 {
		return nil, fmt.Errorf("%s is not set", keyNamespaces)
	}
	if c.writes && c.testNS == "" {
		return nil, fmt.Errorf("%s=on needs %s", keyWrites, keyTestNS)
	}
	return c, nil
}

func trimQuotes(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

// matchesGlobs reports whether ns matches one of the configured globs.
func (c *config) matchesGlobs(ns string) bool {
	for _, g := range c.globs {
		if ok, _ := path.Match(g, ns); ok {
			return true
		}
	}
	return false
}
