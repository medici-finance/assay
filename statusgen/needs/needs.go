// Package needs reads a check's command for what it cannot do without: a login, a cluster, the
// network, a neighbouring repository. A check that lacks one of those must not start, or its
// failure would be taken for a failure of the work.
package needs

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Things a check may declare that it needs, and an operator may grant.
const (
	Forge      = "forge"      // a login at the forge
	Cluster    = "cluster"    // access to a cluster
	Database   = "database"   // a database server
	Containers = "containers" // a container engine
	Network    = "network"    // anything off this machine
)

// Things is the closed set, with the words for each.
var things = map[string]string{
	Forge: "a forge login", Cluster: "cluster access", Database: "a database", Containers: "a container engine", Network: "the network",
}

// ForgeLogins are the variables that carry a login at the forge. This tool reads none of them; it
// only knows their names, to hand one to a check that declares the need.
var ForgeLogins = []string{"GH_TOKEN", "GITHUB_TOKEN", "GITLAB_TOKEN"}

// Things are what a check may need, by name.
func Things() []string { return slices.Sorted(maps.Keys(things)) }

// Name says what a thing is; ok is false for one that is not known.
func Name(thing string) (name string, ok bool) {
	name, ok = things[thing]
	return name, ok
}

// delivery are the variables a runner sets itself when it knows the delivery: the commit, and its
// first parent. It never takes them from the machine.
var delivery = []string{"ASSAY_DELIVERY_SHA", "ASSAY_DELIVERY_BASE_SHA", "ASSAY_DELIVERY_COMMIT", "ASSAY_DELIVERY_BASE"}

// Delivery reports one of the variables that name the delivery.
func Delivery(name string) bool { return slices.Contains(delivery, name) }

// DeliveryEnv sets them all.
func DeliveryEnv(commit, base string) (env []string) {
	for i, value := range []string{commit, base, commit, base} {
		env = append(env, delivery[i]+"="+value)
	}
	return env
}

var inputRe = regexp.MustCompile(`^(DEVENV|ASSAY_TEST)_[A-Z0-9_]+$`)

// Input reports a variable a check may take from the machine it runs on. Every other name is
// refused: no tool reads these by itself, so a check cannot ask for a login or steer a program.
// A name that points at a container engine would do both.
func Input(name string) bool {
	return inputRe.MatchString(name) && !strings.HasPrefix(name, "ASSAY_TEST_DOCKER_")
}

// FolderNames is how the names of folders start that the operator may open to a check.
const FolderNames = "ASSAY_INPUT_"

var (
	folderRe = regexp.MustCompile(`^ASSAY_INPUT_[A-Z][A-Z0-9_]{0,31}$`)
	loginRe  = regexp.MustCompile(`TOKEN|SECRET|PASSW|CREDENTIAL|PRIVATE|_KEY$`)
	userRe   = regexp.MustCompile(`USER(NAME|_ID)?$|LOGIN|PASS|PWD|_PIN$`)
)

// Login reports a variable whose name says that it holds a login or who logs in.
func Login(name string) bool { return loginRe.MatchString(name) || userRe.MatchString(name) }

// Folder reads NAME=dir or NAME=map; ok is false for any entry that asks for no folder.
func Folder(entry string) (name, kind string, ok bool) {
	name, kind, _ = strings.Cut(entry, "=")
	return name, kind, strings.HasPrefix(name, FolderNames)
}

// Refused says why a check may not have a variable, or "" when it may.
func Refused(name string) string {
	switch {
	case Input(name) || Delivery(name):
		return ""
	case strings.HasPrefix(name, FolderNames):
		if !folderRe.MatchString(name) || loginRe.MatchString(name) {
			return "a folder is asked for as ASSAY_INPUT_ and up to 32 capitals, digits and _, and never by the name of a login"
		}
		return ""
	case !nameRe.MatchString(name):
		return "it is not the name of a variable: capitals, digits and _"
	}
	const allowed = "no check is given any but DEVENV_* and ASSAY_TEST_* of a service, and the ASSAY_DELIVERY_* names the runner sets"
	if c := class(name); c != "" {
		return "it is " + c + ", which programs read by themselves; " + allowed
	}
	return allowed
}

var nameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// class says what a name steers that no check may steer, or "" for one that belongs to nothing known.
func class(name string) string {
	starts := func(prefixes ...string) bool {
		return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(name, p) })
	}
	switch {
	case starts("ASSAY_TEST_DOCKER_", "DOCKER_", "CONTAINER_HOST"):
		return "of the container-engine class"
	case name == "PATH" || name == "HOME" || starts("XDG_"):
		return "of the path-and-home class"
	case starts("LD_", "DYLD_"):
		return "of the dynamic-loader class"
	case starts("NODE_", "PYTHON", "PERL", "RUBY"):
		return "of the interpreter-options class"
	case name == "SSH_AUTH_SOCK" || name == "GPG_AGENT_INFO":
		return "of the agent-socket class"
	case name == "BASH_ENV" || name == "ENV" || name == "SHELLOPTS" || name == "BASHOPTS" || starts("GIT_", "GH_", "GITHUB_", "GITLAB_", "GLAB_"):
		return "of the tool-configuration class"
	case starts("ASSAY_"):
		return "of the Assay class"
	case strings.HasSuffix(name, "_PROXY"):
		return "of the proxy class"
	case starts("GO", "CGO_") || name == "CC" || name == "CXX":
		return "of the toolchain class"
	case secretRe.MatchString(name):
		return "of the credential class"
	}
	return ""
}

var secretRe = regexp.MustCompile(`(^|_)(TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIALS?|API_?KEY|(ACCESS|PRIVATE)_KEY)(_|$)`)

// Needs is what a command uses.
type Needs struct {
	Things []string
	Repos  []string // known repositories it reaches as ../<name>
	Paths  []string // files and directories it names from where it starts
	Vars   []string // variables it uses, never sets and has no default for
	Home   bool     // a file of the operator's home directory, which no check is given
}

// tool is a program that cannot work without a thing.
type tool struct {
	thing  string
	only   []string // the subcommands that need it; all when empty
	except []string // an argument that makes the call a local one
}

var (
	about    = []string{"--version", "--help", "version", "help"}
	download = []string{"ci", "install", "i", "add", "dlx", "download"}
)

var tools = map[string]tool{
	"gh": {thing: Forge, except: about}, "glab": {thing: Forge, except: about},
	"kubectl": {thing: Cluster, except: append([]string{"kustomize", "config", "--client"}, about...)},
	"helm":    {thing: Cluster, only: []string{"install", "upgrade", "uninstall", "rollback", "list", "ls", "status", "get", "history", "test"}},
	"flux":    {thing: Cluster, except: about}, "cilium": {thing: Cluster, except: about}, "hubble": {thing: Cluster, except: about},
	"psql": {thing: Database, except: about}, "pg_dump": {thing: Database, except: about}, "pg_restore": {thing: Database, except: about},
	"pg_isready": {thing: Database, except: about}, "createdb": {thing: Database, except: about}, "dropdb": {thing: Database, except: about},
	"docker": {thing: Containers, except: append([]string{"config"}, about...)}, "podman": {thing: Containers, except: append([]string{"config"}, about...)},
	"nerdctl": {thing: Containers, except: about}, "kind": {thing: Containers, except: about}, "k3d": {thing: Containers, except: about},
	"curl": {thing: Network, except: about}, "wget": {thing: Network, except: about},
	"ssh": {thing: Network, except: []string{"-G", "-V"}}, "scp": {thing: Network}, "sftp": {thing: Network},
	"crane": {thing: Network, except: about}, "skopeo": {thing: Network, except: about},
	"gcloud": {thing: Network, except: about}, "aws": {thing: Network, except: about}, "az": {thing: Network, except: about},
	"git": {thing: Network, only: []string{"fetch", "pull", "push", "clone", "ls-remote"}},
	"npm": {thing: Network, only: download}, "pnpm": {thing: Network, only: download}, "yarn": {thing: Network, only: download},
	"pip": {thing: Network, only: download}, "pip3": {thing: Network, only: download}, "uv": {thing: Network, except: about}, "uvx": {thing: Network}, "npx": {thing: Network},
	"statusgen": {thing: Forge, only: []string{"--forge", "--acceptance-forge", "rowread", "corroborate", "--corroborate", "decision-gate", "--decision-gate"},
		except: []string{"--offline", "--forge-snapshot"}},
}

