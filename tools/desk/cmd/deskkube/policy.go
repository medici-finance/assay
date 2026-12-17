package main

import (
	"bytes"
	"encoding/csv"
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
	"insecure-skip-tls-verify-backend": true,
}

// shorthands is kubectl's one-letter flag table for one verb: the letters that take a value
// and the letters that are boolean. deskkube reads a verb's argv with the same table kubectl
// uses, so the two never disagree on which token is a flag; a letter not in the table is
// refused rather than guessed (kubectl 1.36).
type shorthands struct{ value, boolean string }

// globalShorthands hold on every verb: -n namespace and -v log level take values, -h is help.
var globalShorthands = shorthands{value: "nv", boolean: "h"}

var verbShorthands = map[string]shorthands{
	"get":             {"fkLlo", "ARw"},
	"describe":        {"fkl", "AR"},
	"logs":            {"cl", "fp"},
	"events":          {"o", "Aw"},
	"top":             {"l", "A"},
	"explain":         {"o", "R"},
	"api-resources":   {"o", ""},
	"api-versions":    {"", ""},
	"version":         {"o", ""},
	"wait":            {"flo", "AR"},
	"auth can-i":      {"", "Aq"},
	"auth whoami":     {"o", ""},
	"rollout status":  {"fkl", "Rw"},
	"rollout history": {"fklo", "R"},
	"rollout restart": {"fklo", "R"},
	"apply":           {"fklo", "R"},
	"replace":         {"fko", "R"},
	"create":          {"fklor", "R"},
	"delete":          {"fklo", "ARi"},
	"run":             {"fklo", "Rqit"},
	"patch":           {"fkop", "R"},
	"label":           {"fklo", "AR"},
	"annotate":        {"fklo", "AR"},
	"scale":           {"fklo", "R"},
}

// boolLongFlags never take the next token as their value: they are boolean, or have a default
// for the bare form. Any other long flag given without "=" might take the next token.
var boolLongFlags = map[string]bool{
	"all": true, "all-namespaces": true, "recursive": true, "watch": true, "watch-only": true,
	"rm": true, "stdin": true, "tty": true, "quiet": true, "overwrite": true, "force": true,
	"wait": true, "now": true, "follow": true, "previous": true, "timestamps": true,
	"ignore-not-found": true, "no-headers": true, "show-labels": true, "show-kind": true,
	"dry-run": true, "local": true, "validate": true, "server-side": true, "force-conflicts": true,
	"all-containers": true, "prefix": true, "containers": true, "use-protocol-buffers": true,
	"cascade": true, "ignore-errors": true, "show-managed-fields": true, "help": true,
}

// namespacedTable lists the built-in namespaced kinds a write may target, with their API group,
// resource names and short names. kubectl ignores -n for a cluster-scoped kind, so a write to
// any kind not listed here is refused.
var namespacedTable = []struct {
	group, kind string
	names       []string
}{
	{"", "Pod", []string{"pods", "pod", "po"}},
	{"", "Service", []string{"services", "service", "svc"}},
	{"", "ConfigMap", []string{"configmaps", "configmap", "cm"}},
	{"", "Secret", []string{"secrets", "secret"}},
	{"", "ServiceAccount", []string{"serviceaccounts", "serviceaccount", "sa"}},
	{"", "PersistentVolumeClaim", []string{"persistentvolumeclaims", "persistentvolumeclaim", "pvc"}},
	{"", "Endpoints", []string{"endpoints", "ep"}},
	{"", "LimitRange", []string{"limitranges", "limitrange", "limits"}},
	{"", "ResourceQuota", []string{"resourcequotas", "resourcequota", "quota"}},
	{"", "ReplicationController", []string{"replicationcontrollers", "replicationcontroller", "rc"}},
	{"", "PodTemplate", []string{"podtemplates", "podtemplate"}},
	{"apps", "Deployment", []string{"deployments", "deployment", "deploy"}},
	{"apps", "ReplicaSet", []string{"replicasets", "replicaset", "rs"}},
	{"apps", "StatefulSet", []string{"statefulsets", "statefulset", "sts"}},
	{"apps", "DaemonSet", []string{"daemonsets", "daemonset", "ds"}},
	{"batch", "Job", []string{"jobs", "job"}},
	{"batch", "CronJob", []string{"cronjobs", "cronjob", "cj"}},
	{"autoscaling", "HorizontalPodAutoscaler", []string{"horizontalpodautoscalers", "horizontalpodautoscaler", "hpa"}},
	{"networking.k8s.io", "Ingress", []string{"ingresses", "ingress", "ing"}},
	{"networking.k8s.io", "NetworkPolicy", []string{"networkpolicies", "networkpolicy", "netpol"}},
	{"policy", "PodDisruptionBudget", []string{"poddisruptionbudgets", "poddisruptionbudget", "pdb"}},
	{"coordination.k8s.io", "Lease", []string{"leases", "lease"}},
	{"discovery.k8s.io", "EndpointSlice", []string{"endpointslices", "endpointslice"}},
}

