package gitkeep

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type ObjectCounts struct {
	Loose      int64 `json:"loose"`
	LooseBytes int64 `json:"loose_bytes"`
	Packed     int64 `json:"packed"`
	PackBytes  int64 `json:"pack_bytes"`
	Packs      int64 `json:"packs"`
	Garbage    int64 `json:"garbage"`
}

type Worktree struct {
	Path     string `json:"path"`
	HEAD     string `json:"head"`
	Branch   string `json:"branch,omitempty"`
	Locked   bool   `json:"locked"`
	Prunable bool   `json:"prunable"`
}

// Inventory is what a repository holds, as the maintenance report prints it.
type Inventory struct {
	Repo           string            `json:"repo"`
	CommonDir      string            `json:"common_dir"`
	Objects        ObjectCounts      `json:"objects"`
	Refs           int               `json:"refs"`
	RefNamespaces  map[string]int    `json:"ref_namespaces"`
	DispatchRefs   []string          `json:"dispatch_refs"`
	Worktrees      []Worktree        `json:"worktrees"`
	Alternates     []string          `json:"alternates"`
	LastSuccess    *time.Time        `json:"last_success,omitempty"`
	LastAttempt    *time.Time        `json:"last_attempt,omitempty"`
	Recovery       string            `json:"recovery"`
	ReflogRecovery map[string]string `json:"reflog_recovery"`
	TemporaryRefs  []TempRefResult   `json:"temporary_refs"`
}

// inspect refuses when it cannot prove that maintenance offline would lose nothing.
func inspect(ctx context.Context, repo string) (inv Inventory, err error) {
	if err := ctx.Err(); err != nil {
		return inv, err
	}
	common, err := commonDir(repo)
	if err != nil {
		return inv, err
	}
	inv.CommonDir = common
	read := func(into *string, name string, operation ...string) func() error {
		return func() (e error) {
			*into, e = native(ctx, common, name, operation...)
			return e
		}
	}
	var text string
	for _, step := range []func() error{
		func() error { return checkActive(common) },
		func() (e error) { inv.Repo, e = filepath.Abs(repo); return e },
		func() (e error) { inv.ReflogRecovery, e = reflogRecovery(ctx, inv.Repo); return e },
		func() error { return checkConfig(ctx, common) },
		func() (e error) { inv.LastSuccess, e = lastSuccess(common); return e },
		func() (e error) { inv.LastAttempt, e = lastAttempt(common); return e },
		func() (e error) { inv.Alternates, e = alternates(ctx, filepath.Join(common, "objects")); return e },
		read(&text, "objects", "count-objects", "-v"),
		func() (e error) { inv.Objects, e = parseObjects(text); return e },
		read(&text, "refs", "for-each-ref", "--format=%(refname)", "--sort=refname"),
		func() error { return inv.countRefs(text) },
		func() error { return checkWorktreeFiles(ctx, common) },
		read(&text, "worktrees", "worktree", "list", "--porcelain", "-z"),
		func() (e error) { inv.Worktrees, e = parseWorktrees(text); return e },
	} {
		if err := step(); err != nil {
			return inv, err
		}
	}
	inv.Recovery = "all object IDs retained; reflogs and worktrees unchanged; dispatch claims held; reverse-alternate borrowers may be unknown"
	inv.TemporaryRefs, err = cleanTempRefs(ctx, repo, true)
	return inv, err
}

// reflogRecovery is how long reflog entries stay, with every configuration that git reads for repo.
func reflogRecovery(ctx context.Context, repo string) (map[string]string, error) {
	keep := map[string]string{"gc.reflogexpire": "90 days (Git default)", "gc.reflogexpireunreachable": "30 days (Git default)"}
	if _, err := gitPath(); err != nil {
		return nil, err
	}
	args := append(slices.Clone(offline), "config", "--null", "--get-regexp", `^gc(\..*)?\.reflogexpire(unreachable)?$`)
	data, stderr, code, err := child(ctx, repo, childEnv(userEnv, quiet...), args...)
	if code == 1 && data == "" && stderr == "" && !errors.Is(err, errCleanupUnknown) {
		return keep, nil
	}
	if err != nil {
		return nil, fmt.Errorf("maintenance: effective reflog recovery inventory: %w (%s)", err, stderr)
	}
	if stderr != "" {
		return nil, fmt.Errorf("maintenance: effective reflog recovery inventory emitted uncertainty: %s", stderr)
	}
	if data != "" && !strings.HasSuffix(data, "\x00") {
		return nil, errors.New("maintenance: incomplete effective reflog recovery inventory")
	}
	for entry := range strings.SplitSeq(data, "\x00") {
		if entry == "" {
			continue
		}
		key, value, _ := strings.Cut(entry, "\n")
		last := strings.LastIndexByte(key, '.')
		if last < 2 || !strings.EqualFold(key[:3], "gc.") {
			return nil, errors.New("maintenance: unexpected effective reflog recovery key")
		}
		field := strings.ToLower(key[last+1:])
		if field != "reflogexpire" && field != "reflogexpireunreachable" {
			return nil, errors.New("maintenance: unexpected effective reflog recovery field")
		}
		keep["gc"+key[2:last+1]+field] = value
	}
	return keep, nil
}

