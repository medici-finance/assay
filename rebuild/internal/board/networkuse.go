package board

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Whether a command's text names a tool that goes to the network. What cannot be read is told apart from "no".

var (
	networkTools = strings.Fields("curl wget gh glab kubectl helm ssh scp rsync nc ncat telnet ftp sftp dig nslookup ping docker podman " +
		"npm npx pnpm yarn pip pip3 cargo aws gcloud az terraform vault bao")
	networkGit    = strings.Fields("fetch pull push clone ls-remote submodule remote")
	opaqueRunners = strings.Fields("make gmake just task mage ninja bazel bazelisk gradle gradlew mvn mvnw eval")
	shellNames    = strings.Fields("sh bash zsh dash ksh ash")
	assignmentRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
)

// wrapper is a command that runs the command after it.
type wrapper struct {
	takes    string // the options that take the next word
	operands int    // words of its own before the command
}

var wrappers = map[string]wrapper{
	"env":        {"-u -C -S --unset --chdir", 0},
	"timeout":    {"-k -s --kill-after --signal", 1},
	"nice":       {"-n --adjustment", 0},
	"nohup":      {},
	"sudo":       {"-u -g -h -p -C -D -R -T -r -t -U", 0},
	"doas":       {"-u -C", 0},
	"xargs":      {"-I -n -P -d -E -L -s -a -J", 0},
	"command":    {},
	"exec":       {"-a", 0},
	"time":       {"-f -o", 0},
	"stdbuf":     {"-i -o -e", 0},
	"setsid":     {},
	"ionice":     {"-c -n -p", 0},
	"chrt":       {"", 1},
	"caffeinate": {"-t -w", 0},
}

func usesNetwork(command string, depth int) (network, readable bool) {
	if depth > 3 {
		return false, false
	}
	words, err := inputWords(command)
	if err != nil {
		return false, false
	}
	readable = true
	var simple []string
	for _, w := range append(words, "\x00") {
		if !strings.HasPrefix(w, "\x00") {
			simple = append(simple, w)
			continue
		}
		if len(simple) > 0 {
			n, r := simpleUsesNetwork(simple, depth)
			network, readable = network || n, readable && r
		}
		simple = nil
	}
	return network, network || readable
}

func simpleUsesNetwork(words []string, depth int) (network, readable bool) {
	if slices.ContainsFunc(words, func(w string) bool { return strings.Contains(w, "://") }) {
		return true, true
	}
	skipAssigned := func() {
		for len(words) > 0 && assignmentRe.MatchString(words[0]) {
			words = words[1:]
		}
	}
	skipAssigned()
	for len(words) > 0 {
		name := path.Base(words[0])
		wrap, ok := wrappers[name]
		if !ok {
			break
		}
		words = words[1:]
		if name == "env" {
			nested, known := unwrapEnv(&words)
			if !known {
				return false, false
			}
			if nested != "" {
				return usesNetwork(nested, depth+1)
			}
		} else {
			for len(words) > 0 && strings.HasPrefix(words[0], "-") && words[0] != "-" {
				takes := slices.Contains(strings.Fields(wrap.takes), words[0])
				if words = words[1:]; takes && len(words) > 0 {
					words = words[1:]
				}
			}
		}
		words = words[min(wrap.operands, len(words)):]
		if name == "env" {
			skipAssigned()
		}
	}
	if len(words) == 0 {
		return false, true
	}
	name, rest := path.Base(words[0]), words[1:]
	switch {
	case slices.Contains(networkTools, name):
		return true, true
	case slices.Contains(opaqueRunners, name):
		return false, false
	case slices.Contains(shellNames, name):
		i := slices.IndexFunc(rest, func(a string) bool { return shortFlags(a) && strings.Contains(a, "c") })
		if i < 0 {
			return false, true
		}
		if i+1 >= len(rest) {
			return false, false
		}
		return usesNetwork(rest[i+1], depth+1)
	case name == "git":
		return slices.ContainsFunc(rest, func(a string) bool { return slices.Contains(networkGit, a) }), true
	case name == "go":
		return goUsesNetwork(rest), true
	case name == "find":
		i := slices.IndexFunc(rest, func(a string) bool { return in(a, "-exec", "-execdir", "-ok", "-okdir") })
		for ; i >= 0 && i+1 < len(rest); i++ {
			if in(rest[i], "-exec", "-execdir", "-ok", "-okdir") {
				return simpleUsesNetwork(rest[i+1:], depth)
			}
		}
	}
	return false, true
}

func shortFlags(w string) bool { return len(w) > 1 && w[0] == '-' && w[1] != '-' }

// unwrapEnv drops env's own words. nested is the command an -S option holds; known is false for an option it does not know.
func unwrapEnv(words *[]string) (nested string, known bool) {
	next := func() (string, bool) {
		if len(*words) == 0 {
			return "", false
		}
		w := (*words)[0]
		*words = (*words)[1:]
		return w, true
	}
	split := func(val string, given bool) (string, bool) {
		if !given {
			var ok bool
			if val, ok = next(); !ok {
				return "", false
			}
		}
		parts := []string{val}
		for _, w := range *words {
			parts = append(parts, "'"+strings.ReplaceAll(w, "'", `'\''`)+"'")
		}
		return strings.Join(parts, " "), true
	}
	for len(*words) > 0 {
		w := (*words)[0]
		if !assignmentRe.MatchString(w) && (!strings.HasPrefix(w, "-") || w == "-") {
			break
		}
		next()
		if val, ok := strings.CutPrefix(w, "--split-string="); ok {
			return split(val, true)
		}
		if w == "--split-string" {
			if len(*words) == 0 {
				continue
			}
			return split("", false)
		}
		if !shortFlags(w) {
			if in(w, "--unset", "--chdir") {
				next()
			}
			continue
		}
		flag, val := envFlag(w)
		switch {
		case flag == '?':
			return "", false
		case flag == 'S' && val == "" && len(*words) > 0:
			return split("", false)
		case flag == 'S' && val != "":
			return split(val, true)
		case flag != 0 && val == "":
			next()
		}
	}
	return "", true
}

// envFlag is the option of a bundle that takes a value, with the value if it is joined on; '?' for one env does not have.
func envFlag(w string) (flag byte, val string) {
	for i := 1; i < len(w); i++ {
		switch {
		case strings.IndexByte("i0v", w[i]) >= 0:
		case strings.IndexByte("uCSaPLU", w[i]) >= 0:
			return w[i], w[i+1:]
		default:
			return '?', ""
		}
	}
	return 0, ""
}

func goUsesNetwork(args []string) bool {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if args[0] == "-C" && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return false
	}
	switch rest := args[1:]; args[0] {
	case "get", "install":
		return true
	case "run":
		return slices.ContainsFunc(rest, func(a string) bool { return strings.Contains(a, "@") && !strings.HasPrefix(a, "-") })
	case "mod":
		return len(rest) > 0 && in(rest[0], "download", "tidy", "vendor")
	}
	return false
}
