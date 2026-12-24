package kit

import (
	"cmp"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Manifest is a component.yaml: what a part of a deployment provides and what it needs to be active.
type Manifest struct {
	Path      string   `yaml:"-"`
	Component string   `yaml:"component"`
	Provides  []string `yaml:"provides"`
	Inject    struct {
		Required []manifestInjectKey `yaml:"required"`
		Optional []manifestInjectKey `yaml:"optional"`
	} `yaml:"inject"`
}

type manifestInjectKey struct { // its name shows in error messages
	Key string `yaml:"key"`
}

// FindManifests lists every component.yaml below root, and the nested checkouts it did not enter, relative to root.
func FindManifests(root string) (found, nested []string, err error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf("root %s is not a directory", root)
	}
	relative := func(path string) string {
		if rel, err := filepath.Rel(root, path); err == nil {
			return rel
		}
		return path
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return filepath.SkipDir
		case d.IsDir() && path != root:
			if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
				nested = append(nested, relative(path))
				return filepath.SkipDir
			}
		case !d.IsDir() && d.Name() == "component.yaml":
			found = append(found, relative(path))
		}
		return nil
	})
	if err != nil {
		err = fmt.Errorf("could not walk %s: %w", root, err)
	}
	return found, nested, err
}

// DiscoverManifests reads every component.yaml below root and says why it skipped any.
func DiscoverManifests(root string) (found []Manifest, skipped []string, err error) {
	skip := func(why string) { skipped = append(skipped, why) }
	paths, nested, err := FindManifests(root)
	for _, dir := range nested {
		skip(dir + ": nested checkout (carries .git), not this tree")
	}
	if err != nil {
		return nil, skipped, err
	}
	for _, rel := range paths {
		m, path := Manifest{Path: rel}, filepath.Join(root, rel)
		data, err := os.ReadFile(path)
		if err != nil {
			skip(path + ": unreadable: " + err.Error())
		} else if err := yaml.Unmarshal(data, &m); err != nil {
			skip(path + ": unparseable: " + OldNames(err, "into kit.Manifest", "into deskkit.componentManifest", "into kit.", "into deskkit.").Error())
		} else if strings.TrimSpace(m.Component) == "" {
			skip(path + ": carries no component: name")
		} else {
			found = append(found, m)
		}
	}
	slices.SortStableFunc(found, func(a, b Manifest) int {
		return cmp.Or(cmp.Compare(a.Component, b.Component), cmp.Compare(a.Path, b.Path))
	})
	kept := found[:0]
	for _, m := range found {
		if n := len(kept); n > 0 && kept[n-1].Component == m.Component {
			skip(m.Path + ": duplicate component id " + m.Component + " (kept " + kept[n-1].Path + ")")
			continue
		}
		kept = append(kept, m)
	}
	return kept, sorted(skipped), nil
}

// lack is the key a component is missing and why; an empty reason means the component is active.
type lack struct{ key, reason string }

// inactive resolves every component. Order matters: the reason a cycle gives depends on where it was entered.
func inactive(manifests []Manifest, cfg Config) map[string]lack {
	done, resolving := map[string]lack{}, map[string]bool{}
	var resolve func(m Manifest) lack
	missing := func(m Manifest) lack {
		for _, req := range m.Inject.Required {
			key := req.Key
			if name, ok := strings.CutPrefix(key, "assay.roster.ext."); ok {
				if why := cfg.Invalid[name]; why != "" {
					return lack{key, why}
				}
				continue
			}
			if key == "assay.roster.trust" {
				if !cfg.Configured() {
					return lack{key, "unset or malformed"}
				}
				continue
			}
			p := slices.IndexFunc(manifests, func(m Manifest) bool { return in(key, m.Provides...) })
			if p < 0 {
				return lack{key, "no provider declares " + key}
			}
			if l := resolve(manifests[p]); l.reason != "" {
				return lack{key, "provider " + manifests[p].Component + " is INACTIVE: " + l.reason}
			}
		}
		return lack{}
	}
	resolve = func(m Manifest) lack {
		if l, ok := done[m.Component]; ok {
			return l
		}
		if resolving[m.Component] {
			return lack{reason: "cycle among inject.required"}
		}
		resolving[m.Component] = true
		l := missing(m)
		delete(resolving, m.Component)
		done[m.Component] = l
		return l
	}
	for _, m := range manifests {
		resolve(m)
	}
	return done
}

