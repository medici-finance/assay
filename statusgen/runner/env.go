package runner

import (
	"net/url"
	"path/filepath"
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
	{name: "GOPROXY", value: "off"},      // see fetchModules
	{name: "GOSUMDB", value: "off"},      // go.sum still binds every module

	{name: "HTTP_PROXY", pass: true, when: online},
	{name: "HTTPS_PROXY", pass: true, when: online},
	{name: "NO_PROXY", pass: true, when: online},
	{name: "http_proxy", pass: true, when: online}, // some tools read only the lower-case form
	{name: "https_proxy", pass: true, when: online},
	{name: "no_proxy", pass: true, when: online},
	{name: "SSL_CERT_FILE", pass: true, when: online},
	{name: "SSL_CERT_DIR", pass: true, when: online},
}

// logins are the variables that hand a granted thing over; at least one must be set, or the check
// could only fail. Things without a login are not here.
var logins = map[string][]string{
	needs.Forge:   needs.ForgeLogins,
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

// taken are the ones that come from this machine as they are; see folders for the others.
func taken(names []string) []string {
	return slices.DeleteFunc(names, func(n string) bool { return needs.Delivery(n) || strings.HasPrefix(n, needs.FolderNames) })
}

// serviceValues builds all three together: nothing enters the environment
// without a known origin and a literal to remove from the record. A fresh
// address replaces the caller's value, even when that value is ambiguous.
type serviceValues struct {
	env, hide, origins []string
}

func serviceInputs(host, declared, grants []string, fresh *string) (serviceValues, *answer) {
	var values serviceValues
	refuse := func(a answer) (serviceValues, *answer) { return serviceValues{}, &a }
	for i, name := range declared {
		if !needs.Input(name) || slices.Contains(declared[:i], name) {
			return refuse(unknown(BlockDefinition, "cannot build the origin record for "+name))
		}
		var entries []string
		origin := "inherited"
		if fresh == nil {
			entries = hostValues(host, name)
		} else {
			entries, origin = []string{*fresh}, "generated"
		}
		if len(entries) > 1 {
			return refuse(unknown(BlockEnvironment, "cannot build the origin record: "+name+" is set more than once"))
		}
		if len(entries) == 0 || entries[0] == "" {
			return refuse(held(BlockEnvironment, "the check declares "+name+", but this run has no value for it"))
		}
		if !slices.Contains(grants, name) {
			return serviceValues{}, notGranted(name, name)
		}
		value := entries[0]
		for _, part := range literals(value) {
			if len(part) < 4 || strings.Contains("[redacted]", part) {
				return refuse(unknown(BlockEnvironment, "cannot build the redaction set for "+name))
			}
			values.hide = append(values.hide, part)
		}
		values.origins = append(values.origins, name+"="+origin)
		values.env = append(values.env, name+"="+value)
	}
	return values, nil
}

// Match a whole service address and any password a client might echo
// separately. Literal replacement guards against accidents, not re-encoding.
func literals(value string) []string {
	parts := []string{value}
	if u, err := url.Parse(value); err == nil && u.User != nil {
		if password, ok := u.User.Password(); ok && password != "" {
			parts = append(parts, password)
			if _, encoded, found := strings.Cut(u.User.String(), ":"); found && encoded != password {
				parts = append(parts, encoded)
			}
		}
	}
	return parts
}

// buildEnv returns the check's environment and the values that must never be printed, or
// why the check cannot have it.
func buildEnv(host []string, t Traits, fill *strings.Replacer, uses []string) (env, secrets []string, no *answer) {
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
	for _, thing := range uses {
		in := len(logins[thing]) == 0
		for _, name := range logins[thing] {
			in = give(name, true) || in
		}
		if !in && here(thing, host) {
			a := held(BlockEnvironment, "needs "+label(thing)+", and here that is only a file of yours, which no check is given: set "+logins[thing][0]+" for the call")
			return nil, nil, &a
		} else if !in {
			return nil, nil, lacking(fact.LacksLogin, "needs "+label(thing)+", which is missing here")
		}
		for _, name := range places[thing] {
			give(name, false)
		}
	}
	return env, secrets, nil
}

// sockets are where a thing answers that no variable names.
var sockets = map[string]string{needs.Containers: "/var/run/docker.sock", needs.Database: "/var/run/postgresql"}

// kept is where the programs keep a login of their own: below the folder that a variable names.
var kept = map[string][][2]string{
	needs.Forge:   {{"HOME", ".config/gh/hosts.yml"}, {"HOME", ".config/glab-cli/config.yml"}, {"GH_CONFIG_DIR", "hosts.yml"}, {"GLAB_CONFIG_DIR", "config.yml"}},
	needs.Cluster: {{"HOME", ".kube/config"}},
}

// here: this machine has the thing, as far as can be told without using it.
func here(thing string, host []string) bool {
	names := logins[thing]
	if len(names) == 0 {
		names = places[thing]
	}
	inFile := func(k [2]string) bool {
		return slices.ContainsFunc(hostValues(host, k[0]), func(dir string) bool { return dir != "" && exists(filepath.Join(dir, k[1])) })
	}
	return thing == needs.Network || slices.ContainsFunc(kept[thing], inFile) || sockets[thing] != "" && exists(sockets[thing]) ||
		slices.ContainsFunc(names, func(n string) bool { return strings.Join(hostValues(host, n), "") != "" })
}

// notGranted is for what is here. The next run can have it, so nobody has to do without.
func notGranted(name, grant string) *answer {
	a := held(BlockEnvironment, "needs "+name+", which is here and was not granted: add --grant "+grant)
	return &a
}
