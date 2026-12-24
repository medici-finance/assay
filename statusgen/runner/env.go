package runner

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// envRule is one variable a check receives. pass takes the host's value; otherwise value is
// used, with {home}, {tmp}, {gocache} and {modcache} filled in. Nothing else reaches a check
// except names that it declares and the operator grants.
type envRule struct {
	name, value string
	pass        bool
	when        func(Traits) bool // nil means always
}

func hostTools(t Traits) bool { return !t.OwnTools }
func offline(t Traits) bool   { return t.Offline }
func online(t Traits) bool    { return !t.Offline }

var envTable = [...]envRule{
	{name: "PATH", pass: true, when: hostTools},
	{name: "HOME", value: "{home}"},
	{name: "TMPDIR", value: "{tmp}"},
	{name: "USER", value: "check"},
	{name: "LOGNAME", value: "check"},
	{name: "SHELL", value: shell},
	{name: "LANG", value: "C.UTF-8"},
	{name: "TZ", value: "UTC"},
	{name: "TERM", value: "dumb"},

	{name: "GIT_CONFIG_NOSYSTEM", value: "1"},
	{name: "GIT_CONFIG_GLOBAL", value: "/dev/null"},
	{name: "GIT_ATTR_NOSYSTEM", value: "1"},
	{name: "GIT_NO_REPLACE_OBJECTS", value: "1"},
	{name: "GIT_TERMINAL_PROMPT", value: "0"},

	{name: "GOENV", value: "off"},
	{name: "GOTELEMETRY", value: "off"},
	{name: "GOTOOLCHAIN", value: "local"},
	{name: "GOPATH", value: "{home}/go"},
	{name: "GOCACHE", value: "{gocache}"},
	{name: "GOMODCACHE", value: "{modcache}"},
	{name: "GOFLAGS", value: "-count=1"}, // a cached pass is not a run
	{name: "GOPROXY", value: "off", when: offline},
	{name: "GOSUMDB", value: "off", when: offline}, // go.sum still binds every module

	{name: "HTTP_PROXY", pass: true, when: online},
	{name: "HTTPS_PROXY", pass: true, when: online},
	{name: "NO_PROXY", pass: true, when: online},
	{name: "http_proxy", pass: true, when: online}, // some tools read only the lower-case form
	{name: "https_proxy", pass: true, when: online},
	{name: "no_proxy", pass: true, when: online},
	{name: "SSL_CERT_FILE", pass: true, when: online},
	{name: "SSL_CERT_DIR", pass: true, when: online},
}

// placeThing is what a check needs by its class or by where it says it runs.
var placeThing = map[string]string{"cluster": needs.Cluster, "service": needs.Database}

// logins are the variables that hand a granted thing over; at least one must be set, or the check
// could only fail. Things without a login are not here.
var logins = map[string][]string{
	needs.Forge:   {"GH_TOKEN", "GITHUB_TOKEN", "GITLAB_TOKEN"},
	needs.Cluster: {"KUBECONFIG"},
}

// places are variables that say where a granted thing is. They are optional and no secret.
var places = map[string][]string{
	needs.Forge:      {"GH_HOST", "GITLAB_HOST"},
	needs.Database:   {"PGHOST", "PGPORT", "PGUSER", "PGDATABASE"},
	needs.Containers: {"DOCKER_HOST"},
}

// inputs are the variables a check asks for. Each may say after "=" what its value is, which is
// for the reader of the check.
func inputs(e fact.Env) (names []string) {
	for _, n := range e.Inputs {
		n, _, _ = strings.Cut(n, "=")
		names = append(names, n)
	}
	return names
}

func unique(names []string) (out []string) {
	for _, n := range names {
		if !slices.Contains(out, n) && !needs.Delivery(n) {
			out = append(out, n)
		}
	}
	return out
}

// buildEnv returns the check's environment and the values that must never be printed, or
// what is missing for it.
func buildEnv(host []string, t Traits, fill *strings.Replacer, declared, granted, uses []string) (env, secrets []string, why string) {
	lookup := func(name string) (string, bool) {
		for _, kv := range slices.Backward(host) {
			if k, v, _ := strings.Cut(kv, "="); k == name {
				return v, true
			}
		}
		return "", false
	}
	for _, r := range envTable {
		if r.when != nil && !r.when(t) {
			continue
		}
		v := fill.Replace(r.value)
		if r.pass {
			var ok bool
			// A proxy address with a login in it is a credential.
			if v, ok = lookup(r.name); !ok || r.name != "PATH" && strings.Contains(v, "@") {
				continue
			}
		}
		env = append(env, r.name+"="+v)
	}
	give := func(name string, secret bool) bool {
		v, _ := lookup(name)
		if v == "" {
			return false
		}
		if env = append(env, name+"="+v); secret {
			secrets = append(secrets, v)
		}
		return true
	}
	for _, name := range declared {
		if !slices.Contains(granted, name) {
			return nil, nil, name + ", which this runner does not grant"
		}
		if !give(name, true) {
			return nil, nil, name + ", which is not set here"
		}
	}
	for _, thing := range uses {
		in := len(logins[thing]) == 0
		for _, name := range logins[thing] {
			in = give(name, true) || in
		}
		if !in {
			return nil, nil, label(thing) + ", and none is set here"
		}
		for _, name := range places[thing] {
			give(name, false)
		}
	}
	return env, secrets, ""
}
