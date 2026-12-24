package release

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	MigrationsDir = "migrations"

	envStatusgen = "STATUSGEN_BIN"
)

// Migration is one file under migrations/: what to do to a tree between two versions, and why.
type Migration struct {
	ID    string `yaml:"id"`
	From  string `yaml:"from"`
	To    string `yaml:"to"`
	Apply []Step `yaml:"apply"`
	Notes string `yaml:"-"`
	path  string
}

// Step is exactly one of its two operations.
type Step struct {
	EnsureLine     *EnsureLine     `yaml:"ensure-line"`
	StatusgenRegen *StatusgenRegen `yaml:"statusgen-regen"`
}

type EnsureLine struct {
	File string `yaml:"file"`
	Text string `yaml:"text"`
}

type StatusgenRegen struct {
	Verb string   `yaml:"verb"`
	Args []string `yaml:"args"`
}

// oldTypes gives YAML errors the package name operators have always seen in them.
func oldTypes(err error) error {
	return errors.New(strings.ReplaceAll(err.Error(), "into release.", "into deskkit."))
}

// parseVersion reads vX.Y.Z, with or without a component before a slash.
func parseVersion(tag string) (v [3]int, err error) {
	bare := tag
	if _, after, ok := strings.Cut(tag, "/"); ok {
		bare = after
	}
	digits, ok := strings.CutPrefix(bare, "v")
	if !ok {
		return v, fmt.Errorf("version %q must start with v", tag)
	}
	parts := strings.Split(digits, ".")
	if len(parts) != 3 {
		return v, fmt.Errorf("version %q is not vX.Y.Z", tag)
	}
	for i, p := range parts {
		if len(p) > 1 && p[0] == '0' {
			return v, fmt.Errorf("version %q has a leading zero in %q", tag, p)
		}
		if v[i], err = strconv.Atoi(p); err != nil || v[i] < 0 {
			return v, fmt.Errorf("version %q has a non-numeric field %q", tag, p)
		}
	}
	return v, nil
}

func LoadMigrations(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, kit.Unverifiable("cannot read migrations dir "+dir, err)
	}
	var out []Migration
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		m, err := parseMigration(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b Migration) int { return cmp.Or(cmp.Compare(a.ID, b.ID), cmp.Compare(a.path, b.path)) })
	return out, nil
}

func parseMigration(path string) (Migration, error) {
	fail := func(before, after string, cause error) (Migration, error) {
		return Migration{}, kit.Unverifiable(before+path+after, cause)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fail("cannot read migration ", "", err)
	}
	first, rest, _ := strings.Cut(string(raw), "\n")
	if strings.TrimSuffix(first, "\r") != "---" || len(raw) == len(first) {
		return fail("migration ", " has no `---` frontmatter", nil)
	}
	front, body, closed := strings.Cut(rest, "\n---")
	if !closed {
		return fail("migration ", " frontmatter is not closed with `---`", nil)
	}
	_, body, _ = strings.Cut(body, "\n")
	m := Migration{path: path}
	if err := yaml.Unmarshal([]byte(front), &m); err != nil {
		err = oldTypes(err)
		return fail("cannot parse migration frontmatter ", ": "+err.Error(), err)
	}
	m.Notes = strings.TrimSpace(body)
	if m.ID == "" {
		return fail("migration ", " has no id", nil)
	}
	if _, err := parseVersion(m.From); err != nil {
		return fail("migration ", " bad from-version: "+err.Error(), err)
	}
	if _, err := parseVersion(m.To); err != nil {
		return fail("migration ", " bad to-version: "+err.Error(), err)
	}
	if m.Notes == "" {
		return fail("migration ", " has no human-readable `what changed` body", nil)
	}
	for i, s := range m.Apply {
		line, regen := s.EnsureLine, s.StatusgenRegen
		switch {
		case (line == nil) == (regen == nil):
			return fail("migration ", fmt.Sprintf(" apply step %d names no known op, or names more than one (want exactly one of ensure-line, statusgen-regen)", i+1), nil)
		case line != nil && (line.File == "" || line.Text == ""):
			return fail("migration ", fmt.Sprintf(" ensure-line step %d needs both file and text", i+1), nil)
		case regen != nil && regen.Verb == "":
			return fail("migration ", fmt.Sprintf(" statusgen-regen step %d needs a verb", i+1), nil)
		}
	}
	return m, nil
}

// SelectMigrations keeps the ones that lie whole within [from, to].
func SelectMigrations(all []Migration, from, to string) ([]Migration, error) {
	lo, err := parseVersion(from)
	if err != nil {
		return nil, kit.Unverifiable("bad --from: "+err.Error(), err)
	}
	hi, err := parseVersion(to)
	if err != nil {
		return nil, kit.Unverifiable("bad --to: "+err.Error(), err)
	}
	if slices.Compare(lo[:], hi[:]) > 0 {
		return nil, kit.Refusedf("--from %s is higher than --to %s", from, to)
	}
	var out []Migration
	for _, m := range all {
		mf, _ := parseVersion(m.From)
		mt, _ := parseVersion(m.To)
		if slices.Compare(mf[:], lo[:]) >= 0 && slices.Compare(mt[:], hi[:]) <= 0 {
			out = append(out, m)
		}
	}
	return out, nil
}

