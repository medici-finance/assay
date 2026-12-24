package preflight

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const worldVersion = 1

// The inputs of a run. The last two are prefixes.
const (
	WorldSource     = "source"
	WorldTool       = "tool"
	WorldRuntime    = "runtime"
	WorldCapability = "capability"
	worldSibling    = "sibling:"
	worldInstrument = "instrument:"
)

// World is what a run was admitted with. Whatever it rests on must still hold when it lands.
type World struct {
	Version int
	Repo    string `json:",omitempty"`
	Root    string
	Inputs  map[string]string
	Paths   map[string]string `json:",omitempty"`
	Scanned int
}

func (w World) Digest() string {
	var b strings.Builder
	fmt.Fprintf(&b, "v%d\nrepo=%s\nroot=%s\n", w.Version, w.Repo, w.Root)
	for _, k := range kit.SortedKeys(w.Inputs) {
		fmt.Fprintf(&b, "%s=%s|%s\n", k, w.Inputs[k], w.Paths[k])
	}
	return kit.Sha256Hex([]byte(b.String()))
}

type WorldSpec struct {
	Root, Repo  string
	Source      string // the commit the root must be at, "" for any
	Siblings    []string
	Instruments []string
	Capability  Check
	Base        *World // an admission of the root, whose capability evidence is carried
}

// SpecFromBrief reads what one run needs from its brief and the commands it runs.
func SpecFromBrief(root, brief string, commands []string) WorldSpec {
	return WorldSpec{Root: root, Siblings: declaredSiblings(brief), Instruments: instruments(root, commands)}
}

const noInput = "no prerequisite was read"

type Admission struct {
	World  World
	Checks []Check
}

func (a Admission) Ready() bool { return a.worst() == Clean }

func (a Admission) worst() State {
	worst := Clean
	if len(a.Checks) == 0 {
		worst = Unknown
	}
	for _, c := range a.Checks {
		if c.State == Failed || c.State == Unknown && worst == Clean {
			worst = c.State
		}
	}
	return worst
}

// Reason tells what is held before what could not be read.
func (a Admission) Reason() string {
	var held, unread []string
	for _, c := range a.Checks {
		switch c.State {
		case Failed:
			held = append(held, c.Name+": "+c.Detail)
		case Unknown:
			unread = append(unread, c.Name+": "+c.Detail)
		}
	}
	if len(a.Checks) == 0 {
		unread = []string{noInput}
	}
	if len(held) > 0 {
		return kit.OneLine("environment hold: " + strings.Join(append(held, unread...), "; "))
	}
	if len(unread) > 0 {
		return kit.OneLine("environment could-not-check: " + strings.Join(unread, "; "))
	}
	return ""
}

func (a Admission) Err() error {
	if a.Ready() {
		return nil
	}
	return kit.Unverifiable(a.Reason(), nil)
}

func (a Admission) Check() Check {
	out := Check{Name: RunWorld, State: a.worst(), Refs: "example-stream/50"}
	if out.State == Clean {
		out.Detail = fmt.Sprintf("prerequisite record %s admitted (%d declared sibling/instrument input(s))", a.World.Digest()[:12], a.World.Scanned)
		return out
	}
	if len(a.Checks) == 0 {
		out.Detail, out.Remediation = noInput, "admit the run with a WorldSpec naming its root"
		return out
	}
	var fix []string
	for _, c := range a.Checks {
		if !c.State.Passing() {
			fix = append(fix, c.Remediation)
		}
	}
	out.Detail, out.Remediation = a.Reason(), strings.Join(fix, "; ")
	return out
}

