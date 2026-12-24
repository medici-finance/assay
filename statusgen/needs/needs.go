// Package needs reads a check's command for what it cannot do without: a login, a cluster, the
// network, a neighbouring repository. A check that lacks one of those must not start, or its
// failure would be taken for a failure of the work.
package needs

import (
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

// Name says what a thing is; ok is false for one that is not known.
func Name(thing string) (name string, ok bool) {
	name, ok = things[thing]
	return name, ok
}

// delivery are the variables a runner sets when it knows the delivery: the commit, and its first parent.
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

var (
	variableRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	// Names a tool or the shell reads by itself, and names of a credential.
	steersRe = regexp.MustCompile(`^(PATH|HOME|SHELL|USER|LOGNAME|IFS|ENV|TMPDIR|TERM|.*_PROXY|(LD|DYLD|GIT|GO|XDG|PYTHON|NODE|PERL|RUBY|BASH|SSH|GH|GITHUB|GITLAB|DOCKER|KUBE|PG|AWS|ASSAY)[A-Z0-9]*(_.*)?)$`)
	secretRe = regexp.MustCompile(`TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|PRIVATE|_KEY$`)
)

// Variable reports a name of its own, which a check may ask for in its needs: nothing but the
// command reads it, so it changes no tool and holds no login.
func Variable(name string) bool {
	return variableRe.MatchString(name) && !steersRe.MatchString(name) && !secretRe.MatchString(name)
}

var directoryRe = regexp.MustCompile(`^ASSAY_INPUT_[A-Z][A-Z0-9_]{0,31}$`)

// Directory reports a name in which an operator hands a directory to a check.
func Directory(name string) bool { return directoryRe.MatchString(name) && !secretRe.MatchString(name) }

// Split parts what a check needs into things and variables.
func Split(entries []string) (things, vars []string) {
	for _, e := range entries {
		if Variable(e) {
			vars = append(vars, e)
		} else {
			things = append(things, e)
		}
	}
	return things, vars
}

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
				if !set[v] && !slices.Contains(given, v) && !strings.HasPrefix(v, "BASH") && !slices.Contains(n.Vars, v) {
					n.Vars = append(n.Vars, v)
				}
			}
			for _, r := range known {
				if beside(w.live, r) && !slices.Contains(n.Repos, r) {
					n.Repos = append(n.Repos, r)
				}
			}
		}
	}
	n.Paths = paths(cmds)
	n.Home = n.Home && !ownHome
	slices.Sort(n.Things)
	slices.Sort(n.Repos)
	slices.Sort(n.Vars)
	return n
}

// paths are the words written out in full that name a place below the start: all with a slash, and
// what cd is given. A bare word is more often no path.
func paths(cmds [][]word) (out []string) {
	for _, cmd := range cmds {
		name, _ := called(cmd)
		for i, w := range cmd {
			p := strings.TrimPrefix(w.live, "./")
			p = strings.TrimSuffix(strings.TrimSuffix(p, "/..."), "/")
			plain := w.live == w.text && strings.Trim(p, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./") == ""
			if plain && p != "" && !strings.ContainsAny(p[:1], "-/.") && !strings.Contains(p, "..") && !strings.Contains(p, "//") &&
				(strings.Contains(p, "/") || name == "cd" && i > 0) && !slices.Contains(out, p) {
				out = append(out, p)
			}
			if name == "cd" && i > 0 && strings.HasPrefix(w.text, "/") || name == "cd" && strings.Contains(w.text, "$") {
				return nil // it leaves for a place of its own
			}
		}
	}
	return out
}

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

// beside reports ../name as a path, or the end or the middle of one.
func beside(s, name string) bool {
	for {
		i := strings.Index(s, "../"+name)
		if i < 0 {
			return false
		}
		before, after := s[:i], s[i+3+len(name):]
		if (before == "" || strings.ContainsAny(before[len(before)-1:], "/=:,")) && (after == "" || strings.ContainsAny(after[:1], "/:,;")) {
			return true
		}
		s = after
	}
}

func (n *Needs) calls(cmds, all [][]word, serves bool) {
	for _, cmd := range cmds {
		name, args := called(cmd)
		switch name {
		case "sh", "bash", "dash", "zsh", "eval":
			for i, a := range args {
				if name == "eval" || i > 0 && strings.HasPrefix(args[i-1].text, "-") && strings.HasSuffix(args[i-1].text, "c") {
					more := commands(a.text)
					n.calls(more, all, serves)
				}
			}
			continue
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