// Of reads script. known names the repositories that may stand beside the one it runs in.
func Of(script string, known []string) Needs {
	var n Needs
	cmds := commands(script)
	// A server on this machine is there only when the script starts it.
	serves := strings.Contains(strings.NewReplacer("&&", "", ">&", "", "&>", "").Replace(script), "&")
	n.calls(cmds, cmds, serves)
	ownHome := false
	set := map[string]bool{}
	for _, cmd := range cmds {
		for i, w := range cmd {
			name, value, assigned := strings.Cut(w.text, "=")
			if !assigned {
				// for, read, getopts, printf -v and the like name what they set.
				set[name] = set[name] || i > 0
			} else if !slices.Contains(variables(w.live), strings.TrimSuffix(name, "+")) || value == "" {
				set[strings.TrimSuffix(name, "+")] = true
			}
		}
	}
	for _, cmd := range cmds {
		for _, w := range cmd {
			ownHome = ownHome || strings.HasPrefix(w.text, "HOME=") && !strings.HasPrefix(w.live, "HOME=$HOME")
			n.Home = n.Home || w.tilde && strings.HasPrefix(w.text, "~/") || strings.Contains(w.live, "$HOME/") || strings.Contains(w.live, "${HOME}/")
			for _, v := range variables(w.live) {
				if t := logins[v]; t != "" && !set[v] && !slices.Contains(n.Things, t) {
					n.Things = append(n.Things, t)
				}
				if !set[v] && !slices.Contains(given, v) && !strings.HasPrefix(v, "BASH") && !slices.Contains(n.Vars, v) {
					n.Vars = append(n.Vars, v)
				}
			}
		}
	}
	n.beside(cmds, known)
	n.Paths = paths(cmds)
	n.Home = n.Home && !ownHome
	slices.Sort(n.Things)
	slices.Sort(n.Repos)
	slices.Sort(n.Vars)
	return n
}

const pathSigns = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./"

// changers are the programs that change to a folder before they do anything, with the options that name
// it as a word of its own, and those that it follows in the same word.
var changers = map[string]struct{ apart, joined []string }{
	"go":    {[]string{"-C", "--C"}, []string{"-C=", "--C="}},
	"git":   {[]string{"-C"}, nil},
	"make":  {[]string{"-C", "--directory"}, []string{"-C", "--directory="}},
	"gmake": {[]string{"-C", "--directory"}, []string{"-C", "--directory="}},
}

// starts are the words for the folder that a command starts in.
var starts = []string{"$PWD", "${PWD}", "$(pwd)"}

var bundleRe = regexp.MustCompile(`^-[bBdeikLmnpqrRsStvw]+C`) // options of make in one word, -C the last