// Admit reads every input of a run and records those that hold.
func Admit(spec WorldSpec) Admission {
	root := or(spec.Root, ".")
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	a := Admission{World: World{Version: worldVersion, Repo: spec.Repo, Root: root, Inputs: map[string]string{}, Paths: map[string]string{}}}
	ok := func(key, value, detail string) {
		a.World.Inputs[key] = value
		a.Checks = append(a.Checks, Check{Name: key, State: Clean, Detail: detail})
	}
	not := func(state State, key, detail, fix string) {
		a.Checks = append(a.Checks, Check{Name: key, State: state, Detail: detail, Remediation: fix})
	}
	if rev, err := revision(root); err != nil {
		not(Unknown, WorldSource, "cannot read the root revision at "+root+": "+kit.OneLine(err.Error()),
			"run from a readable git checkout of the root")
	} else if spec.Source != "" && spec.Source != rev {
		not(Failed, WorldSource, "root revision "+short(rev)+" differs from the admitted "+short(spec.Source),
			"re-admit the run at the root's current revision")
	} else {
		ok(WorldSource, rev, "root at "+short(rev))
	}
	pins := kit.NearestPinRoot(root)
	host := hostRuntime()
	ok(WorldRuntime, host, "host runtime "+host)

	running := kit.ReleaseTagOrDev()
	if state, detail, fix := judgeTool(pins, host, running); state == Clean {
		ok(WorldTool, running, detail)
	} else {
		not(state, WorldTool, detail, fix)
	}

	c := spec.Capability
	switch {
	case spec.Base != nil && spec.Base.Inputs[WorldCapability] != "":
		ok(WorldCapability, spec.Base.Inputs[WorldCapability], "carried from the root admission")
	case c.State == Failed:
		not(Failed, WorldCapability, "denied App capability: "+c.Detail, orBlank(c.Remediation, "grant the role's App the scope its duty needs"))
	case c.State.Passing() && c.Name != "":
		ok(WorldCapability, c.Name+"="+string(c.State), c.Name+" "+string(c.State))
	default:
		detail := "no App capability evidence was read"
		if c.Detail != "" {
			detail += ": " + c.Detail
		}
		not(Unknown, WorldCapability, detail,
			orBlank(c.Remediation, "run the envelope preflight so its app-scopes check is the capability evidence"))
	}

	roots, _ := kit.Roots()
	for _, rel := range distinct(spec.Siblings) {
		key, dir := worldSibling+rel, siblingDir(root, rel, roots)
		a.World.Paths[key] = dir
		found, err := isDir(dir)
		if err != nil || !found {
			why := "declared sibling is not materialized at " + dir
			if err != nil {
				why = "cannot stat declared sibling at " + dir + ": " + kit.OneLine(err.Error())
			}
			not(Unknown, key, why, "materialize "+rel+" locally (resolve its location via "+kit.EnvRoots+")")
			continue
		}
		rev, err := revision(dir)
		if err != nil {
			not(Unknown, key, "cannot read the sibling revision at "+dir+": "+kit.OneLine(err.Error()), "make "+dir+" a readable git checkout")
			continue
		}
		ok(key, rev, rel+" at "+short(rev))
		a.World.Scanned++
	}
	for _, name := range distinct(spec.Instruments) {
		key := worldInstrument + name
		path, digest, err := instrument(name)
		if err != nil {
			not(Unknown, key, "instrument "+name+" is not available: "+kit.OneLine(err.Error()), "install the pinned "+name+" on PATH")
			continue
		}
		if state, detail, fix := judgeInstrument(pins, host, name, path, digest); state == Clean {
			ok(key, "sha256:"+digest, detail)
			a.World.Scanned++
		} else {
			not(state, key, detail, fix)
		}
	}
	if !a.Ready() {
		a.World.Paths = nil
	}
	return a
}

func judgeTool(pins, host, running string) (state State, detail, fix string) {
	if pins == "" {
		return Clean, "desk-tools " + running + " (no pin file applies)", ""
	}
	tag, artifact, found := kit.DeskToolsReleasePin(pins, host)
	switch {
	case !found && pinnedElsewhere(pins, kit.DeskTools):
		return Failed, "unsupported runtime: no desk-tools pin for " + host + " in " + filepath.Join(pins, kit.AssayVersionsFile),
			"run the verifier on a pinned platform, or pin desk-tools-" + host
	case !found:
		return Clean, "desk-tools " + running + " (no desk-tools pin line)", ""
	case running == "dev":
		return Unknown, "unstamped desk-tools build cannot be matched to the " + artifact + " pin " + tag,
			"run the pinned desk-tools release (" + tag + ")"
	case bareTag(running) != bareTag(tag):
		return Failed, "pin drift: desk-tools " + running + " runs but " + artifact + " pins " + tag,
			kit.PinRemedy(running, tag, pins, "install the pinned desk-tools release ("+tag+")")
	}
	return Clean, "desk-tools " + running + " matches " + artifact, ""
}