// createSubverbs are the create sub-verbs that make one of the namespaced kinds above.
var createSubverbs = map[string]bool{
	"configmap": true, "cm": true, "cronjob": true, "cj": true, "deployment": true, "deploy": true,
	"ingress": true, "ing": true, "job": true, "poddisruptionbudget": true, "pdb": true,
	"quota": true, "resourcequota": true, "secret": true, "service": true, "svc": true,
	"serviceaccount": true, "sa": true,
}

var (
	namespacedResources = map[string]string{} // resource or short name -> API group
	namespacedKinds     = map[string]string{} // kind -> API group
)

func init() {
	for _, r := range namespacedTable {
		namespacedKinds[r.kind] = r.group
		for _, n := range r.names {
			namespacedResources[n] = r.group
		}
	}
}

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
// first; flags follow it. A write additionally needs the switch on, the test namespace and a
// namespaced kind.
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
	fl, err := scanFlags(verb, rest)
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
	case len(fl.unsure) > 0:
		return cl, refuse("on a write, give --%s its value with = (--%s=<value>)", fl.unsure[0], fl.unsure[0])
	case fl.dashdash && verb != "run":
		return cl, refuse("%s may not use \"--\"", verb)
	}
	if err := checkTargets(verb, fl); err != nil {
		return cl, err
	}
	for _, v := range fl.files {
		paths, err := filenameList(v)
		if err != nil {
			return cl, err
		}
		for _, p := range paths {
			if err := checkManifest(p, c.testNS); err != nil {
				return cl, err
			}
		}
	}
	return cl, nil
}

// filenameList splits one -f value the way kubectl does. kubectl's -f is a string slice, which
// reads its value as one CSV record, so "a.yaml,b.yaml" names two files. A value whose CSV
// reading depends on quoting or line breaks is refused rather than split by hand, and so is an
// empty value or part.
func filenameList(v string) ([]string, error) {
	if v == "" || strings.ContainsAny(v, "\"\r\n") {
		return nil, refuse("a write's -f value %q is not a plain file list", v)
	}
	parts, err := csv.NewReader(strings.NewReader(v)).Read()
	if err != nil {
		return nil, refuse("a write's -f value %q is not a plain file list", v)
	}
	for _, p := range parts {
		if p == "" {
			return nil, refuse("a write's -f value %q names an empty file", v)
		}
	}
	return parts, nil
}

type flags struct {
	namespace  string
	allNS      bool
	all        bool
	kustomize  bool
	files      []string
	positional []string // tokens before kubectl's "--" that deskkube did not read as a flag value
	unsure     []string // long flags given without "=" whose arity deskkube does not know
	dashdash   bool     // the argv holds kubectl's own "--"
}

