package board

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The files a recorded go build compiles, asked of `go list` in a clean copy of the commit: a read set that leaves one
// out is not to be trusted. No network, no toolchain download, no caller's setting reaches the go tool here.

const (
	maxTreeEntries   = 200000
	maxTreeListing   = 64 << 20
	maxTreeBytes     = 4 << 30
	maxLinkBytes     = 1 << 20
	maxExportedBytes = 8 << 30
	maxGoRuns        = 64
	maxGoOutput      = 64 << 20
	maxGoTime        = 2 * time.Minute
	maxGoTimeAll     = 10 * time.Minute
)

type goFloor struct {
	files []string
	why   string // it could not be told
}

type goTool struct{ GOROOT, GOMODCACHE, GOOS, GOARCH, CGO_ENABLED string }

// goFloors is one evaluation's use of the go tool, against its bounds.
type goFloors struct {
	git      *gitReader
	done     map[string]goFloor
	held     map[string]int64 // the size of each commit copied out
	exported int64
	runs     int
	spent    time.Duration
	started  time.Time
	tool     *goTool
	toolWhy  string
	scratch  string
}

func (f *goFloors) floor(commit string, g goRun) goFloor {
	key := commit + "\x00" + jsonEntry(seenGoRun, g)
	if hit, ok := f.done[key]; ok {
		return hit
	}
	f.started = time.Now()
	files, err := f.compute(commit, g)
	f.spent += time.Since(f.started)
	out := goFloor{files: files}
	if err != nil {
		out = goFloor{why: err.Error()}
	}
	f.done[key] = out
	return out
}

func (f *goFloors) compute(commit string, g goRun) ([]string, error) {
	plan, err := planFloor(g)
	if err != nil {
		return nil, err
	}
	if f.tool == nil && f.toolWhy == "" {
		if err := f.left(); err != nil {
			return nil, err
		}
		f.runs++
		if err := f.findTool(); err != nil {
			f.toolWhy = err.Error()
		}
	}
	if f.toolWhy != "" {
		return nil, errors.New(f.toolWhy)
	}
	if err := f.left(); err != nil {
		return nil, err
	}
	tree, err := f.export(commit)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tree)
	return f.list(tree, plan)
}

func (f *goFloors) left() error {
	if f.runs >= maxGoRuns {
		return fmt.Errorf("the evaluation has already run the floor's go tool %d times, its cap", maxGoRuns)
	}
	if f.spent+time.Since(f.started) >= maxGoTimeAll {
		return fmt.Errorf("the evaluation has already spent %s on compile-input floors, its cap", maxGoTimeAll)
	}
	return nil
}

// drop removes what the evaluation left on disk.
func (f *goFloors) drop() {
	if f.scratch != "" {
		os.RemoveAll(f.scratch)
	}
	f.scratch, f.tool, f.toolWhy = "", nil, ""
}

func (f *goFloors) export(commit string) (string, error) {
	room := min(int64(maxTreeBytes), maxExportedBytes-f.exported)
	if _, again := f.held[commit]; again {
		room = maxTreeBytes
	}
	if room <= 0 {
		return "", fmt.Errorf("the evaluation's exports already hold the cap of %d bytes", maxExportedBytes)
	}
	dir, size, err := f.git.export(commit, room)
	if _, again := f.held[commit]; !again {
		f.exported += size
		f.held[commit] = size
	}
	if err != nil {
		return "", fmt.Errorf("the witness tree could not be exported: %w", err)
	}
	return dir, nil
}

// sizes are the byte counts of blobs, none for any other object.
func (g *gitReader) sizes(ids []string) (map[string]int64, bool) {
	if len(ids) == 0 {
		return nil, true
	}
	cmd := g.command("cat-file", "--batch-check")
	cmd.Stdin = strings.NewReader(strings.Join(ids, "\n") + "\n")
	out, err := cmd.Output()
	sizes := map[string]int64{}
	for l := range strings.Lines(string(out)) {
		if f := strings.Fields(l); len(f) == 3 && f[1] == "blob" {
			sizes[f[0]], _ = strconv.ParseInt(f[2], 10, 64)
		}
	}
	return sizes, err == nil
}

