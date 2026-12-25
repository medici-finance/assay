// Package publish takes finished results out of the cluster: signed records to a git
// repository, and their outcomes to Check Runs. The record directory is the queue. What
// is still to be sent is always worked out from that directory and the remote, never
// from memory, so the process can stop at any point.
package publish

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
)

// ErrStore means a record was changed, removed or lost, or something that is not a
// record is among them. Nothing is pushed until a person has looked at it.
var ErrStore = errors.New("the record store is not intact")

// batch is how many records are read or committed at once. The rest of a longer queue
// follows in the next pass.
var batch = 500

const (
	remoteRef  = "refs/verify/remote"
	nextRef    = "refs/verify/next"
	gitTimeout = 5 * time.Minute
	pushTries  = 3 // against others pushing to the same branch
)

// Records publishes a record directory to one branch of a git repository. It only ever
// adds files on top of what is there, and never forces a push.
type Records struct {
	Out    record.Dir // where the controller puts records; also the full local copy
	State  string     // directory for the clone and the last audited commit
	Remote string     // URL without credentials
	Repo   string     // the repository's name in the write budget
	Branch string
	Keys   []*rsa.PublicKey                           // keys a record may be signed with, old ones included
	Token  func(context.Context) (token.Token, error) // nil when the remote needs none
	Budget *Budget
	Author string // "Name <address>" on the commits
	Now    func() time.Time

	cloned bool
	step   func(string) // tests stop the process here
	config []string     // tests add git settings, as key and value
}

func (r *Records) at(step string) {
	if r.step != nil {
		r.step(step)
	}
}

func (r *Records) clone() string       { return filepath.Join(r.State, "records.git") }
func (r *Records) auditedFile() string { return filepath.Join(r.State, "audited") }

// Sync checks the remote against everything known about it and then pushes the records
// it lacks. It returns the records the remote holds, also next to a failed push.
func (r *Records) Sync(ctx context.Context) (have map[string]bool, err error) {
	var pushErr error
	failedOn := ""
	for range pushTries {
		tip, err := r.fetch(ctx)
		if err != nil {
			return have, errors.Join(pushErr, err)
		}
		if tip == failedOn { // nobody moved the branch, so trying again changes nothing
			return have, pushErr
		}
		r.at("fetched")
		if have, err = r.audit(ctx, tip); err != nil {
			return nil, err
		}
		r.at("audited")
		next, added, unusable, err := r.commit(ctx, tip, have)
		if err != nil || next == "" {
			return have, errors.Join(unusable, err)
		}
		r.at("committed")
		if err := r.Budget.Take(r.Repo); err != nil {
			return have, errors.Join(unusable, err)
		}
		r.at("counted")
		if _, pushErr = r.git(ctx, true, nil, "push", "-q", r.Remote, next+":refs/heads/"+r.Branch); pushErr == nil {
			r.at("pushed")
			for _, d := range added {
				have[d] = true
			}
			return have, errors.Join(unusable, writeFile(r.auditedFile(), []byte(next+"\n")))
		}
		pushErr = fmt.Errorf("push %d records: %w", len(added), pushErr)
		failedOn = tip
	}
	return have, pushErr
}

// fetch brings the branch's tip into the clone. The clone is only a cache: each process
// makes its own, so nothing a killed git left behind is ever used.
func (r *Records) fetch(ctx context.Context) (tip string, err error) {
	if !r.cloned {
		if err := errors.Join(os.RemoveAll(r.clone()), os.MkdirAll(r.clone(), 0o700)); err != nil {
			return "", err
		}
		if _, err := r.git(ctx, false, nil, "init", "-q", "--bare"); err != nil {
			return "", err
		}
		r.cloned = true
	}
	if _, err := r.git(ctx, true, nil, "fetch", "-q", "--no-tags", r.Remote, "+refs/heads/"+r.Branch+":"+remoteRef); err != nil {
		return "", fmt.Errorf("fetch the records branch %s (it has to exist): %w", r.Branch, err)
	}
	return r.line(ctx, "rev-parse", "--verify", remoteRef+"^{commit}")
}