// Action is one thing a migration did, or would do.
type Action struct{ Migration, Desc string }

func RunMigrations(root string, selected []Migration, dryRun bool) (actions []Action, err error) {
	for _, m := range selected {
		for _, s := range m.Apply {
			run := m.ensureLine
			if s.StatusgenRegen != nil {
				run = m.regenerate
			}
			desc, err := run(root, s, dryRun)
			if err != nil {
				return actions, err
			}
			actions = append(actions, Action{m.ID, desc})
		}
	}
	return actions, nil
}

func (m Migration) ensureLine(root string, s Step, dryRun bool) (string, error) {
	file, text := s.EnsureLine.File, s.EnsureLine.Text
	path, err := insideRoot(root, file)
	if err != nil {
		return "", kit.Refused("migration " + m.ID + " ensure-line file escapes root: " + file)
	}
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", kit.Unverifiable("cannot read "+path, err)
	}
	if err == nil && slices.Contains(strings.Split(string(old), "\n"), text) {
		return fmt.Sprintf("ensure-line %s already has %q (no-op)", file, text), nil
	}
	desc := fmt.Sprintf("ensure-line append %q to %s", text, file)
	if dryRun {
		return "WOULD " + desc, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", kit.Unverifiable("cannot create dir for "+path, err)
	}
	if len(old) > 0 && !bytes.HasSuffix(old, []byte("\n")) {
		old = append(old, '\n')
	}
	if err := os.WriteFile(path, append(old, text+"\n"...), 0o644); err != nil {
		return "", kit.Unverifiable("cannot write "+path, err)
	}
	return desc, nil
}

// insideRoot refuses a file that leaves root by its name or through a symlink.
func insideRoot(root, file string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	path := filepath.Join(abs, file)
	realRoot, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	real, tail := "", ""
	for at := path; ; at = filepath.Dir(at) {
		if real, err = filepath.EvalSymlinks(at); err == nil {
			real = filepath.Join(real, tail)
			break
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		tail = filepath.Join(filepath.Base(at), tail)
	}
	if !kit.PathInside(path, abs) || !kit.PathInside(real, realRoot) {
		return "", errors.New("path escapes root")
	}
	return path, nil
}

func (m Migration) regenerate(root string, s Step, dryRun bool) (string, error) {
	verb, args := s.StatusgenRegen.Verb, s.StatusgenRegen.Args
	if verb != "migrate" {
		return "", kit.Refusedf("migration %s statusgen-regen names unknown verb %q (known: migrate)", m.ID, verb)
	}
	target := "(none)"
	if len(args) > 0 {
		target = args[0]
	}
	if target != "brief-v1-to-v2" && target != "gitlab-anchors" {
		return "", kit.Refusedf("migration %s statusgen-regen verb %q names unknown target %q (known: brief-v1-to-v2, gitlab-anchors)", m.ID, verb, target)
	}
	bin, err := statusgen()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", kit.Unverifiable("cannot resolve migration root: "+root, err)
	}
	argv := append(append([]string{verb}, args...), "--root", abs)
	if dryRun {
		argv = append(argv, "--dry-run")
	}
	raw, err := exec.Command(bin, argv...).CombinedOutput()
	out := strings.TrimSpace(string(raw))
	if err != nil {
		msg := fmt.Sprintf("migration %s statusgen-regen: %s %s failed: %v\n%s", m.ID, bin, strings.Join(argv, " "), err, out)
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == kit.ExitRefused {
			return "", kit.Refused(msg)
		}
		return "", kit.Unverifiable(msg, err)
	}
	what := "statusgen-regen (" + verb + " " + strings.Join(args, " ") + ")"
	if dryRun {
		return "WOULD " + what + ":\n" + out, nil
	}
	return what + " — " + out, nil
}

func statusgen() (string, error) {
	if bin := strings.TrimSpace(os.Getenv(envStatusgen)); bin != "" {
		path, err := exec.LookPath(bin)
		if err != nil {
			return "", kit.Unverifiable(envStatusgen+"="+bin+" is not an executable", err)
		}
		return path, nil
	}
	path, err := exec.LookPath("statusgen")
	if err != nil {
		return "", kit.Unverifiable("statusgen is not on PATH — install the pinned release (see tools/statusgen/README.md) or set "+
			envStatusgen+"; a statusgen-regen migration op cannot run without it", err)
	}
	return path, nil
}