// climbs is whether a path leaves the directory it starts from.
func climbs(p string) bool {
	return strings.ContainsAny(p, "\x00\\") || strings.HasPrefix(p, "/") || filepath.IsAbs(filepath.FromSlash(p)) ||
		slices.Contains(strings.Split(p, "/"), "..")
}

// exportable refuses a tree that this file system could not hold as it is.
func (t fileTree) exportable() (paths []string, err error) {
	folded, listed := map[string]string{}, 0
	for i, p := range sortedPaths(t) {
		if i == maxTreeEntries {
			return nil, fmt.Errorf("the tree has more than %d entries, over the export cap of %d", maxTreeEntries, maxTreeEntries)
		}
		if listed += len("100644 blob  \t\x00") + len(t[p].id) + len(p); listed > maxTreeListing {
			return nil, fmt.Errorf("the tree's listing holds more than %d bytes, over the export cap", maxTreeListing)
		}
	}
	for _, p := range sortedPaths(t) {
		mode := t[p].mode
		if mode == moduleFile {
			continue
		}
		if !in(mode, "100644", "100755", linkFile) {
			return nil, fmt.Errorf("%s has mode %s, which the export does not write", p, mode)
		}
		if climbs(p) || slices.ContainsFunc(strings.Split(p, "/"), func(c string) bool { return in(c, "", ".") || strings.EqualFold(c, ".git") }) {
			return nil, fmt.Errorf("%q is not a plain relative path inside the tree", p)
		}
		low := strings.ToLower(p)
		if other, dup := folded[low]; dup {
			return nil, fmt.Errorf("%s and %s name the same file on a case-insensitive file system", other, p)
		}
		folded[low] = p
		paths = append(paths, p)
	}
	for _, p := range paths {
		for d := path.Dir(strings.ToLower(p)); d != "."; d = path.Dir(d) {
			if other, file := folded[d]; file {
				return nil, fmt.Errorf("%s sits below %s, which is not a directory", p, other)
			}
		}
	}
	return paths, nil
}

// export writes a commit's files to a new directory and says how much they hold.
func (g *gitReader) export(commit string, room int64) (dir string, total int64, err error) {
	t, ok := g.treeAt(commit)
	if !ok {
		return "", 0, fmt.Errorf("the tree of %s could not be listed", commit)
	}
	paths, err := t.exportable()
	if err != nil {
		return "", 0, err
	}
	var ids []string
	for _, p := range paths {
		ids = append(ids, t[p].id)
	}
	sizes, ok := g.sizes(ids)
	if !ok {
		return "", 0, errors.New("git cat-file --batch-check failed")
	}
	links := int64(0)
	for _, p := range paths {
		size, blob := sizes[t[p].id]
		if !blob {
			return "", 0, fmt.Errorf("%s (%s) is not a readable blob", p, t[p].id)
		}
		if total += size; total > room {
			return "", 0, fmt.Errorf("the tree holds more than the export cap of %d bytes", room)
		}
		if t[p].mode == linkFile {
			if links += size; links > maxLinkBytes {
				return "", 0, fmt.Errorf("the tree's link targets hold more than the export cap of %d bytes", maxLinkBytes)
			}
		}
	}
	isLink := func(p string) bool { return t[p].mode == linkFile }
	for _, p := range paths {
		if !isLink(p) {
			continue
		}
		if _, target, err := g.object(t[p].id); err != nil {
			return "", 0, err
		} else if len(target) == 0 || climbs(string(target)) {
			return "", 0, fmt.Errorf("%s is a symbolic link whose target is absolute or climbs with ..", p)
		}
	}
	if dir, err = os.MkdirTemp("", "readset-floor-"); err != nil {
		return "", 0, err
	}
	// Links last, so that no file is written through one.
	slices.SortStableFunc(paths, func(a, b string) int { return map[bool]int{true: 1}[isLink(a)] - map[bool]int{true: 1}[isLink(b)] })
	for _, p := range paths {
		if err = g.writeOut(dir, p, t[p]); err != nil {
			os.RemoveAll(dir)
			return "", total, err
		}
	}
	return dir, total, nil
}