type blob struct{ path, id string }

// tree lists the records at a commit. A path, file type or mode that Put and push never
// produce is an error.
func (r *Records) tree(ctx context.Context, commit string) (map[string]blob, error) {
	out, err := r.git(ctx, false, nil, "ls-tree", "-r", "-z", commit, "--", "records/")
	if err != nil {
		return nil, err
	}
	all := map[string]blob{}
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if entry == "" {
			continue
		}
		meta, path, _ := strings.Cut(entry, "\t")
		id, plain := strings.CutPrefix(meta, "100644 blob ")
		digest, ok := record.FromPath(path)
		if !plain || !ok {
			return nil, fmt.Errorf("%w: %q at %s is not a record", ErrStore, path, commit)
		}
		all[digest] = blob{path, id}
	}
	return all, nil
}

// audit refuses a remote that lost or changed any record of the last audited commit, or
// whose new files are not records we signed. Records this side does not have are copied
// back, so the local directory is complete again after its volume was replaced.
func (r *Records) audit(ctx context.Context, tip string) (map[string]bool, error) {
	raw, err := os.ReadFile(r.auditedFile())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	audited := strings.TrimSpace(string(raw))
	if err == nil && !commitRE.MatchString(audited) {
		return nil, fmt.Errorf("publisher state %s: not a commit", r.auditedFile())
	}
	now, err := r.tree(ctx, tip)
	if err != nil {
		return nil, err
	}
	before := map[string]blob{}
	if audited != "" && audited != tip {
		if _, err := r.git(ctx, false, nil, "merge-base", "--is-ancestor", audited, tip); err != nil {
			// 1 is "not an ancestor", 128 "no such commit"; anything else is git failing.
			if e, ok := errors.AsType[*exec.ExitError](err); !ok || e.ExitCode() != 1 && e.ExitCode() != 128 {
				return nil, err
			}
			return nil, fmt.Errorf("%w: the history of %s was rewritten; it no longer contains %s", ErrStore, r.Branch, audited)
		}
		if before, err = r.tree(ctx, audited); err != nil {
			return nil, err
		}
	} else if audited == tip {
		before = now
	}
	for digest, b := range before {
		if now[digest].id != b.id {
			return nil, fmt.Errorf("%w: %s was published and is now missing or changed in %s", ErrStore, digest, tip)
		}
	}
	local, err := r.Out.Digests()
	if err != nil {
		return nil, err
	}
	here := map[string]bool{}
	for _, digest := range local {
		here[digest] = true
	}
	var fresh []string
	have := map[string]bool{}
	for digest := range now {
		have[digest] = true
		if _, known := before[digest]; !known || !here[digest] {
			fresh = append(fresh, digest)
		}
	}
	if err := r.verify(ctx, now, fresh); err != nil {
		return nil, err
	}
	if audited == tip {
		return have, nil
	}
	return have, writeFile(r.auditedFile(), []byte(tip+"\n"))
}

var commitRE = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// verify checks new files of the repository, some at a time to bound memory.
func (r *Records) verify(ctx context.Context, blobs map[string]blob, digests []string) error {
	slices.Sort(digests)
	for some := range slices.Chunk(digests, batch) {
		if err := r.verifySome(ctx, blobs, some); err != nil {
			return err
		}
	}
	return nil
}

func (r *Records) verifySome(ctx context.Context, blobs map[string]blob, digests []string) error {
	var ask bytes.Buffer
	for _, d := range digests {
		fmt.Fprintln(&ask, blobs[d].id)
	}
	out, err := r.git(ctx, false, &ask, "cat-file", "--batch")
	if err != nil {
		return err
	}
	in := bufio.NewReader(bytes.NewReader(out))
	for _, d := range digests {
		head, _ := in.ReadString('\n')
		f := strings.Fields(head)
		if len(f) != 3 || f[1] != "blob" {
			return fmt.Errorf("git cat-file answered %q for %s", head, d)
		}
		size, err := strconv.Atoi(f[2])
		if err != nil {
			return err
		}
		data := make([]byte, size+1) // git adds a newline
		if _, err := io.ReadFull(in, data); err != nil {
			return err
		}
		data = data[:size]
		if err := r.signed(data, d); err != nil {
			return fmt.Errorf("%w: %s in the repository: %w", ErrStore, d, err)
		}
		if err := r.Out.Put(ctx, d, data); err != nil {
			return err
		}
	}
	return nil
}