func judgeInstrument(pins, host, name, path, digest string) (state State, detail, fix string) {
	if pins == "" {
		return Clean, name + " at " + path + " (no pin file applies)", ""
	}
	raw, err := os.ReadFile(filepath.Join(pins, kit.AssayVersionsFile))
	if err != nil {
		return Unknown, "cannot read the " + name + " pin: " + kit.OneLine(err.Error()), "make the pin file readable"
	}
	line := name + "-" + host
	lines := []string{line}
	if strings.HasPrefix(host, "windows-") {
		lines = []string{line + ".exe", line}
	}
	var tag, sha string
	found := false
	for _, l := range lines {
		if tag, sha, found, err = kit.ArtifactPinFrom(raw, pins, l); found || err != nil {
			line = l
			break
		}
	}
	switch {
	case err != nil:
		return Unknown, kit.OneLine(err.Error()), "repair the " + line + " pin line"
	case found && strings.EqualFold(sha, digest):
		return Clean, name + " matches " + line + " " + tag, ""
	case found:
		return Failed, "pin drift: " + path + " is not the " + line + " " + tag + " pin",
			"install the pinned " + name + " " + tag + " (never a local build)"
	}
	tag, sha, found, err = kit.ArtifactPinFrom(raw, pins, name)
	switch {
	case err != nil:
		return Unknown, kit.OneLine(err.Error()), "repair the " + name + " pin line"
	case found && strings.EqualFold(sha, digest):
		return Clean, name + " matches the bare " + name + " " + tag + " pin", ""
	case found:
		return Unknown, "no " + name + " pin line for " + host + "; the bare line names another build", "pin " + line
	case pinnedElsewhere(pins, name):
		return Failed, "unsupported runtime: no " + name + " pin for " + host,
			"run the verifier on a pinned platform, or pin " + line
	}
	return Clean, name + " at " + path + " (not pinned)", ""
}

// pinnedNames are the artifacts of a pin file's whole lines.
func pinnedNames(pins string) (names []string) {
	raw, _ := os.ReadFile(filepath.Join(pins, kit.AssayVersionsFile))
	for line := range strings.SplitSeq(string(raw), "\n") {
		if f := strings.Fields(line); len(f) >= 3 && !strings.HasPrefix(f[0], "#") {
			names = append(names, f[0])
		}
	}
	return names
}

func pinnedElsewhere(pins, artifact string) bool {
	return slices.ContainsFunc(pinnedNames(pins), func(n string) bool {
		return strings.HasPrefix(n, artifact+"-") && !strings.HasSuffix(n, kit.SourcePinSuffix)
	})
}

var segments = regexp.MustCompile(`&&|\|\||[;|]`)

// instruments are the pinned programs that shell commands start with.
func instruments(root string, commands []string) (out []string) {
	pins := kit.NearestPinRoot(root)
	if pins == "" {
		return nil
	}
	pinned := pinnedNames(pins)
	for _, command := range commands {
		for _, seg := range segments.Split(command, -1) {
			f := strings.Fields(strings.Trim(strings.TrimSpace(seg), "`()"))
			for len(f) > 0 && strings.Contains(f[0], "=") {
				f = f[1:]
			}
			if len(f) == 0 {
				continue
			}
			name := filepath.Base(strings.Trim(f[0], "`()"))
			if slices.Contains(pinned, name) || pinnedElsewhere(pins, name) {
				out = append(out, name)
			}
		}
	}
	return distinct(out)
}

// Recheck refuses a run whose inputs changed since it was admitted.
func (w World) Recheck() error {
	_, err := w.recheck(nil)
	return err
}

// RecheckLanding also accepts newer desk-tools when main pins them.
func (w World) RecheckLanding(main MainPin) (*ToolUpgrade, error) {
	if main == nil {
		return nil, kit.Refused("a landing recheck needs a reader for the desk-tools pin on main")
	}
	return w.recheck(main)
}