func (g *gitReader) writeOut(dir, p string, e treeEntry) error {
	_, data, err := g.object(e.id)
	if err != nil {
		return err
	}
	dst := filepath.Join(dir, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if e.mode == linkFile {
		return os.Symlink(string(data), dst)
	}
	perm := os.FileMode(0o644)
	if e.mode == "100755" {
		perm = 0o755
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

// The go tool's flags: those that take a value, those the floor can leave out, and the three it repeats.
var (
	goValueFlags = strings.Fields("-C -tags -run -skip -count -timeout -bench -benchtime -cpu -parallel -o -p -ldflags -gcflags -asmflags " +
		"-gccgoflags -mod -pkgdir -toolexec -coverpkg -covermode -coverprofile -exec -installsuffix -buildmode -compiler -pgo -cpuprofile " +
		"-memprofile -blockprofile -mutexprofile -trace -outputdir -fuzz -fuzztime -shuffle -vet -f -reuse -modfile -overlay")
	harmlessFlags = strings.Fields("-v -x -n -a -work -count -run -skip -timeout -short -failfast -json -bench -benchtime -benchmem " +
		"-cpu -parallel -p -shuffle -fullpath -trimpath -buildvcs -cover -covermode -vet -deps -test -f")
	repeatedFlags = strings.Fields("-tags -mod -race")
	goTagsRe      = regexp.MustCompile(`^[A-Za-z0-9_.,-]*$`)
	goFlagRe      = regexp.MustCompile(`^-[A-Za-z][A-Za-z0-9_.-]*$`)
	goPlatformRe  = regexp.MustCompile(`^[a-z0-9]+$`)
)

// floorPlan is the `go list` that names what a recorded run compiles.
type floorPlan struct {
	run       goRun
	dir       string // from the root of the tree
	tags, mod string
	race      bool
	pkgs      []string
}

func (p *floorPlan) args() []string {
	args := []string{"list", "-deps", "-test", "-json"}
	if p.mod != "" {
		args = append(args, "-mod="+p.mod)
	}
	if p.tags != "" {
		args = append(args, "-tags="+p.tags)
	}
	if p.race {
		args = append(args, "-race")
	}
	return append(args, p.pkgs...)
}

func goFlag(word string) (name, val string, joined, ok bool) {
	name, val, joined = strings.Cut(word, "=")
	name = strings.TrimPrefix(strings.TrimPrefix(name, "-"), "-")
	return "-" + name, val, joined, strings.HasPrefix(word, "-") && name != "" && name[0] != '-'
}

func (p *floorPlan) flag(name, val string, given bool) error {
	switch {
	case slices.Contains(harmlessFlags, name):
	case !goFlagRe.MatchString(name):
		return errors.New("the recorded go invocation carries a flag the floor cannot read, so it does not reproduce it")
	case !slices.Contains(repeatedFlags, name):
		return errors.New("the recorded go invocation uses " + name + ", which the floor does not reproduce")
	case name == "-tags" && !goTagsRe.MatchString(val):
		return errors.New("the recorded -tags value is not a comma-separated list of names, so the floor does not reproduce it")
	case name == "-tags":
		p.tags = val
	case name == "-mod" && !in(val, "readonly", "vendor"):
		return errors.New("the recorded -mod value is not readonly or vendor, so the floor does not reproduce it")
	case name == "-mod":
		p.mod = val
	default:
		p.race = true
		if given {
			on, err := strconv.ParseBool(val)
			if err != nil {
				return errors.New("the recorded -race value is not a boolean")
			}
			p.race = on
		}
	}
	return nil
}

func goPackage(a string) bool {
	return a != "" && a[0] != '-' && !strings.ContainsAny(a, "@:") && !climbs(a)
}

func planFloor(g goRun) (p floorPlan, err error) {
	p = floorPlan{run: g, dir: path.Clean("./" + filepath.ToSlash(g.Dir))}
	switch {
	case climbs(g.Dir):
		return p, errors.New("the recorded working directory is outside the tree")
	case !in(g.GOWORK, "", "off"):
		return p, errors.New("the recorded go invocation set GOWORK to a path, which the floor does not reproduce")
	case g.GOOS != "" && !goPlatformRe.MatchString(g.GOOS) || g.GOARCH != "" && !goPlatformRe.MatchString(g.GOARCH):
		return p, errors.New("the recorded GOOS or GOARCH is not a platform name")
	case !in(g.CGO, "", "0", "1"):
		return p, errors.New("the recorded CGO_ENABLED is not 0 or 1")
	}
	for _, w := range strings.Fields(g.GOFLAGS) {
		name, val, joined, ok := goFlag(w)
		if !ok {
			return p, errors.New("the recorded GOFLAGS carries a word that is not a flag, so the floor does not reproduce it")
		}
		if slices.Contains(goValueFlags, name) && !joined {
			return p, errors.New("the recorded GOFLAGS carries " + name + " without a value")
		}
		if err := p.flag(name, val, joined); err != nil {
			return p, fmt.Errorf("GOFLAGS: %w", err)
		}
	}
	args := g.Args[min(1, len(g.Args)):]
	if len(args) > 0 {
		if name, val, joined, ok := goFlag(args[0]); ok && name == "-C" {
			if args = args[1:]; !joined {
				if len(args) == 0 {
					return p, errors.New("the recorded -C has no directory")
				}
				val, args = args[0], args[1:]
			}
			if climbs(val) {
				return p, errors.New("the recorded -C directory is absolute or climbs with .., which the floor does not reproduce")
			}
			p.dir = path.Join(p.dir, filepath.ToSlash(val))
		}
	}
	if len(args) == 0 {
		return p, errors.New("the recorded go invocation names no subcommand")
	}
	verb := args[0]
	for args = args[1:]; len(args) > 0 && !in(args[0], "-args", "--"); {
		arg := args[0]
		args = args[1:]
		if !strings.HasPrefix(arg, "-") {
			if !goPackage(arg) {
				return p, errors.New("a recorded package argument is absolute, climbs with .. or names a version, which the floor does not reproduce")
			}
			p.pkgs = append(p.pkgs, arg)
			if verb != "run" {
				continue
			}
			for strings.HasSuffix(arg, ".go") && len(args) > 0 && strings.HasSuffix(args[0], ".go") && goPackage(args[0]) {
				p.pkgs, args = append(p.pkgs, args[0]), args[1:]
			}
			break
		}
		name, val, joined, ok := goFlag(arg)
		if !ok {
			name = ""
		}
		known := slices.Contains(harmlessFlags, name) || slices.Contains(repeatedFlags, name)
		if known && !joined && slices.Contains(goValueFlags, name) {
			if len(args) == 0 {
				return p, errors.New("the recorded " + name + " has no value")
			}
			val, joined, args = args[0], true, args[1:]
		}
		if err := p.flag(name, val, joined); err != nil {
			return p, err
		}
	}
	return p, nil
}

// boundedOutput keeps what a command writes up to a cap, and stops the command past it when stop is given.
type boundedOutput struct {
	bytes.Buffer
	max  int
	over bool
	stop func()
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	room := b.max - b.Len()
	if len(p) <= room {
		return b.Buffer.Write(p)
	}
	b.over = true
	if b.stop != nil {
		b.stop()
		return 0, errors.New("output over the cap")
	}
	b.Buffer.Write(p[:room])
	return len(p), nil
}

// runGo runs the go tool with env and nothing else.
func runGo(dir string, env []string, args ...string) (out *boundedOutput, said string, timedOut bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), maxGoTime)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = dir, env, 5*time.Second
	out = &boundedOutput{max: maxGoOutput, stop: cancel}
	errs := &boundedOutput{max: 64 << 10}
	cmd.Stdout, cmd.Stderr = out, errs
	err = cmd.Run()
	return out, firstLine(errs.String()), !out.over && ctx.Err() != nil, err
}

func (f *goFloors) findTool() error {
	scratch, err := os.MkdirTemp("", "readset-floor-env-")
	f.scratch = scratch
	for _, d := range []string{"home", "tmp", "gopath", "cache"} {
		if err == nil {
			err = os.Mkdir(filepath.Join(scratch, d), 0o700)
		}
	}
	if err != nil {
		return fmt.Errorf("the floor's scratch directory could not be made: %w", err)
	}
	env := []string{"GOTOOLCHAIN=local", "GOFLAGS=", "GOWORK=off", "GO111MODULE=on"}
	for _, name := range strings.Fields("PATH HOME USERPROFILE APPDATA LOCALAPPDATA XDG_CONFIG_HOME XDG_CACHE_HOME GOENV GOROOT GOPATH " +
		"GOMODCACHE GOOS GOARCH CGO_ENABLED CC SYSTEMROOT TMPDIR") {
		if val, set := os.LookupEnv(name); set {
			env = append(env, name+"="+val)
		}
	}
	out, _, _, err := runGo(filepath.Join(scratch, "home"), env, "env", "-json", "GOROOT", "GOMODCACHE", "GOOS", "GOARCH", "CGO_ENABLED")
	if out.over {
		err = fmt.Errorf("it wrote more than the cap of %d bytes", maxGoOutput)
	}
	if err != nil {
		return errors.New("the evaluator's go tool could not be read (go env failed: " + firstLine(err.Error()) + ")")
	}
	var t goTool
	if err := json.Unmarshal(out.Bytes(), &t); err != nil || !filepath.IsAbs(t.GOROOT) || !filepath.IsAbs(t.GOMODCACHE) {
		return errors.New("the evaluator's go tool could not be read (go env gave no absolute GOROOT and GOMODCACHE)")
	}
	f.tool = &t
	return nil
}

func (f *goFloors) env(g goRun) []string {
	t, own := f.tool, func(d string) string { return filepath.Join(f.scratch, d) }
	or := func(a, b string) string {
		if a != "" {
			return a
		}
		return b
	}
	env := []string{"PATH=" + filepath.Join(t.GOROOT, "bin"), "HOME=" + own("home"), "TMPDIR=" + own("tmp"), "GOROOT=" + t.GOROOT,
		"GOPATH=" + own("gopath"), "GOMODCACHE=" + t.GOMODCACHE, "GOCACHE=" + own("cache"), "GOENV=off", "GOFLAGS=", "GO111MODULE=on",
		"GOTOOLCHAIN=local", "GOEXPERIMENT=", "GOPROXY=off", "GOSUMDB=off", "GOVCS=*:off", "GOPRIVATE=", "GONOPROXY=", "GONOSUMDB=", "GOINSECURE=",
		"GOOS=" + or(g.GOOS, t.GOOS), "GOARCH=" + or(g.GOARCH, t.GOARCH), "CGO_ENABLED=" + or(g.CGO, t.CGO_ENABLED)}
	if g.GOWORK == "off" {
		env = append(env, "GOWORK=off")
	}
	if runtime.GOOS == "windows" {
		env = append(env, "SYSTEMROOT="+os.Getenv("SYSTEMROOT"), "TEMP="+own("tmp"), "TMP="+own("tmp"), "USERPROFILE="+own("home"))
	}
	return env
}

// ask runs the go tool in the tree and tells a failure without the tree's own path.
func (f *goFloors) ask(tree, dir string, env []string, what string, args ...string) ([]byte, error) {
	if err := f.left(); err != nil {
		return nil, err
	}
	f.runs++
	out, said, timedOut, err := runGo(dir, env, args...)
	switch {
	case out.over:
		return nil, fmt.Errorf("%s wrote more than the cap of %d bytes", what, maxGoOutput)
	case timedOut:
		return nil, errors.New(what + " did not finish within " + maxGoTime.String())
	case err != nil && said == "":
		said = err.Error()
	}
	if err != nil {
		return nil, errors.New(what + " failed: " + strings.ReplaceAll(said, tree, "."))
	}
	return out.Bytes(), nil
}

// goListed is a package as `go list -json` tells it.
type goListed struct {
	ImportPath, Dir                                                        string
	Standard, Incomplete                                                   bool
	Error                                                                  *struct{ Err string }
	DepsErrors                                                             []struct{ Err string }
	GoFiles, CgoFiles, CFiles, CXXFiles, MFiles, HFiles, FFiles, SFiles    []string
	SwigFiles, SwigCXXFiles, SysoFiles, IgnoredGoFiles, IgnoredOtherFiles  []string
	TestGoFiles, XTestGoFiles, EmbedFiles, TestEmbedFiles, XTestEmbedFiles []string
	Module                                                                 *struct {
		GoMod string
		Main  bool
	}
}

// goPlace is a directory under its given and its real name.
type goPlace []string

func placed(dir string) goPlace {
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		return goPlace{dir, real}
	}
	return goPlace{dir}
}

