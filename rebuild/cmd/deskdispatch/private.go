package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/packet"
	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// The files a dispatch leaves beside its prompt, or in the user's cache: the packet, the emitted prompt, the directory for a
// verifier's outcome and the performance context.

const (
	emittedSuffix     = ".emitted.md"
	packetSuffix      = ".packet.md"
	performanceSuffix = ".perf-context.json"
	keepFiles         = 7 * 24 * time.Hour
)

// beside is a file next to the caller's task, with its extension exchanged.
func (o *options) beside(suffix string) string {
	path := absolute(o.promptFile)
	return strings.TrimSuffix(path, filepath.Ext(path)) + suffix
}

func (o *options) emitted() string {
	if strings.TrimSpace(o.promptFile) == "" {
		return ""
	}
	return o.beside(emittedSuffix)
}

func userCache(name string) (string, error) {
	cache, err := os.UserCacheDir()
	if err == nil && !filepath.IsAbs(cache) {
		err = fmt.Errorf("cache directory %q is not absolute", cache)
	}
	return filepath.Join(cache, "assay", name), err
}

// prune removes what a directory holds from before the cutoff.
func prune(dir string, cutoff time.Time, ours func(fs.DirEntry) bool, remove func(string) error) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if fi, err := e.Info(); ours(e) && err == nil && fi.ModTime().Before(cutoff) {
			_ = remove(filepath.Join(dir, e.Name()))
		}
	}
}

func named(suffix string) func(fs.DirEntry) bool {
	return func(e fs.DirEntry) bool { return e.Type().IsRegular() && strings.HasSuffix(e.Name(), suffix) }
}