// scanFlags walks the flags of a kubectl argv up to its own "--", reading shorthands with the
// verb's own table. It refuses the denied flags, the --as family, -s, any shorthand not in the
// table, a flag value that begins with "-", and a "--" or flag that an unknown long flag given
// without "=" may have taken as its value. It records the namespace, -A, --all, -k and -f.
func scanFlags(verb string, args []string) (*flags, error) {
	sh, ok := verbShorthands[verb]
	if !ok {
		return nil, refuse("verb %q has no flag table", verb)
	}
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
	// next takes the token after a value-taking flag as its value. kubectl would take a token
	// that begins with "-" as the value too, so it is refused rather than read either way.
	next := func(i *int, flag string) (string, error) {
		if *i+1 >= len(args) {
			return "", refuse("flag %s needs a value", flag)
		}
		*i++
		v := args[*i]
		if strings.HasPrefix(v, "-") && v != "-" {
			return "", refuse("the value after %s begins with \"-\" (%q); attach it as %s=<value>", flag, v, flag)
		}
		return v, nil
	}
	open := "" // the previous token was a long flag of unknown arity given without "="
	for i := 0; i < len(args); i++ {
		a := args[i]
		prev := open
		open = ""
		if a == "--" {
			if prev != "" {
				return nil, refuse("--%s may take \"--\" as its value; write --%s=<value>", prev, prev)
			}
			f.dashdash = true
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			f.positional = append(f.positional, a)
			continue
		}
		if prev != "" {
			return nil, refuse("--%s may take %q as its value; write --%s=<value>", prev, a, prev)
		}
		if strings.HasPrefix(a, "--") {
			name, val, hasVal := strings.Cut(a[2:], "=")
			// kubectl folds "_" into "-" in flag names, so --client_key is --client-key.
			name = strings.ReplaceAll(name, "_", "-")
			if deniedFlags[name] || strings.HasPrefix(name, "as") {
				return nil, refuse("flag --%s is not allowed", name)
			}
			var err error
			switch name {
			case "namespace":
				if !hasVal {
					if val, err = next(&i, "--namespace"); err != nil {
						return nil, err
					}
				}
				if err := setNS(val); err != nil {
					return nil, err
				}
			case "filename":
				if !hasVal {
					if val, err = next(&i, "--filename"); err != nil {
						return nil, err
					}
				}
				f.files = append(f.files, val)
			case "kustomize":
				if !hasVal {
					if _, err = next(&i, "--kustomize"); err != nil {
						return nil, err
					}
				}
				f.kustomize = true
			case "all-namespaces":
				f.allNS = val != "false"
			case "all":
				f.all = val != "false"
			default:
				if !hasVal && !boolLongFlags[name] {
					open = name
					f.unsure = append(f.unsure, name)
				}
			}
			continue
		}
		// A single-dash token is a run of shorthands; the first value-taking one ends it.
		for j := 1; j < len(a); j++ {
			ch := a[j]
			if ch == 's' {
				return nil, refuse("flag -s (--server) is not allowed")
			}
			isValue := strings.IndexByte(sh.value, ch) >= 0 || strings.IndexByte(globalShorthands.value, ch) >= 0
			isBool := strings.IndexByte(sh.boolean, ch) >= 0 || strings.IndexByte(globalShorthands.boolean, ch) >= 0
			if !isValue && !isBool {
				return nil, refuse("flag -%c is not one deskkube knows for %s; use its long form", ch, verb)
			}
			if isBool {
				if ch == 'A' {
					f.allNS = true
				}
				if j+1 < len(a) && a[j+1] == '=' {
					break // -A=true: the rest of the token is this flag's value
				}
				continue
			}
			var val string
			switch {
			case j+1 < len(a) && a[j+1] == '=':
				val = a[j+2:]
			case j+1 < len(a):
				val = a[j+1:]
			default:
				v, err := next(&i, "-"+string(ch))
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

// checkTargets refuses a write whose positional arguments name a kind that is not namespaced,
// or that names no objects at all. run makes one pod; apply and replace take -f only.
func checkTargets(verb string, f *flags) error {
	pos := f.positional
	switch verb {
	case "run":
		return nil
	case "apply", "replace":
		if len(pos) > 0 {
			return refuse("%s takes its objects from -f only, not %q", verb, pos[0])
		}
	case "create":
		if len(pos) > 0 {
			if !createSubverbs[strings.ToLower(pos[0])] {
				return refuse("create %s does not make a namespaced kind deskkube allows", pos[0])
			}
			return nil
		}
	default:
		if verb == "label" || verb == "annotate" {
			// kubectl reads a token with "=" or a trailing "-" as a label or annotation.
			var res []string
			for _, p := range pos {
				if !strings.Contains(p, "=") && !strings.HasSuffix(p, "-") {
					res = append(res, p)
				}
			}
			pos = res
		}
		for k, p := range pos {
			typ, _, slash := strings.Cut(p, "/")
			if !slash && k > 0 {
				continue // a NAME after the TYPE
			}
			for _, t := range strings.Split(typ, ",") {
				if !namespacedResource(t) {
					return refuse("%s on %q: not a namespaced kind deskkube allows", verb, t)
				}
			}
		}
	}
	if len(pos) == 0 && len(f.files) == 0 {
		return refuse("a write names its objects as TYPE NAME, TYPE/NAME or -f <manifest>")
	}
	return nil
}

// namespacedResource reports whether a TYPE argument, with an optional ".group" suffix, is a
// listed namespaced resource in its own API group.
func namespacedResource(t string) bool {
	name, group, _ := strings.Cut(strings.ToLower(t), ".")
	g, ok := namespacedResources[name]
	return ok && (group == "" || group == g)
}

// checkManifest refuses a -f manifest that deskkube cannot read as local YAML, or any of whose
// objects is not a listed namespaced kind or names a namespace other than the test namespace.
func checkManifest(p, testNS string) error {
	// kubectl reads "-" as stdin and an http:// or https:// value as a URL whatever is on disk,
	// so those are refused by their spelling before the file is looked at.
	if l := strings.ToLower(p); p == "-" || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		return refuse("a write's -f must name a local manifest file, not stdin or a URL (%q)", p)
	}
	// A directory, a device or a FIFO is not a local regular file, so it is refused here.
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
		if err := docTarget(doc, testNS, p); err != nil {
			return err
		}
	}
}

// docTarget checks one object, and the items of a List. kubectl decodes any object that carries
// an "items" key as a list and acts on the items, not the object, so only a v1 List may carry
// one, and each of its items must be an object of its own.
func docTarget(doc map[string]any, testNS, p string) error {
	if doc == nil {
		return nil
	}
	kind := fmt.Sprint(doc["kind"])
	api := fmt.Sprint(doc["apiVersion"])
	raw, hasItems := doc["items"]
	if kind == "List" && api == "v1" {
		items, ok := raw.([]any)
		if raw != nil && !ok {
			return refuse("-f %s holds a List whose items are not a list", p)
		}
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok || m == nil {
				return refuse("-f %s holds a List item that is not an object", p)
			}
			if err := docTarget(m, testNS, p); err != nil {
				return err
			}
		}
		return nil
	}
	if hasItems {
		return refuse("-f %s holds a %s (%s) with items; kubectl would act on the items, and only a v1 List may carry them", p, kind, api)
	}
	group, _, versioned := strings.Cut(api, "/")
	if !versioned {
		group = ""
	}
	if want, ok := namespacedKinds[kind]; !ok || want != group {
		return refuse("-f %s holds a %s (%s), not a namespaced kind deskkube allows", p, kind, api)
	}
	if md, ok := doc["metadata"].(map[string]any); ok {
		if ns, ok := md["namespace"]; ok && fmt.Sprint(ns) != testNS {
			return refuse("-f %s names namespace %q, not the test namespace", p, fmt.Sprint(ns))
		}
	}
	return nil
}