// inside is the folder that a call changes to for itself alone, as go -C does, "" for none, and the other
// arguments, which are read from there. known is false when the folder is not written out below the start.
func inside(name string, args []word) (to string, rest []word, known bool) {
	name = path.Base(name)
	how, end := changers[name], len(args)
	if name == "go" { // it takes the option in one place, after the words of its command
		at := 0
		for at < min(2, end) && !strings.HasPrefix(args[at].text, "-") && (at == 0 || slices.Contains([]string{"mod", "work", "telemetry"}, args[0].text)) {
			at++
		}
		rest, args, end = slices.Clone(args[:at]), args[at:], min(1, end-at)
	}
	i := 0
	for known = true; i < end; i++ {
		w := args[i].whole
		if name == "make" || name == "gmake" {
			w = bundleRe.ReplaceAllString(w, "-C")
		}
		at := slices.IndexFunc(how.joined, func(o string) bool { return len(w) > len(o) && strings.HasPrefix(w, o) })
		switch {
		case slices.Contains(how.apart, w) && i+1 < len(args):
			i++
			w = args[i].whole
		case at >= 0:
			w = w[len(how.joined[at]):]
		case name == "git" && !strings.HasPrefix(w, "-"): // its command, whose -C is another
			return to, append(rest, args[i:]...), known
		case name == "git" && w == "-c" && i+1 < len(args):
			i++
			continue
		default:
			rest = append(rest, args[i])
			continue
		}
		for _, s := range starts {
			if below, ok := strings.CutPrefix(w, s); ok && (below == "" || below[0] == '/') {
				to, known, w = "", true, strings.TrimLeft(below, "/")
			}
		}
		to, known = path.Join(to, w), known && strings.Trim(w, pathSigns) == "" && !strings.HasPrefix(w, "/")
	}
	return to, append(rest, args[i:]...), known
}

// paths are the words written out in full that name a place below the start: all with a slash, what cd
// is given, and the folder of go -C. A bare word is more often no path.
func paths(cmds [][]word) (out []string) {
	for _, cmd := range cmds {
		name, args := called(cmd)
		own := len(cmd) - len(args)
		to, rest, known := inside(name, args)
		switch known = known && !strings.HasPrefix(to, ".."); {
		case !known:
			rest = nil // it leaves for a place of its own, alone
		case to == ".":
			to = ""
		case to != "" && !slices.Contains(out, to):
			out = append(out, to)
		}
		for i, w := range slices.Concat(cmd[:own], rest) {
			p := strings.TrimPrefix(w.live, "./")
			p = strings.TrimSuffix(strings.TrimSuffix(p, "/..."), "/")
			plain := w.live == w.text && strings.Trim(p, pathSigns) == ""
			if plain && p != "" && !strings.ContainsAny(p[:1], "-/.") && !strings.Contains(p, "..") && !strings.Contains(p, "//") &&
				(strings.Contains(p, "/") || name == "cd" && i > 0) {
				if to != "" && i >= own {
					p = to + "/" + p
				}
				if !slices.Contains(out, p) {
					out = append(out, p)
				}
			}
			if name == "cd" && i > 0 && strings.HasPrefix(w.text, "/") || name == "cd" && strings.Contains(w.text, "$") {
				return nil // it leaves for a place of its own
			}
		}
	}
	return out
}