func (p *plan) packetPath(o *options) (string, error) {
	if strings.TrimSpace(o.promptFile) != "" {
		return o.beside(packetSuffix), nil
	}
	dir, err := userCache("packets")
	if err != nil {
		return "", err
	}
	name := segment(p.claimKey)
	if strings.ContainsAny(name, `/\`) || !itemKey.MatchString(name) {
		return "", fmt.Errorf("claim key %q does not make a file name", p.claimKey)
	}
	prune(dir, time.Now().Add(-keepFiles), named(packetSuffix), os.Remove)
	return filepath.Join(dir, name+packetSuffix), nil
}

// buildPacket writes what the agent would else read for itself. A dispatch without one goes on.
func (p *plan) buildPacket(o *options, home string) {
	p.packet = ""
	path, err := p.writePacket(o, home)
	if err != nil {
		note("packet: NOT built — %s. The assignment carries no `Packet:` line; "+
			"the dispatch continues and the agent reads at the source.", firstLine(err.Error()))
		return
	}
	p.packet = path
}

func (p *plan) writePacket(o *options, home string) (path string, err error) {
	defer func() {
		if r := recover(); r != nil {
			path, err = "", fmt.Errorf("the builder stopped unexpectedly: %v", r)
		}
	}()
	build := p.workerPacket
	if o.review() {
		build = p.reviewPacket
	} else if o.verifier() {
		build = p.verifierPacket
	}
	spec, err := build(o, home)
	if err != nil || spec == nil {
		return "", err
	}
	spec.Kit, spec.Item, spec.Built = lowered(o.kit), p.claimKey, time.Now()
	path, err = p.packetPath(o)
	if err != nil {
		return "", fmt.Errorf("no place to write it: %w", err)
	}
	if p.tracking != "" {
		if err := outsideRepositories(path); err != nil {
			return "", err
		}
	}
	if _, err := packet.Line(path); err != nil {
		return "", err
	}
	text, left, err := packet.Build(*spec)
	if err != nil {
		return "", err
	}
	if err := packet.Write(path, text); err != nil {
		return "", fmt.Errorf("could not write %s: %v", path, err)
	}
	o.say("packet: wrote %s (%d bytes, head %s, %d item(s) omitted and listed in it)", path, len(text), spec.Head, left)
	return path, nil
}

// writePerformance hands the child its performance context in a private file; it says nothing when it cannot.
func (p *plan) writePerformance() {
	p.performance = ""
	dir, err := userCache("packets")
	if p.child.Profile() == "" || err != nil || os.MkdirAll(dir, 0o700) != nil {
		return
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0o077 != 0 {
		return
	}
	id, err := perfrec.NewID()
	if err != nil {
		return
	}
	path := filepath.Join(dir, id+performanceSuffix)
	if _, err := packet.Line(path); err != nil {
		return
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	data, err := json.Marshal(struct {
		Environment []string `json:"environment"`
		Role        string   `json:"deskRoleOverride,omitempty"`
		Expires     string   `json:"expiresBeforeUtc"`
	}{perfrec.ContextEnv(nil, p.child, false), p.child.Data().DeskRole, today.AddDate(0, 0, 7).Format(time.RFC3339)})
	if err != nil || packet.Write(path, string(data)+"\n") != nil {
		return
	}
	prune(dir, today.AddDate(0, 0, -6), named(performanceSuffix), os.Remove)
	p.performance = path
}

// outcomePath names the directory for the outcome of a claim's runs. It lies outside every tree that a run checks.
func (p *plan) outcomePath(o *options, home string) (dir string, err error) {
	base := filepath.Join(filepath.Dir(absolute(o.promptFile)), "outcomes")
	if strings.TrimSpace(o.promptFile) == "" {
		if base, err = userCache("outcomes"); err != nil {
			return "", err
		}
	}
	key := p.claimKey
	if segment(key) != key || strings.ContainsAny(key, `/\`) || !itemKey.MatchString(key) {
		return "", kit.Refusedf("refused: claim key %q does not make a single outcome-directory name", key)
	}
	dir = filepath.Join(base, key)
	if filepath.Base(dir) != key {
		return "", kit.Refusedf("refused: claim key %q does not stay one directory under %s", key, base)
	}
	for _, tree := range [][2]string{{"verifier home", home}, {"dispatcher root", o.root}} {
		if path := strings.TrimSpace(tree[1]); path != "" && within(absolute(path), dir) {
			return "", kit.Refusedf("refused: the outcome-record directory %s resolves inside the %s %s; "+
				"an outcome record must be written OUTSIDE it (an untracked file there refuses verifier admission). "+
				"Keep --prompt-file outside both, or omit it to use the user cache directory", dir, tree[0], absolute(path))
		}
	}
	return dir, nil
}

func (p *plan) makeOutcomeDir(o *options, home string) error {
	dir, err := p.outcomePath(o, home)
	if err != nil {
		return err
	}
	base, cached := filepath.Dir(dir), strings.TrimSpace(o.promptFile) == ""
	if cached {
		if _, err := realDir(filepath.Dir(base), false); err != nil {
			return err
		}
	}
	exists, err := realDir(base, true)
	if err != nil {
		return err
	}
	if cached && exists {
		prune(base, time.Now().Add(-keepFiles), fs.DirEntry.IsDir, os.RemoveAll)
	}
	if fi, err := os.Lstat(dir); err == nil && !fi.IsDir() {
		return kit.Refused("refused: the outcome-record path " + dir + " exists and is not a directory")
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if _, err := realDir(base, true); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	p.outcomeDir = dir
	return nil
}

// realDir says whether a directory exists, and refuses one that is a link or, if it must be private, that others can write.
func realDir(path string, private bool) (bool, error) {
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case fi.Mode()&fs.ModeSymlink != 0:
		return false, kit.Refused("refused: the outcome-record directory " + path +
			" is a symlink; it must be a real directory (it is never followed, and never pruned through)")
	case !fi.IsDir():
		return false, kit.Refused("refused: the outcome-record directory " + path + " exists and is not a directory")
	case private && runtime.GOOS != "windows" && fi.Mode().Perm()&0o022 != 0:
		return false, kit.Refusedf("refused: the outcome-record directory %s is writable by other users "+
			"(mode %v); keep --prompt-file in a directory only you can write to", path, fi.Mode().Perm())
	}
	return true, nil
}

func (p *plan) writeOutcome(b *strings.Builder, home string) {
	if p.outcomeDir == "" {
		return
	}
	accept, flip := "", ""
	if p.outcomeRepo.Kind == forge.KindGitHub {
		accept = " --acceptance-forge"
		flip = "For a strict PASS on a reversible model-gated brief at implemented, land Evidence first, " +
			"put the full admitted observation SHA in source_sha, and add --flip-verified to the command above. " +
			"It lands the verified status row and its record in one commit on the same branch.\n\n"
	}
	fmt.Fprintf(b, "## Outcome record — write it OUTSIDE the home\n\n"+
		"Outcome directory (dispatcher-named, absolute, outside the home): `%s`. Write the outcome record there "+
		"and nowhere else: never write the record inside the home `%s` (an untracked file there refuses the "+
		"admission check). The directory is per claim, so a re-dispatch of the same claim reuses it and an "+
		"earlier run's record may already be there: write a new file and land only your own. Before landing, run "+
		"`deskevidence check <record-file>` and fix what it names: it applies the landing's record-only gates to "+
		"that file alone and writes nothing, and a pass is not a landing verdict. Land it on the host with exactly:\n\n```\n"+
		"deskevidence %s main --outcome-record %s --root %s%s\n```\n\n"+
		"%sFor GitHub, explicit --acceptance-forge permits fresh read-only approval corroboration for the landed closure tree. "+
		"A lint PROBLEM naming another brief prints as a notice and does not block this record; one naming this brief, or no brief, still refuses. "+
		"It supplies no approval and does not repair unknown repository authority. "+
		"Other forges retain the ordinary landing command; unsupported GitHub approval reads remain held. "+
		"Retain every refusal; do not retry with stripped Git configuration, another origin or a stored human login.\n\n",
		p.outcomeDir, home, p.outcomeRepo.Repo.Slug(), kit.ShellSingleQuote(filepath.Join(p.outcomeDir, "<file>.json")),
		kit.ShellSingleQuote(home), accept, flip)
}

// outsideRepositories refuses a file for a verifier of another repository's brief that a repository tree would hold.
func outsideRepositories(path string) error {
	if path == "" {
		return nil
	}
	path = absolute(path)
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return kit.Refused("cross-repository verifier prompt must be a regular local file")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		dir = resolved(dir)
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return kit.Refused("cross-repository verifier prompt and packet must be outside repository trees")
		} else if !os.IsNotExist(err) {
			return err
		}
		if filepath.Dir(dir) == dir {
			return nil
		}
	}
}

func (o *options) emit(prompt string) error {
	path := o.emitted()
	if path == "" {
		fmt.Println(prompt)
		return nil
	}
	write := packet.Write
	if o.kit == "verifier" && filepath.IsAbs(o.brief) && !within(o.root, o.brief) {
		write = writePrivate
	}
	if err := write(path, prompt+"\n"); err != nil {
		return unsure(stepPrompt, err, "cannot write the prompt to %s", path)
	}
	o.say("%s OK: prompt written to %s (%d bytes)", stepPrompt, path, len(prompt))
	fmt.Println(path)
	return nil
}

func writePrivate(path, text string) error {
	if err := outsideRepositories(path); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".verifier-prompt-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