func (r *Records) signed(data []byte, digest string) (err error) {
	for _, k := range r.Keys {
		if _, err = record.Open(data, digest, k); err == nil {
			return nil
		}
	}
	return errors.Join(errors.New("no known key signed it"), err)
}

// commit puts every local record the remote lacks into one commit on top of tip. A local
// record that does not verify is left out and reported; it does not hold up the others.
func (r *Records) commit(ctx context.Context, tip string, have map[string]bool) (next string, added []string, unusable, err error) {
	local, err := r.Out.Digests()
	if err != nil {
		return "", nil, nil, err
	}
	var files bytes.Buffer
	var bad []error
	for _, d := range local {
		if have[d] {
			continue
		}
		data, err := r.Out.Read(d)
		if err == nil {
			err = r.signed(data, d)
		}
		if err != nil {
			bad = append(bad, fmt.Errorf("%w: local %s: %w", ErrStore, d, err))
			continue
		}
		fmt.Fprintf(&files, "M 100644 inline %s\ndata %d\n%s\n", record.RepoPath(d), len(data), data)
		if added = append(added, d); len(added) == batch {
			break
		}
	}
	unusable = errors.Join(bad...)
	if len(added) == 0 {
		return "", nil, unusable, nil
	}
	msg := fmt.Sprintf("Add %d verify records\n", len(added))
	var in bytes.Buffer
	fmt.Fprintf(&in, "commit %s\ncommitter %s %d +0000\ndata %d\n%s\nfrom %s\n%s\ndone\n", nextRef, r.Author, r.Now().Unix(), len(msg), msg, tip, files.Bytes())
	if _, err := r.git(ctx, false, &in, "fast-import", "--quiet", "--force", "--done"); err != nil {
		return "", nil, unusable, err
	}
	next, err = r.line(ctx, "rev-parse", "--verify", nextRef+"^{commit}")
	return next, added, unusable, err
}

func (r *Records) line(ctx context.Context, args ...string) (string, error) {
	out, err := r.git(ctx, false, nil, args...)
	return strings.TrimSpace(string(out)), err
}

// git runs in the clone with no system, global or inherited configuration. The token is
// passed in the environment, for this one remote, and never written down.
func (r *Records) git(ctx context.Context, remote bool, in io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	config := append([]string{"core.hooksPath", "/dev/null", "gc.autoDetach", "false", "maintenance.autoDetach", "false", "http.followRedirects", "false", "credential.helper", ""}, r.config...)
	if remote && r.Token != nil {
		t, err := r.Token(ctx)
		if err != nil {
			return nil, err
		}
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + t.Value))
		config = append(config, "http."+r.Remote+".extraHeader", "Authorization: Basic "+basic)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Stdin, cmd.WaitDelay = r.clone(), in, 10*time.Second
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C", "GIT_DIR=.", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0",
		"HTTPS_PROXY=" + os.Getenv("HTTPS_PROXY"), "NO_PROXY=" + os.Getenv("NO_PROXY"), "GIT_CONFIG_COUNT=" + strconv.Itoa(len(config)/2)}
	for i := 0; i < len(config); i += 2 {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i/2, config[i]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i/2, config[i+1]))
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if e, ok := errors.AsType[*exec.ExitError](err); !remote || !ok || e.ExitCode() < 0 {
		r.cloned = false // a local failure or a killed git may have damaged the clone
	}
	text := strings.TrimSpace(stderr.String())
	if len(text) > 1000 {
		text = text[len(text)-1000:]
	}
	return nil, fmt.Errorf("git %s: %w: %s", args[0], err, text)
}