// Named lists what a script may name of the repository it starts in: every word that could be a
// path, followed through cd and go -C. Only the reader can tell which of them exist. A program called by a
// bare name is none.
func Named(script string) (out []string) {
	at := ""
	for _, cmd := range commands(script) {
		name, args := called(cmd)
		own := len(cmd) - len(args)
		to, rest, known := inside(name, args)
		if !known {
			to, rest = "", nil
		}
		for i, w := range slices.Concat(cmd[:own], []word{{text: to}}, rest) {
			if w.text == "" || strings.ContainsAny(w.text[:1], "-/") || strings.ContainsAny(w.text, "\\:*?[]=$") || name != "" && i == own-1 && !strings.Contains(name, "/") {
				continue
			}
			from := at
			if i > own {
				from = path.Join(at, to)
			}
			p := path.Join(from, strings.TrimSuffix(w.text, "..."))
			if p == "." || p == ".." || strings.HasPrefix(p, "../") || p == ".git" || strings.HasPrefix(p, ".git/") {
				continue
			}
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
		if name == "cd" && len(args) > 0 {
			to := args[0].text
			if strings.ContainsAny(to, "$~") || strings.HasPrefix(to, "/") || to == "-" || to == "" {
				return out // it leaves for a place of its own
			}
			at = path.Join(at, to)
		}
	}
	return out
}

// logins are the variables that hand a thing over: a command that reads one uses the thing.
var logins = map[string]string{"GH_TOKEN": Forge, "GITHUB_TOKEN": Forge, "GITLAB_TOKEN": Forge, "KUBECONFIG": Cluster}

// given are the variables every check has, from the runner or from bash itself.
var given = strings.Fields("HOME TMPDIR PATH PWD OLDPWD USER LOGNAME SHELL LANG TZ TERM IFS UID EUID PPID RANDOM SECONDS LINENO PIPESTATUS REPLY HOSTNAME OSTYPE HOSTTYPE MACHTYPE OPTARG OPTIND FUNCNAME SRANDOM EPOCHSECONDS EPOCHREALTIME GOPATH GOCACHE GOMODCACHE GOFLAGS")

// variables lists the names s expands that look like settings, in capitals, and are not guarded by
// a default.
func variables(s string) (out []string) {
	const capitals = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for {
		_, rest, ok := strings.Cut(s, "$")
		if !ok {
			return out
		}
		s = rest
		braced := strings.HasPrefix(rest, "{")
		rest = strings.TrimPrefix(rest, "{")
		n := len(rest) - len(strings.TrimLeft(rest, capitals+"0123456789_"))
		name, after := rest[:n], rest[n:]
		lower := after != "" && strings.Trim(after[:1], "abcdefghijklmnopqrstuvwxyz") == ""
		guarded := braced && after != "" && strings.ContainsAny(strings.TrimPrefix(after, ":")[:min(1, len(strings.TrimPrefix(after, ":")))], "-+=")
		if n > 1 && strings.Contains(capitals, name[:1]) && !lower && !guarded {
			out = append(out, name)
		}
	}
}

// beside adds the known repositories that cmds reach, also through a variable that the script itself
// sets and through a script handed to a shell.
func (n *Needs) beside(cmds [][]word, known []string) {
	is := values(cmds)
	for _, cmd := range cmds {
		if name, args := called(cmd); name != "" {
			for _, more := range inner(path.Base(name), args) {
				n.beside(commands(more), known)
			}
		}
		for _, w := range cmd {
			at := []string{w.live}
			for name, of := range is {
				for _, v := range of {
					if s := strings.NewReplacer("${"+name+"}", v, "$"+name, v).Replace(w.live); s != w.live {
						at = append(at, s)
					}
				}
			}
			for _, r := range known {
				if !slices.Contains(n.Repos, r) && slices.ContainsFunc(at, func(s string) bool { return reaches(s, r) }) {
					n.Repos = append(n.Repos, r)
				}
			}
		}
	}
}

// values are what a script sets its variables to: NAME=value, and each word of a for loop.
func values(cmds [][]word) map[string][]string {
	out := map[string][]string{}
	for _, cmd := range cmds {
		if len(cmd) > 3 && cmd[0].text == "for" && cmd[2].text == "in" {
			for _, w := range cmd[3:] {
				out[cmd[1].text] = append(out[cmd[1].text], w.text)
			}
		}
		for _, w := range cmd {
			if name, value, _ := strings.Cut(w.text, "="); assignment(w.text) {
				out[name] = append(out[name], value)
			}
		}
	}
	return out
}

// reaches reports ../name as a path, as the end or the middle of one, or as the default of a
// variable, ${X:-../name}.
func reaches(s, name string) bool {
	for {
		i := strings.Index(s, "../"+name)
		if i < 0 {
			return false
		}
		before, after := s[:i], s[i+3+len(name):]
		if (before == "" || strings.ContainsAny(before[len(before)-1:], "/=:,-+")) && (after == "" || strings.ContainsAny(after[:1], "/:,;}")) {
			return true
		}
		s = after
	}
}

func (n *Needs) calls(cmds, all [][]word, serves bool) {
	for _, cmd := range cmds {
		name, args := called(cmd)
		for _, more := range inner(name, args) {
			n.calls(commands(more), all, serves)
		}
		t, ok := tools[path.Base(name)]
		system := !strings.Contains(name, "/") || strings.HasPrefix(name, "/usr/") || strings.HasPrefix(name, "/bin/")
		if ok && system && t.needed(path.Base(name), args, serves) && !standIn(all, name) && !slices.Contains(n.Things, t.thing) {
			n.Things = append(n.Things, t.thing)
		}
	}
}

// standIn: the script writes a program of this name itself, as tests of a caller do.
func standIn(all [][]word, name string) bool {
	return slices.ContainsFunc(all, func(cmd []word) bool {
		return slices.ContainsFunc(cmd, func(w word) bool {
			return strings.HasSuffix(w.text, "/"+name) && !strings.HasPrefix(w.text, "/usr/") && !strings.HasPrefix(w.text, "/bin/")
		})
	})
}

func (t tool) needed(name string, args []word, serves bool) bool {
	var plain []string // arguments that are neither options nor the value of git's -C and -c
	if slices.ContainsFunc(args, func(a word) bool { return slices.Contains(t.except, a.text) }) {
		return false
	}
	for i, a := range args {
		option := strings.HasPrefix(a.text, "-")
		if option && slices.Contains(t.only, a.text) {
			return true
		}
		if !option && (i == 0 || args[i-1].text != "-C" && args[i-1].text != "-c") {
			plain = append(plain, a.text)
		}
	}
	if len(t.only) > 0 && (len(plain) == 0 || !slices.Contains(t.only, plain[0])) {
		return false
	}
	here := func(s string) bool {
		return strings.Contains(s, "://localhost") || strings.Contains(s, "://127.0.0.1") || strings.HasPrefix(s, "localhost:") || strings.HasPrefix(s, "127.0.0.1:")
	}
	switch name {
	case "flux": // its other commands reach the cluster in a dry run too
		return len(plain) == 0 || plain[0] != "build" || !slices.ContainsFunc(args, func(a word) bool { return a.text == "--dry-run" })
	case "curl", "wget":
		return !serves || !slices.ContainsFunc(plain, here)
	case "git":
		// A path is a repository on this machine; anything else is a remote.
		return len(plain) == 1 || !strings.ContainsAny(plain[1][:min(1, len(plain[1]))], "./$") && !strings.HasPrefix(plain[1], "file://")
	}
	return true
}

var (
	// words that stand before a command, and options of theirs that take a value
	before  = strings.Fields("if then else elif while until do ! { } time nohup exec builtin sudo env nice stdbuf command timeout xargs")
	valued  = strings.Fields("-u -I -s -k -n -P -L")
	numbers = "0123456789smhd."
)

// called finds the program a simple command starts, past assignments and words like env or
// timeout. It is "" when there is none, or when the command only asks where a program is.
func called(cmd []word) (name string, args []word) {
	wrapped := false
	for i := 0; i < len(cmd); i++ {
		w := cmd[i].text
		switch {
		case slices.Contains(before, w):
			if w == "command" && i+1 < len(cmd) && strings.HasPrefix(cmd[i+1].text, "-") {
				return "", nil
			}
			wrapped = true
		case assignment(w):
		case wrapped && slices.Contains(valued, w):
			i++
		case wrapped && (strings.HasPrefix(w, "-") || w == "{}" || strings.Trim(w, numbers) == ""):
		default:
			return w, cmd[i+1:]
		}
	}
	return "", nil
}

func assignment(w string) bool {
	name, _, ok := strings.Cut(w, "=")
	return ok && name != "" && strings.Trim(strings.TrimSuffix(name, "+"), "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") == ""
}
