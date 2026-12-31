package runner

import (
	"maps"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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

// public reports a variable that a check asks for and that is a number, as of a pull request, or only says
// where a thing is, like DEVENV_PGHOST. One that is named after a login or a user is neither.
func public(name, value string) bool {
	if needs.Login(name) {
		return false
	} else if needs.Input(name) && strings.Trim(value, "0123456789") == "" {
		return true
	}
	_, name, _ = strings.Cut(name, "_")
	return slices.ContainsFunc(slices.Collect(maps.Values(places)), func(names []string) bool { return slices.Contains(names, name) })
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

// origins say where the value of each declared variable came from, and never what it is.
func origins(declared []string, fresh bool) (out []string) {
	from := "inherited"
	if fresh {
		from = "generated"
	}
	for _, n := range declared {
		out = append(out, n+"="+from)
	}
	return out
}

// buildEnv returns the check's environment and the values that must never be printed, or
// why the check cannot have it.
func buildEnv(host []string, t Traits, fill *strings.Replacer, declared, granted, uses []string) (env, secrets []string, no *answer) {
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
	var plain *answer // one of them could not be hidden
	give := func(name string, secret bool) bool {
		v, _ := lookup(name)
		if v == "" {
			return false
		}
		if env = append(env, name+"="+v); !secret || len(v) < leastSecret && public(name, v) {
			return true
		}
		if secrets = append(secrets, v); plain == nil {
			plain = unhidden(name, v)
		}
		for _, p := range passwords(v) { // a program may print it without the rest
			if secrets = append(secrets, p); plain == nil {
				plain = unhidden("the password in "+name, p)
			}
		}
		return true
	}
	for i, name := range declared {
		if slices.Contains(declared[:i], name) {
			a := unknown(BlockDefinition, "the check declares "+name+" twice, so the record cannot say where its value came from")
			return nil, nil, &a
		}
		if values := hostValues(host, name); len(slices.Compact(values)) > 1 {
			a := unknown(BlockEnvironment, name+" is set to more than one value, so the record cannot say where its value came from")
			return nil, nil, &a
		}
	}
	for _, name := range declared {
		if !give(name, true) {
			a := held(BlockEnvironment, "the check declares "+name+", but this run has no value for it: give it in the environment of the call")
			return nil, nil, &a
		}
		if !slices.Contains(granted, name) {
			return nil, nil, notGranted(name, name)
		}
		if plain != nil {
			return nil, nil, plain
		}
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
		} else if plain != nil {
			return nil, nil, plain
		}
		for _, name := range places[thing] {
			give(name, false)
		}
	}
	return env, secrets, nil
}

const leastSecret = 4 // bytes

const redacted = "[redacted]"

// unhidden says why a value cannot be hidden wherever the check prints it, or nil. A short one is part of
// other words, and one of several lines comes out line by line.
func unhidden(what, value string) *answer {
	why := ""
	switch {
	case strings.ContainsAny(value, "\r\n"):
		why = "has several lines"
	case len(value) < leastSecret:
		why = "is shorter than " + strconv.Itoa(leastSecret) + " bytes"
	case strings.Contains(redacted, value):
		why = "is part of the word that takes its place"
	default:
		return nil
	}
	a := held(BlockEnvironment, "the value of "+what+" "+why+", so it could not be hidden in what the check prints: give another one")
	return &a
}

// passwordRe finds the password in the address of a service: in a URL, or user:password@, in its query, and
// among words of the form name=value.
var passwordRe = regexp.MustCompile(`://[^/@:\s]*:([^/\s]*)@|^[^/@:\s]*:([^/\s]\S*)@|[?&](?:ssl)?password=([^&#\s]*)|(?:^|\s)(?:ssl)?password\s*=\s*(?:'((?:[^'\\]|\\.)*)'|([^\s']\S*))`)

// imageRe is an image by name, tag and digest.
var imageRe = regexp.MustCompile(`^[^@\s]*@sha256:[0-9a-f]{64}$`)

// passwords are the ones in an address, as they stand there and as they are typed.
func passwords(at string) (out []string) {
	if imageRe.MatchString(at) {
		return nil
	}
	for _, m := range passwordRe.FindAllStringSubmatch(at, -1) {
		typed := []func(string) (string, error){url.PathUnescape, same, url.QueryUnescape, unquoted, unquoted}
		for i, v := range m[1:] {
			if v == "" {
				continue
			}
			out = append(out, v)
			if t, err := typed[i](v); err == nil && t != v {
				out = append(out, t)
			}
		}
	}
	return out
}

func same(s string) (string, error) { return s, nil }

func unquoted(s string) (string, error) { return escapeRe.ReplaceAllString(s, "$1"), nil }

var escapeRe = regexp.MustCompile(`\\(.)`)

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
