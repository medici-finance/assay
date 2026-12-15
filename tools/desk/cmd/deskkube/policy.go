package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Verb classes, as the audit line records them.
const (
	classRead    = "read"
	classWrite   = "write"
	classRefused = "refused"
)

// readVerbs run in any namespace. auth and rollout are listed by their sub-verbs.
var readVerbs = map[string]bool{
	"get": true, "describe": true, "logs": true, "events": true, "top": true, "explain": true,
	"api-resources": true, "api-versions": true, "version": true, "wait": true,
	"auth can-i": true, "auth whoami": true, "rollout status": true, "rollout history": true,
}

// writeVerbs run only against the test namespace, and only with the write switch on.
var writeVerbs = map[string]bool{
	"apply": true, "create": true, "delete": true, "run": true, "patch": true, "replace": true,
	"label": true, "annotate": true, "scale": true, "rollout restart": true,
}

// deniedFlags are the identity, endpoint and TLS flags, by long name. Any of them would point
// kubectl at another credential or endpoint than the checked kubeconfig.
var deniedFlags = map[string]bool{
	"kubeconfig": true, "context": true, "cluster": true, "user": true, "token": true,
	"server": true, "username": true, "password": true,
	"insecure-skip-tls-verify": true, "certificate-authority": true, "client-certificate": true,
	"client-key": true, "tls-server-name": true, "raw": true, "prune": true,
}

// valueShorthands are kubectl's one-letter flags that take a value: in a single-dash token the
// rest of the token after one of these is that value, not more flags.
const valueShorthands = "nlofckLv"

// call is a kubectl command line deskkube accepted.
type call struct {
	verb      string // the verb, with its sub-verb for auth and rollout
	class     string
	namespace string // the -n value, "" when none was given
}

// refusal is an argv deskkube will not pass through (exit 5).
type refusal struct{ msg string }

func (r *refusal) Error() string { return r.msg }

func refuse(format string, a ...any) error { return &refusal{fmt.Sprintf(format, a...)} }

// classify checks a kubectl argv against the verb lists and flag refusals. The verb must come
// first; flags follow it. A write additionally needs the switch on and the test namespace.
func classify(args []string, c *config) (*call, error) {
	if len(args) == 0 {
		return nil, refuse("no kubectl command after --")
	}
	if strings.HasPrefix(args[0], "-") {
		return nil, refuse("put the kubectl verb first, before any flag (got %q)", args[0])
	}
	verb := args[0]
	rest := args[1:]
	if verb == "auth" || verb == "rollout" {
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			return nil, refuse("%s needs its sub-verb first", verb)
		}
		verb += " " + rest[0]
		rest = rest[1:]
	}
	cl := &call{verb: verb}
	switch {
	case readVerbs[verb]:
		cl.class = classRead
	case writeVerbs[verb]:
		cl.class = classWrite
	default:
		cl.class = classRefused
		return cl, refuse("verb %q is not allowed", verb)
	}
	fl, err := scanFlags(rest)
	if err != nil {
		return cl, err
	}
	cl.namespace = fl.namespace
	if cl.class == classRead {
		return cl, nil
	}
	if !c.writes {
		return cl, refuse("writes are switched off (%s in %s)", keyWrites, configName)
	}
	switch {
	case fl.allNS:
		return cl, refuse("a write may not use --all-namespaces")
	case fl.namespace != c.testNS:
		return cl, refuse("a write needs an explicit -n %s (got %q)", c.testNS, fl.namespace)
	case fl.all && verb == "delete":
		return cl, refuse("delete --all is not allowed")
	case fl.kustomize:
		return cl, refuse("a write may not use -k; name each manifest with -f")
	}
	for _, f := range fl.files {
		if err := checkManifest(f, c.testNS); err != nil {
			return cl, err
		}
	}
	return cl, nil
}

type flags struct {
	namespace string
	allNS     bool
	all       bool
	kustomize bool
	files     []string
}

// scanFlags walks the flags of a kubectl argv up to its own "--". It refuses the denied
// flags, the --as family and -s, and records the namespace, -A, --all, -k and -f values.
func scanFlags(args []string) (*flags, error) {
	f := &flags{}
	setNS := func(v string) error {
		if v == "" {
			return refuse("-n needs a namespace")
		}
		if f.namespace != "" && f.namespace != v {
			return refuse("conflicting namespaces %q and %q", f.namespace, v)
		}
		f.namespace = v
		return nil
	}
	next := func(i *int) (string, error) {
		if *i+1 >= len(args) {
			return "", refuse("flag %q needs a value", args[*i])
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			continue
		}
		if strings.HasPrefix(a, "--") {
			name, val, hasVal := strings.Cut(a[2:], "=")
			if deniedFlags[name] || strings.HasPrefix(name, "as") {
				return nil, refuse("flag --%s is not allowed", name)
			}
			switch name {
			case "namespace":
				if !hasVal {
					v, err := next(&i)
					if err != nil {
						return nil, err
					}
					val = v
				}
				if err := setNS(val); err != nil {
					return nil, err
				}
			case "all-namespaces":
				f.allNS = val != "false"
			case "all":
				f.all = val != "false"
			case "kustomize":
				f.kustomize = true
			case "filename":
				if !hasVal {
					v, err := next(&i)
					if err != nil {
						return nil, err
					}
					val = v
				}
				f.files = append(f.files, val)
			}
			continue
		}
		// A single-dash token is a run of shorthands; the first value-taking one ends it.
		for j := 1; j < len(a); j++ {
			ch := a[j]
			if ch == 's' {
				return nil, refuse("flag -s (--server) is not allowed")
			}
			if ch == 'A' {
				f.allNS = true
				continue
			}
			if !strings.ContainsRune(valueShorthands, rune(ch)) {
				continue
			}
			val := strings.TrimPrefix(a[j+1:], "=")
			if val == "" {
				v, err := next(&i)
				if err != nil {
					return nil, err
				}
				val = v
			}
			switch ch {
			case 'n':
				if err := setNS(val); err != nil {
					return nil, err
				}
			case 'f':
				f.files = append(f.files, val)
			case 'k':
				f.kustomize = true
			}
			break
		}
	}
	return f, nil
}

// checkManifest refuses a -f manifest that deskkube cannot read as local YAML, or any of whose
// objects names a namespace other than the test namespace.
func checkManifest(p, testNS string) error {
	// stdin ("-"), a URL and a directory are not local regular files, so they are refused here.
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return refuse("a write's -f must name a local manifest file, not %q", p)
	}
	b, err := os.ReadFile(p) // #nosec G304 -- a manifest the caller named, read to check its namespace
	if err != nil {
		return refuse("cannot read -f %s", p)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return refuse("-f %s does not parse as YAML", p)
		}
		if err := docNamespace(doc, testNS, p); err != nil {
			return err
		}
	}
}

// docNamespace checks one object, and the items of a List.
func docNamespace(doc map[string]any, testNS, p string) error {
	if doc == nil {
		return nil
	}
	if md, ok := doc["metadata"].(map[string]any); ok {
		if ns, ok := md["namespace"]; ok && fmt.Sprint(ns) != testNS {
			return refuse("-f %s names namespace %q, not the test namespace", p, fmt.Sprint(ns))
		}
	}
	if items, ok := doc["items"].([]any); ok {
		for _, it := range items {
			m, _ := it.(map[string]any)
			if err := docNamespace(m, testNS, p); err != nil {
				return err
			}
		}
	}
	return nil
}
