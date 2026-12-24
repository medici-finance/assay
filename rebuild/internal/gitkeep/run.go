package gitkeep

import (
	"bytes"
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

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/proctree"
)

var errCleanupUnknown = errors.New("maintenance: process-tree cleanup could not be confirmed")

const systemGit = "/usr/bin/git"

func gitPath() (string, error) { return systemGit, kit.TrustedExecutable(systemGit) }

var (
	offline = []string{"-c", "protocol.allow=never", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}

	bareEnv = []string{"SYSTEMROOT", "WINDIR", "TMPDIR", "TMP", "TEMP"}
	userEnv = append([]string{"HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "XDG_CONFIG_HOME", "APPDATA", "USER", "LOGNAME", "SHELL",
		"LANG", "LANGUAGE", "TZ"}, bareEnv...)
	quiet = []string{"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C"}
)

func childEnv(keep []string, set ...string) (out []string) {
	for _, pair := range os.Environ() {
		if key, _, ok := strings.Cut(pair, "="); ok && slices.Contains(keep, strings.ToUpper(key)) {
			out = append(out, pair)
		}
	}
	return append(append(out, "PATH="+kit.SystemPath, "GIT_TERMINAL_PROMPT=0"), set...)
}

// bounded keeps a child's output, up to limit bytes.
type bounded struct {
	bytes.Buffer
	limit  int
	excess string
}

func (b *bounded) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errors.New(b.excess)
	}
	return b.Buffer.Write(p)
}

// child runs git with its whole process tree contained. An error includes errCleanupUnknown when part of it may live on.
func child(ctx context.Context, dir string, env []string, args ...string) (stdout, stderr string, code int, err error) {
	path, err := gitPath()
	if err != nil {
		return "", "", -1, err
	}
	out := bounded{limit: 4 << 20, excess: "maintenance: native output exceeds inventory budget"}
	errs := out
	code, uncertain, err := proctree.Run(ctx, append([]string{path}, args...), env, dir, &out, &errs)
	if uncertain {
		err = errors.Join(err, errCleanupUnknown)
	}
	return out.String(), strings.TrimSpace(errs.String()), code, err
}

// CheckHooks refuses to touch references where a reference-transaction hook is set up, or may be.
func CheckHooks(ctx context.Context, repo string) error { return checkHooks(ctx, repo, "") }

func checkHooks(ctx context.Context, dir, common string) error {
	r := hookRead(ctx, dir, common, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
	if r.Failed() || r.Stderr != "" {
		return r.Fail(kit.ExitUnverifiable, "maintenance inventory: resolve effective hook directory")
	}
	f, err := openDir(r.Stdout)
	if err != nil {
		return kit.Unverifiable("read maintenance hook directory", err)
	}
	_, readErr := f.ReadDir(1)
	closeErr := f.Close()
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return kit.Unverifiable("read maintenance hook directory", readErr)
	}
	if closeErr != nil {
		return kit.Unverifiable("close maintenance hook directory", closeErr)
	}
	path := filepath.Join(r.Stdout, "reference-transaction")
	if _, err := os.Lstat(path); err == nil {
		if _, err := os.Stat(path); err != nil {
			return kit.Unverifiable("resolve maintenance hook", err)
		}
	} else if !os.IsNotExist(err) {
		return kit.Unverifiable("inspect maintenance hook", err)
	}
	r = hookRead(ctx, dir, common, "hook", "list", "-z", "reference-transaction")
	switch {
	case r.ExitCode == 1 && r.Stdout == "" && r.Stderr == "warning: no hooks found for event 'reference-transaction'":
		return nil
	case !r.Failed() && r.Stderr == "" && r.Stdout != "":
		return kit.Refused("repository maintenance requires no configured hooks for its ref transaction; hooks were preserved")
	}
	return r.Fail(kit.ExitUnverifiable, "verify maintenance hook inventory (native git hook list required)")
}

func hookRead(ctx context.Context, dir, common string, operation ...string) kit.ToolRun {
	args := slices.Clone(offline)
	if common != "" {
		args = append(args, "--git-dir="+common)
	}
	path, err := gitPath()
	if err != nil {
		return kit.ToolRun{Err: err, Stderr: err.Error(), ExitCode: kit.ExitUnverifiable}
	}
	return kit.Run(kit.ToolCall{Name: path, Args: append(args, operation...), Dir: dir, Env: childEnv(userEnv, quiet...), Ctx: ctx})
}

// steps are the maintenance tasks by name, each a list of git commands. A changing one first checks the stop flags and
// the hooks.
var steps = map[string][][]string{
	"pack-refs":     {{"pack-refs", "--all"}},
	"commit-graph":  {{"commit-graph", "write", "--reachable", "--no-progress"}},
	"loose-objects": {{"maintenance", "run", "--task=loose-objects"}},
	"incremental-repack": {{"multi-pack-index", "write", "--no-progress"}, {"multi-pack-index", "verify", "--no-progress"},
		{"multi-pack-index", "expire", "--no-progress"}, {"multi-pack-index", "repack", "--no-progress"}},
}

