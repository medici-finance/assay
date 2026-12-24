package readercaps

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func requirementsOf(raw []byte) (Requirements, error) {
	none := Require([]Operation{}...)
	first, _, _ := strings.Cut(string(raw), "\n")
	if strings.TrimSpace(first) != "---" {
		return none, nil
	}
	block, _, err := briefdoc.Split(string(raw))
	if err != nil {
		return none, fmt.Errorf("unreadable requirements frontmatter: %w", err)
	}
	fields, err := briefdoc.ParseMapping(block)
	if err != nil {
		return none, err
	}
	value, ok := fields["reader-requirements"]
	if !ok {
		return none, nil
	}
	if _, err := briefdoc.ParseFields(block); err != nil {
		return none, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return none, err
	}
	return DecodeRequirements(encoded)
}

// Check says whether reader may read this record.
func Check(raw []byte, reader Advertisement) Result {
	need, err := requirementsOf(raw)
	if err != nil {
		return couldNotCheck(err)
	}
	return Assess(need, reader)
}

// errStop carries the first record that reader may not read out of a walk.
type errStop struct{ Result }

func (e errStop) Error() string { return e.Reason }

// CheckTree looks at every stream README and brief below roots and stops at the first that reader may not read.
func CheckTree(roots []string, reader Advertisement) Result {
	for _, root := range roots {
		for _, base := range []string{"streams", "archive"} {
			dir := filepath.Join(root, "docs", base)
			info, err := os.Lstat(dir)
			if os.IsNotExist(err) {
				continue
			}
			if err == nil && !info.IsDir() {
				err = errors.New("requirements directory is not a regular directory: " + dir)
			}
			if err == nil {
				err = filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
					if err != nil {
						return err
					}
					return checkEntry(dir, path, e, reader)
				})
			}
			if stop := (errStop{}); errors.As(err, &stop) {
				return stop.Result
			} else if err != nil {
				return couldNotCheck(err)
			}
		}
	}
	return Result{State: Supported}
}

func checkEntry(dir, path string, e fs.DirEntry, reader Advertisement) error {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return err
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	done := len(parts) == 2 && parts[1] == "done"
	readme := len(parts) == 2 && parts[1] == "README.md"
	brief := strings.HasPrefix(e.Name(), "brief-") && strings.HasSuffix(e.Name(), ".md")
	record := readme || len(parts) == 2 && brief || len(parts) == 3 && parts[1] == "done" && brief
	switch {
	case e.Type()&os.ModeSymlink != 0:
		if done || record {
			return fmt.Errorf("cannot establish requirements through symlink: %s", path)
		}
		return nil
	case e.IsDir() && len(parts) > 1 && !done:
		return fs.SkipDir
	case e.IsDir() || !record:
		return nil
	}
	register := readme && briefdoc.ReservedRegisterNames[parts[0]]
	if register && !e.Type().IsRegular() {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if register || readme && e.Type().IsRegular() && isRegisterIndex(raw) {
		return nil
	}
	if r := Check(raw, reader); r.State != Supported {
		return errStop{Result{r.State, Diagnostic(path + ": " + r.Reason)}}
	}
	return nil
}

// isRegisterIndex reports a README that says it is a register and has no stream's frontmatter.
func isRegisterIndex(raw []byte) bool {
	if !briefdoc.RegisterDeclaration.Match(raw) {
		return false
	}
	block, _, err := briefdoc.Split(string(raw))
	var stream struct {
		Stream, Status, Priority, Track, External, Serves, Theme, Owner, Repo, Board, Spec string
		Issues                                                                             []int
		Tiering                                                                            *string
		MaxConcurrent                                                                      *int `yaml:"max-concurrent"`
		Traced                                                                             *bool
	}
	return err != nil || yaml.Unmarshal([]byte(block), &stream) != nil
}

// ReadRecord reads the record name below root for reader, through no symlink and never outside root.
func ReadRecord(root, name string, reader Advertisement) ([]byte, Result) {
	refuse := func(format string, a ...any) ([]byte, Result) { return nil, couldNotCheck(fmt.Errorf(format, a...)) }
	clean := filepath.Clean(filepath.FromSlash(name))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return refuse("named record path escapes its admitted root")
	}
	if root == "" {
		root = "."
	}
	rootInfo, err := os.Lstat(root)
	if err != nil {
		return refuse("%w", err)
	}
	if !rootInfo.IsDir() {
		return refuse("admitted record root is not a regular directory: %s", root)
	}
	current, info := root, rootInfo
	parts := strings.Split(clean, "/")
	for i, part := range parts {
		current = filepath.Join(current, part)
		if info, err = os.Lstat(current); err != nil {
			return refuse("%w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return refuse("cannot admit named record through symlink: %s", current)
		}
		if i < len(parts)-1 && !info.IsDir() {
			return refuse("named record parent is not a directory: %s", current)
		}
	}
	if !info.Mode().IsRegular() {
		return refuse("named record is not a regular file: %s", current)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return refuse("%w", err)
	}
	defer dir.Close()
	if opened, err := dir.Stat("."); err != nil || !os.SameFile(rootInfo, opened) {
		return refuse("admitted record root changed while opening")
	}
	file, err := dir.Open(clean)
	if err != nil {
		return refuse("%w", err)
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return refuse("named record changed while opening: %s", current)
	}
	raw, err := io.ReadAll(file)
	if err != nil {
		return refuse("%w", err)
	}
	r := Check(raw, reader)
	if r.State != Supported {
		r.Reason, raw = Diagnostic(current+": "+r.Reason), nil
	}
	return raw, r
}

// ForTool is what this release of a desk command can read.
func ForTool(tool string) Advertisement {
	schemas := briefdoc.SchemaVersions()
	if kit.BelowV1(kit.ReleaseTagOrDev()) {
		schemas = []string{"brief-v1"}
	}
	return NewAdvertisement(tool, kit.ReleaseTagOrDev(), Operation{"syntax", schemas, []string{}},
		Operation{"preflight", []string{requirementsSchema}, []string{"required-semantics-v1"}})
}

// RefuseTree ends a desk command that is too old for a tree it was pointed at with --root, or for this one.
func RefuseTree(tool string, args []string, w io.Writer) error {
	roots := kit.RootsFromArgs(args)
	if r := CheckTree(roots, ForTool(tool)); r.State != Supported {
		fmt.Fprintf(w, "%s: reader capabilities: %s\n", tool, r.Reason)
		if r.State == Unsupported {
			return kit.Exit(kit.ExitRefused)
		}
		return kit.Exit(kit.ExitUnverifiable)
	}
	if version := kit.ReleaseTagOrDev(); kit.BelowV1(version) && slices.ContainsFunc(roots, hasBriefV2) {
		fmt.Fprintf(w, "%s: tree is brief-v2; this %s is %s; run assay:upgrade-assay\n", tool, tool, version)
		return kit.Exit(kit.ExitUnverifiable)
	}
	return nil
}

func hasBriefV2(root string) (found bool) {
	_ = filepath.WalkDir(filepath.Join(root, "docs", "streams"), func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasPrefix(e.Name(), "brief-") || !strings.HasSuffix(e.Name(), ".md") {
			return nil
		}
		raw, _ := os.ReadFile(path)
		for line := range strings.SplitSeq(string(raw), "\n") {
			if t := strings.TrimSpace(line); t == "schema: brief-v2" || t == `schema: "brief-v2"` {
				found = true
				return filepath.SkipAll
			}
		}
		return nil
	})
	return found
}