func (w World) recheck(main MainPin) (*ToolUpgrade, error) {
	if w.Version != worldVersion || len(w.Inputs) == 0 {
		return nil, kit.Unverifiable("environment could-not-check: the prerequisite record is unreadable", nil)
	}
	var changed, unread []string
	var upgrade *ToolUpgrade
	var refused error
	for _, key := range kit.SortedKeys(w.Inputs) {
		want := w.Inputs[key]
		got, err := want, error(nil)
		name, isInstrument := strings.CutPrefix(key, worldInstrument)
		switch {
		case key == WorldSource:
			got, err = revision(w.Root)
		case key == WorldTool:
			got = kit.ReleaseTagOrDev()
			if got != want && main != nil {
				if upgrade, refused = main.accept(want, got); refused == nil {
					got = want
				}
			}
		case key == WorldRuntime:
			got = hostRuntime()
		case key == WorldCapability:
		case strings.HasPrefix(key, worldSibling):
			got, err = revision(w.Paths[key])
		case isInstrument:
			_, got, err = instrument(name)
			got = "sha256:" + got
		default:
			err = errors.New("unknown prerequisite key")
		}
		if err != nil {
			unread = append(unread, key+": "+kit.OneLine(err.Error()))
		} else if got != want {
			changed = append(changed, key)
		}
	}
	switch {
	case len(changed) == 1 && kit.IsUnverifiable(refused):
		return nil, kit.Unverifiable("environment could-not-check since admission: tool upgrade: "+kit.OneLine(refused.Error()), nil)
	case len(changed) > 0:
		why := ""
		if refused != nil {
			why = " (tool upgrade not accepted: " + kit.OneLine(refused.Error()) + ")"
		}
		return nil, kit.Refused("environment changed since admission: " + strings.Join(changed, ", ") +
			" — the run is invalid; re-admit it before landing" + why)
	case len(unread) > 0:
		return nil, kit.Unverifiable("environment could-not-check since admission: "+strings.Join(unread, "; "), nil)
	}
	return upgrade, nil
}

// ToolUpgrade is a desk-tools release that replaced the admitted one, and where main pins it.
type ToolUpgrade struct{ From, To, Pin string }

func (u ToolUpgrade) Trailer() string {
	return "Tool-Upgrade: " + u.From + " -> " + u.To + " (pin " + u.Pin + ")"
}

// MainPin reads the desk-tools release that main pins and names the place.
type MainPin func() (tag, source string, err error)