// CheckVerbActivation refuses in a checkout whose desk-verb component lacks something it requires.
func CheckVerbActivation(w io.Writer) bool {
	wd, err := os.Getwd()
	if err != nil {
		return true
	}
	root, err := Toplevel(wd)
	if errors.Is(err, ErrNotRepository) {
		return true
	}
	if err != nil {
		fmt.Fprintf(w, "could-not-check: verb activation cannot be determined — the working tree's .git is not a usable repository: %v\n", err)
		return false
	}
	manifests, _, err := DiscoverManifests(root)
	i := slices.IndexFunc(manifests, func(m Manifest) bool { return in("assay.desk.verbs", m.Provides...) })
	if err != nil || i < 0 {
		return true
	}
	l := inactive(manifests, EffectiveConfig())[manifests[i].Component]
	if l.reason == "" {
		return true
	}
	fmt.Fprintf(w, "could-not-check: %s inactive — %s %s\n", manifests[i].Component, or(l.key, "(unresolved)"), l.reason)
	return false
}

var ErrNotRepository = errors.New("not a git repository")

// Toplevel is the root of the checkout around dir, found without running git.
func Toplevel(dir string) (string, error) {
	fail := func(err error) (string, error) { return "", fmt.Errorf("gitcore: toplevel %s: %w", dir, err) }
	at, err := filepath.Abs(dir)
	if err != nil {
		return fail(err)
	}
	for ; ; at = filepath.Dir(at) {
		gitDir := filepath.Join(at, ".git")
		info, err := os.Stat(gitDir)
		if err == nil {
			pointer := !info.IsDir()
			if pointer {
				if gitDir, err = GitdirPointer(gitDir); err != nil {
					return fail(err)
				}
			}
			valid, err := isGitDir(gitDir)
			switch {
			case err != nil:
				return fail(err)
			case valid:
				if real, err := filepath.EvalSymlinks(at); err == nil {
					return real, nil
				}
				return at, nil
			case pointer:
				return fail(errors.New("gitdir target is not a repository"))
			}
		} else if !os.IsNotExist(err) {
			return fail(err)
		}
		if at == filepath.Dir(at) {
			return "", fmt.Errorf("gitcore: toplevel %s: %w (or any parent up to /)", dir, ErrNotRepository)
		}
	}
}

// GitdirPointer reads the .git file of a linked worktree.
func GitdirPointer(file string) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(raw))
	target, ok := strings.CutPrefix(line, "gitdir: ")
	if !ok {
		return "", fmt.Errorf("unrecognised .git file %q", line)
	}
	return joinUnder(filepath.Dir(file), strings.TrimSpace(target)), nil
}

func joinUnder(dir, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(dir, p)
}

func isGitDir(dir string) (bool, error) {
	valid, err := isGitHead(filepath.Join(dir, "HEAD"))
	if err != nil || !valid {
		return false, err
	}
	common := dir
	raw, err := os.ReadFile(filepath.Join(dir, "commondir"))
	if err == nil {
		common = joinUnder(dir, strings.TrimSpace(string(raw)))
	} else if !os.IsNotExist(err) {
		return false, err
	}
	for _, name := range []string{"objects", "refs"} {
		info, err := os.Stat(filepath.Join(common, name))
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil || !info.IsDir() {
			return false, err
		}
	}
	return true, nil
}

func isGitHead(path string) (bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		return strings.HasPrefix(target, "refs/"), err
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 255))
	if err != nil {
		return false, err
	}
	if ref, ok := strings.CutPrefix(string(b), "ref:"); ok {
		return strings.HasPrefix(strings.TrimLeft(ref, " \t\r\n\v\f"), "refs/"), nil
	}
	if len(b) < 40 {
		return false, nil
	}
	_, err = hex.DecodeString(string(b[:40]))
	return err == nil, nil
}
