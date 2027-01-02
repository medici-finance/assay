package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"

	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// serverRecordLimit is the size at which the record drops its older half. What it drops is
// proof, not work: a clone that needed it is kept.
var serverRecordLimit = 1 << 20

// serverRecordWait bounds how long one deskgit waits for another to finish writing.
var serverRecordWait = 5 * time.Second

// noteOnServer records objects a server is known to have, because it just sent or accepted
// them, for the scratch sweep: without that it cannot tell them from commits made here and
// keeps the clone for ever. It is best effort and never fails the command.
func noteOnServer(dir string, refs []gitcore.ReceivedRef, address string) {
	if len(refs) == 0 {
		return
	}
	if err := recordOnServer(dir, refs, address); err != nil {
		fmt.Fprintln(os.Stderr, "deskgit: note: what the server has was not recorded: "+deskkit.RedactRemoteUserinfo(err.Error()))
	}
}

// recordOnServer adds one line per object to cellscratch.FetchedFile in the common Git
// directory, which linked worktrees share, in the form of git's FETCH_HEAD and without any
// userinfo. Writers take a lock; each line is written once.
func recordOnServer(dir string, refs []gitcore.ReceivedRef, address string) (err error) {
	common, err := gitcore.CommonDir(dir)
	if err != nil {
		return err
	}
	path := filepath.Join(common, cellscratch.FetchedFile)
	unlock, err := lockRecord(path + ".lock")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	had, err := readRecord(path)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for line := range strings.Lines(had) {
		sha, rest, _ := strings.Cut(line, "\t")
		if _, from, ok := strings.Cut(rest, " of "); ok {
			known[sha+" "+strings.TrimSpace(from)] = true
		}
	}
	server := withoutUserinfo(address)
	var add strings.Builder
	for _, r := range refs {
		if key := r.Object + " " + server; !known[key] {
			known[key] = true
			fmt.Fprintf(&add, "%s\t\t'%s' of %s\n", r.Object, r.Name, server)
		}
	}
	if add.Len() == 0 {
		return nil
	}
	if had != "" && !strings.HasSuffix(had, "\n") {
		had += "\n" // a write that was cut short
	}
	if len(had)+add.Len() > serverRecordLimit {
		had = had[len(had)/2:]
		_, had, _ = strings.Cut(had, "\n")
	}
	f, err := os.CreateTemp(common, cellscratch.FetchedFile+".*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.WriteString(had + add.String())
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func readRecord(path string) (string, error) {
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("the record is not a file")
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

func lockRecord(path string) (unlock func() error, err error) {
	if st, err := os.Lstat(path); err == nil && !st.Mode().IsRegular() {
		return nil, errors.New("the record's lock is not a file")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(serverRecordWait); ; time.Sleep(20 * time.Millisecond) {
		if err = deskkit.TryLockExclusive(f); err == nil {
			return f.Close, nil
		}
		if !errors.Is(err, deskkit.ErrLockBusy) || time.Now().After(deadline) {
			return nil, errors.Join(err, f.Close())
		}
	}
}

// branchObject is the commit of a local branch, "" when it cannot be read.
func branchObject(dir, branch string) string {
	repo, err := gitcore.Open(dir)
	if err != nil {
		return ""
	}
	sha, err := repo.Resolve("refs/heads/" + branch)
	if err != nil {
		return ""
	}
	return sha.String()
}

// pushAccepted reports whether `git push --porcelain` says the server now has branch: it
// took the update, or already had that value.
func pushAccepted(out, branch string) bool {
	for line := range strings.Lines(out) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) >= 2 && len(f[0]) == 1 && strings.Contains(" +*=", f[0]) && strings.HasSuffix(f[1], ":refs/heads/"+branch) {
			return true
		}
	}
	return false
}

// withoutUserinfo drops the user name and password of a URL or of user@host:path. In any other
// form an "@" belongs to a path or a remote helper's command, and a cut there could leave
// what looks like a server.
func withoutUserinfo(address string) string {
	if u, err := url.Parse(address); err == nil && u.Scheme != "" && u.Host != "" {
		u.User = nil
		return u.String()
	}
	if user, rest, ok := strings.Cut(address, "@"); ok && !strings.Contains(user, "/") && !strings.Contains(user, "::") {
		return rest
	}
	return address
}