// checkConfig refuses settings and packs with which some objects may live elsewhere.
func checkConfig(ctx context.Context, common string) error {
	data, err := native(ctx, common, "config", "config", "--local", "--no-includes", "--null", "--list")
	if err != nil {
		return err
	}
	own := filepath.Join(common, "config.worktree")
	if _, err := os.Lstat(own); err == nil {
		more, err := native(ctx, common, "worktree-config", "config", "--file="+own, "--no-includes", "--null", "--list")
		if err != nil {
			return err
		}
		data += more
	} else if !os.IsNotExist(err) {
		return err
	}
	for entry := range strings.SplitSeq(data, "\x00") {
		key, _, _ := strings.Cut(entry, "\n")
		key = strings.ToLower(key)
		if strings.HasPrefix(key, "include.") || strings.HasPrefix(key, "includeif.") || strings.HasSuffix(key, ".promisor") ||
			slices.Contains([]string{"extensions.partialclone", "repack.filter", "repack.filterto"}, key) {
			return fmt.Errorf("maintenance: unsupported configuration %s; offline retention could not be proven", key)
		}
	}
	entries, err := packs(ctx, common)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".promisor") {
			return errors.New("maintenance: promisor packs require an explicit offline-completeness migration")
		}
	}
	return nil
}

func parseObjects(data string) (c ObjectCounts, err error) {
	fields := map[string]*int64{"count": &c.Loose, "size": &c.LooseBytes, "in-pack": &c.Packed, "packs": &c.Packs, "size-pack": &c.PackBytes, "garbage": &c.Garbage}
	seen := map[string]bool{}
	for line := range strings.SplitSeq(strings.TrimSpace(data), "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if !ok {
			return c, errors.New("maintenance: malformed object inventory")
		}
		if key == "alternate" {
			continue
		}
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 0 {
			return c, fmt.Errorf("maintenance: invalid object count %s", key)
		}
		if into := fields[key]; into != nil {
			*into, seen[key] = n, true
		} else if key != "prune-packable" && key != "size-garbage" {
			return c, fmt.Errorf("maintenance: unknown object inventory field %s", key)
		}
	}
	for _, key := range []string{"count", "size", "in-pack", "packs", "size-pack", "garbage"} {
		if !seen[key] {
			return c, fmt.Errorf("maintenance: object inventory lacks %s", key)
		}
	}
	c.LooseBytes, c.PackBytes = c.LooseBytes*1024, c.PackBytes*1024
	if c.Garbage != 0 {
		return c, errors.New("maintenance: garbage in object store; could not prove offline completeness")
	}
	return c, nil
}

func (inv *Inventory) countRefs(data string) error {
	inv.RefNamespaces = map[string]int{}
	for _, name := range strings.Fields(data) {
		inv.Refs++
		parts := strings.SplitN(name, "/", 3)
		if len(parts) < 2 || parts[0] != "refs" {
			return errors.New("maintenance: invalid reference inventory")
		}
		inv.RefNamespaces["refs/"+parts[1]+"/"]++
		if strings.HasPrefix(name, "refs/dispatch/") || strings.HasPrefix(name, "refs/heads/dispatch/") {
			inv.DispatchRefs = append(inv.DispatchRefs, name)
		}
	}
	return nil
}

func parseWorktrees(data string) (out []Worktree, err error) {
	var current *Worktree
	for field := range strings.SplitSeq(data, "\x00") {
		key, value, _ := strings.Cut(field, " ")
		if field == "" {
			current = nil
			continue
		}
		if key == "worktree" {
			out = append(out, Worktree{Path: value})
			current = &out[len(out)-1]
			continue
		}
		if current == nil {
			return nil, errors.New("maintenance: malformed worktree inventory")
		}
		switch key {
		case "HEAD":
			current.HEAD = value
		case "branch":
			current.Branch = value
		case "locked":
			current.Locked = true
		case "prunable":
			current.Prunable = true
		case "bare", "detached":
		default:
			return nil, fmt.Errorf("maintenance: unknown worktree field %s", key)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("maintenance: empty worktree inventory")
	}
	return out, nil
}

func checkWorktreeFiles(ctx context.Context, common string) error {
	entries, err := worktrees(common)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !e.IsDir() {
			return errors.New("maintenance: unexpected worktree administrative entry")
		}
		for _, name := range []string{"HEAD", "commondir", "gitdir"} {
			if data, err := readFile(filepath.Join(common, "worktrees", e.Name(), name), 1<<20); err != nil || len(data) == 0 {
				return fmt.Errorf("maintenance: unreadable worktree %s metadata %s", e.Name(), name)
			}
		}
	}
	return nil
}

// alternates lists every object directory that this one borrows from, at any distance.
func alternates(ctx context.Context, objects string) (found []string, err error) {
	seen := map[string]bool{}
	var walk func(string) error
	walk = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return fmt.Errorf("maintenance: unreadable alternate object directory: %w", err)
		}
		if seen[dir] {
			return nil
		}
		if len(seen) >= 128 {
			return errors.New("maintenance: alternate chain exceeds inventory budget")
		}
		seen[dir] = true
		f, err := openDir(dir)
		if err != nil {
			return err
		}
		_, readErr := f.ReadDir(1)
		if err := f.Close(); err != nil && (readErr == nil || errors.Is(readErr, io.EOF)) {
			return err
		}
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return readErr
		}
		data, err := readFile(filepath.Join(dir, "info", "alternates"), 1<<20)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			if line == "" {
				continue
			}
			if line[0] == '"' {
				if line, err = strconv.Unquote(line); err != nil {
					return err
				}
			}
			if !filepath.IsAbs(line) {
				line = filepath.Join(dir, line)
			}
			other, err := filepath.EvalSymlinks(line)
			if err != nil {
				return fmt.Errorf("maintenance: unreadable alternate: %w", err)
			}
			if !seen[other] {
				found = append(found, other)
			}
			if err := walk(other); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(objects); err != nil {
		return nil, err
	}
	slices.Sort(found)
	return found, nil
}