var midxNames = map[string]string{"write": "midx-write", "verify": "midx-verify", "expire": "midx-expire", "repack": "midx-repack"}

func runTask(ctx context.Context, common, task string) error {
	for _, args := range steps[task] {
		name := task
		if args[0] == "multi-pack-index" {
			name = midxNames[args[1]]
		}
		if name != "midx-verify" {
			if err := kit.Guard(); err != nil {
				return err
			}
			if err := checkHooks(ctx, filepath.Dir(common), common); err != nil {
				return err
			}
		}
		if name == "midx-repack" {
			batch, err := packBatch(ctx, common)
			if err != nil {
				return err
			}
			args = append(slices.Clone(args), "--batch-size="+strconv.FormatInt(batch, 10))
		}
		if _, err := native(ctx, common, name, args...); err != nil {
			return err
		}
	}
	return nil
}

// native runs git on the shared directory alone, with no configuration but the repository's own.
func native(ctx context.Context, common, name string, operation ...string) (string, error) {
	if _, err := gitPath(); err != nil {
		return "", err
	}
	args := []string{"--no-pager", "--no-replace-objects", "--git-dir=" + common}
	for _, value := range []string{
		"core.fsmonitor=false", "core.alternateRefsCommand=",
		"gc.auto=0", "gc.autoDetach=false", "maintenance.auto=false", "maintenance.autoDetach=false",
		"maintenance.loose-objects.batchSize=1000",
		"pack.threads=1", "pack.window=10", "pack.depth=10", "pack.windowMemory=64m", "pack.deltaCacheSize=32m",
		"pack.indexVersion=2", "pack.writeReverseIndex=false", "repack.writeBitmaps=false",
		"core.multiPackIndex=true", "core.commitGraph=true", "commitGraph.maxNewFilters=0",
		"credential.helper=", "core.askPass=", "protocol.allow=never", "color.ui=false",
	} {
		args = append(args, "-c", value)
	}
	env := childEnv(bareEnv, append([]string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_SYSTEM=" + os.DevNull, "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_ASKPASS=", "GIT_NO_REPLACE_OBJECTS=1"}, quiet...)...)
	stdout, stderr, _, err := child(ctx, filepath.Dir(common), env, append(args, operation...)...)
	switch {
	case err != nil && ctx.Err() != nil:
		return "", fmt.Errorf("maintenance: %s exceeded its time budget: %w", name, errors.Join(ctx.Err(), err))
	case err != nil:
		return "", fmt.Errorf("maintenance: %s: %w: %s", name, err, stderr)
	case stderr != "":
		return "", fmt.Errorf("maintenance: %s emitted uncertainty: %s", name, stderr)
	}
	return stdout, nil
}

// packBatch lets a repack join every pack but the largest, within 64 MiB.
func packBatch(ctx context.Context, common string) (int64, error) {
	entries, err := packs(ctx, common)
	if err != nil {
		return 0, err
	}
	sizes := []int64{0, 0}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".pack") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return 0, err
		}
		sizes = append(sizes, info.Size())
	}
	slices.Sort(sizes)
	return min(sizes[len(sizes)-2]+1, 64<<20), nil
}

// RunIndexes packs the references and writes the commit graph of a repository whose locks the caller holds.
func RunIndexes(ctx context.Context, repo string) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	common, err := commonDir(repo)
	if err != nil {
		return err
	}
	if err := checkCustody(ctx, repo); err != nil {
		return err
	}
	if err := beginActive(common); err != nil {
		return err
	}
	clean := true
	defer func() {
		if clean {
			err = errors.Join(err, endActive(common))
		}
	}()
	for _, args := range [][]string{
		{"pack-refs", "--all"},
		{"-c", "core.commitGraph=true", "-c", "commitGraph.changedPaths=false", "commit-graph", "write", "--reachable", "--split",
			"--no-progress", "--max-new-filters=0"},
	} {
		if err := kit.Guard(); err != nil {
			return err
		}
		if err := CheckHooks(ctx, repo); err != nil {
			return err
		}
		if _, err := gitPath(); err != nil {
			return err
		}
		_, stderr, code, runErr := child(ctx, repo, childEnv(userEnv, quiet...), append(slices.Clone(offline), args...)...)
		clean = !errors.Is(runErr, errCleanupUnknown)
		if runErr != nil || code != 0 || stderr != "" {
			return fmt.Errorf("maintenance: index task %s could not be checked (exit %d): %w: %s", args[0], code,
				errors.Join(runErr, errors.New("index task failed or emitted stderr")), stderr)
		}
	}
	return nil
}