var stamped = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(\+[0-9A-Za-z.-]+)?$`)

func bareTag(tag string) string { return strings.TrimPrefix(tag, kit.DeskTools+"/") }

func releaseOf(tag string) (v [3]int, ok bool) {
	if !stamped.MatchString(bareTag(tag)) {
		return v, false
	}
	core, _, _ := strings.Cut(bareTag(tag), "+")
	v, err := kit.ParseVersion(core)
	return v, err == nil
}

func (main MainPin) accept(admitted, running string) (*ToolUpgrade, error) {
	from, okFrom := releaseOf(admitted)
	to, okTo := releaseOf(running)
	switch {
	case !okTo:
		return nil, kit.Refused("desk-tools " + running + " is not a stamped release")
	case !okFrom:
		return nil, kit.Refused("the admitted desk-tools " + admitted + " is not a stamped release")
	case slices.Compare(to[:], from[:]) <= 0:
		return nil, kit.Refused("desk-tools " + running + " is not newer than the admitted " + admitted)
	}
	tag, source, err := main()
	if err != nil {
		return nil, err
	}
	if bareTag(tag) != bareTag(running) {
		return nil, kit.Refused("desk-tools " + running + " is not the " + tag + " pinned at " + source)
	}
	return &ToolUpgrade{admitted, running, source}, nil
}

// ForgeMainPin reads the pin on a repository's main: in the pin file, else in the plugin's paired versions.
func ForgeMainPin(f forge.Forge, repo forge.Repo, slug, host string) MainPin {
	const paired = "plugins/assay/paired-versions.yaml"
	return func() (string, string, error) {
		none := "no desk-tools pin on main of " + slug
		read := func(file string) ([]byte, error) {
			on := file + " on main of " + slug
			if f == nil {
				return nil, kit.Unverifiable("cannot read "+on+": no forge", nil)
			}
			c, err := f.ReadFile(repo, forge.ReadFileInput{File: file, Ref: "main"})
			switch {
			case forge.NotFound(err):
				return nil, nil
			case err != nil:
				return nil, kit.Unverifiable("cannot read "+on, err)
			case c == nil || !c.Exists:
				return nil, nil
			case c.Kind != forge.FileRegular:
				return nil, kit.Unverifiable(on+" is not a regular file ("+c.Kind+")", nil)
			case c.Content == nil:
				return []byte{}, nil
			}
			return c.Content, nil
		}
		raw, err := read(kit.AssayVersionsFile)
		if err != nil {
			return "", "", err
		}
		if raw != nil {
			at := slug + "@main:" + kit.AssayVersionsFile
			for _, name := range append([]string{kit.DeskTools}, kit.DeskToolsPlatformArtifacts(host)...) {
				if tag, _, found, err := kit.ArtifactPinFrom(raw, at, name); err != nil {
					return "", "", err
				} else if found {
					return tag, at + " " + name, nil
				}
			}
			return "", "", kit.Refused(none + " (" + kit.AssayVersionsFile + " has no desk-tools line)")
		}
		if raw, err = read(paired); err != nil {
			return "", "", err
		} else if raw == nil {
			return "", "", kit.Refused(none)
		}
		at := slug + "@main:" + paired
		var v struct {
			DeskTools struct {
				Tag string `yaml:"tag"`
			} `yaml:"desk-tools"`
		}
		if err := yaml.Unmarshal(raw, &v); err != nil {
			return "", "", kit.Unverifiable("cannot parse "+at, err)
		}
		tag := strings.TrimSpace(v.DeskTools.Tag)
		if tag == "" {
			return "", "", kit.Refused(none + " (" + paired + " names no desk-tools tag)")
		}
		return tag, at + " desk-tools.tag", nil
	}
}

func hostRuntime() string { return runtime.GOOS + "-" + runtime.GOARCH }

func revision(dir string) (string, error) {
	if dir == "" {
		return "", errors.New("no checkout path")
	}
	cmd := exec.Command("git", "--no-replace-objects", "-C", dir, "rev-parse", "--verify", "HEAD^{commit}")
	cmd.Env = kit.IsolatedGitEnv()
	out, err := kit.OutputProcess(cmd)
	return strings.TrimSpace(string(out)), err
}

// instrument finds a program and digests it, or the program behind a cell's shim.
func instrument(name string) (path, digest string, err error) {
	path, err = exec.LookPath(name)
	if err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return path, "", err
	}
	target, shim, err := ShimTarget(string(raw))
	if !shim {
		return path, kit.Sha256Hex(raw), nil
	}
	if err != nil {
		return path, "", fmt.Errorf("%s is a cellctl shim whose binary cannot be resolved: %w", path, err)
	}
	fi, err := os.Stat(target)
	if err != nil {
		return path, "", fmt.Errorf("%s is a cellctl shim for %s: %w", path, target, err)
	}
	if !fi.Mode().IsRegular() {
		return path, "", fmt.Errorf("%s is a cellctl shim for %s, which is not a regular file", path, target)
	}
	if raw, err = os.ReadFile(target); err != nil {
		return path, "", fmt.Errorf("%s is a cellctl shim for %s: %w", path, target, err)
	}
	if _, nested, _ := ShimTarget(string(raw)); nested {
		return path, "", fmt.Errorf("%s is a cellctl shim for %s, which is itself a shim", path, target)
	}
	return target, kit.Sha256Hex(raw), nil
}

func short(rev string) string { return rev[:min(len(rev), 12)] }

func orBlank(s, other string) string {
	if strings.TrimSpace(s) == "" {
		return other
	}
	return s
}

func distinct(in []string) (out []string) {
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