func (p goPlace) holds(file string) (rel string, ok bool) {
	for _, dir := range p {
		if rel, err := filepath.Rel(dir, file); err == nil && filepath.IsLocal(rel) {
			return filepath.ToSlash(rel), true
		}
	}
	return "", false
}

func (f *goFloors) list(tree string, plan floorPlan) (files []string, err error) {
	roots, own, cache := placed(tree), placed(f.scratch), placed(f.tool.GOMODCACHE)
	dir := filepath.Join(tree, filepath.FromSlash(plan.dir))
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, errors.New("the recorded working directory is not in the witness tree")
	}
	if _, ok := roots.holds(real); !ok {
		return nil, errors.New("the recorded working directory is outside the tree")
	}
	missing := ""
	add := func(file string) bool {
		rel, ok := roots.holds(file)
		if !ok {
			return false
		}
		if _, err := os.Lstat(file); err != nil && missing == "" {
			missing = rel
		}
		addOnce(&files, rel)
		return true
	}
	addThere := func(file string) {
		if _, err := os.Lstat(file); err == nil {
			add(file)
		}
	}
	env := f.env(plan.run)
	if plan.run.GOWORK != "off" {
		out, err := f.ask(tree, dir, env, "go env GOWORK", "env", "GOWORK")
		if err != nil {
			return nil, err
		}
		if work := strings.TrimSpace(string(out)); !in(work, "", "off") {
			if !add(work) {
				return nil, errors.New("the run would use a go.work outside the witness tree")
			}
			addThere(work + ".sum")
		}
	}
	out, err := f.ask(tree, dir, env, "go list", plan.args()...)
	if err != nil {
		return nil, err
	}
	sources := 0
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p goListed
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go list output could not be read: %w", err)
		}
		if p.Error != nil || p.Incomplete || len(p.DepsErrors) > 0 {
			return nil, errors.New("go list reported package " + p.ImportPath + " incomplete, so the floor would be partial")
		}
		if p.Module != nil && p.Module.GoMod != "" {
			if add(p.Module.GoMod) {
				addThere(filepath.Join(filepath.Dir(p.Module.GoMod), "go.sum"))
			} else if p.Module.Main {
				return nil, errors.New("the run's main module is outside the witness tree")
			}
		}
		if _, ok := roots.holds(p.Dir); !ok {
			if _, cached := cache.holds(p.Dir); p.Standard || cached && p.Module != nil && !p.Module.Main {
				continue
			}
			return nil, errors.New("package " + p.ImportPath + " compiles from outside the witness tree, so the floor would be partial")
		}
		for _, name := range slices.Concat(p.GoFiles, p.CgoFiles, p.CFiles, p.CXXFiles, p.MFiles, p.HFiles, p.FFiles, p.SFiles, p.SwigFiles,
			p.SwigCXXFiles, p.SysoFiles, p.IgnoredGoFiles, p.IgnoredOtherFiles, p.TestGoFiles, p.XTestGoFiles, p.EmbedFiles, p.TestEmbedFiles, p.XTestEmbedFiles) {
			if !filepath.IsAbs(name) {
				name = filepath.Join(p.Dir, name)
			} else if _, generated := own.holds(name); generated {
				continue
			} else if _, ok := roots.holds(name); !ok {
				return nil, errors.New("package " + p.ImportPath + " compiles a file from outside the witness tree, so the floor would be partial")
			}
			if add(name) {
				sources++
			}
		}
	}
	if sources == 0 {
		return nil, errors.New("go list named no file of the witness tree, so the floor would be empty")
	}
	if missing != "" {
		return nil, errors.New("go list named " + missing + ", which the witness tree does not hold")
	}
	return files, nil
}
