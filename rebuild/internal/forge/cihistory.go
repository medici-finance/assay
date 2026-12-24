package forge

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Check results seen on a forge are kept in the state directory, so that their
// history can be read later. Failing to keep one never affects the read.
const (
	checksFile   = "ci-checks.jsonl"
	checksSchema = "ci-check-v1"
	maxCheckLine = 64 << 10
	maxReadLine  = 1 << 20
	checksWait   = 2 * time.Second
)

type CheckRecord struct {
	Schema      string `json:"schema"`
	ObservedAt  string `json:"observed_at"`
	Tool        string `json:"tool"`
	Repo        string `json:"repo"`
	HeadSHA     string `json:"head_sha"`
	PR          int    `json:"pr,omitempty"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Attempt     string `json:"attempt"`
	Conclusion  string `json:"conclusion"`
	StartedAt   string `json:"started_at,omitempty"`
	CompletedAt string `json:"completed_at,omitempty"`
	DurationS   *int   `json:"duration_s,omitempty"`
}

type checkKey struct{ repo, head, kind, name, attempt, conclusion string }

func (r CheckRecord) key() checkKey {
	return checkKey{r.Repo, r.HeadSHA, r.Kind, r.Name, r.Attempt, r.Conclusion}
}

var (
	keptChecks    = map[checkKey]bool{}
	checksWarned  bool
	checksStopped bool
	errChecksBusy = errors.New("lock held too long")
)

func warnChecks(reason string) {
	if !checksWarned {
		checksWarned = true
		fmt.Fprintln(os.Stderr, "ci-check-history: batch not recorded ("+reason+"); the forge read is unaffected")
	}
}

// withoutDirs names the file in an error without the directory it is in.
func withoutDirs(err error) string {
	msg := err.Error()
	hide := func(p string) {
		if p != "" {
			msg = strings.ReplaceAll(msg, p, filepath.Base(p))
		}
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		hide(pe.Path)
	}
	return msg
}

type recordBatch struct {
	base CheckRecord
	out  []CheckRecord
}

func newBatch(repo Repo, sha string, pr int, now time.Time) *recordBatch {
	return &recordBatch{base: CheckRecord{Schema: checksSchema, ObservedAt: now.UTC().Format(time.RFC3339), Tool: kit.ToolKey(),
		Repo: repo.Slug(), HeadSHA: sha, PR: pr}}
}

func (b *recordBatch) run(id, name, status, conclusion, started, completed string) {
	if id == "" && started != "" {
		id = "t:" + started
	}
	if name == "" || id == "" || !strings.EqualFold(status, "completed") {
		return
	}
	r := b.base
	r.Kind, r.Name, r.Attempt, r.Conclusion = "check-run", name, id, strings.ToLower(conclusion)
	r.StartedAt, r.CompletedAt = started, completed
	from, err1 := time.Parse(time.RFC3339, started)
	to, err2 := time.Parse(time.RFC3339, completed)
	if err1 == nil && err2 == nil && !to.Before(from) {
		d := int(to.Sub(from) / time.Second)
		r.DurationS = &d
	}
	b.out = append(b.out, r)
}

func (b *recordBatch) status(context, state, created string) {
	state = strings.ToLower(state)
	if context == "" || created == "" || state != "success" && state != "failure" && state != "error" {
		return
	}
	r := b.base
	r.Kind, r.Name, r.Attempt, r.Conclusion = "status", context, "t:"+created, state
	b.out = append(b.out, r)
}

func recordsOfChecks(repo Repo, sha string, c *ChecksAtHead, now time.Time) []CheckRecord {
	if c == nil || sha == "" {
		return nil
	}
	b := newBatch(repo, sha, 0, now)
	for _, r := range c.CheckRuns {
		b.run(r.ID, r.Name, r.Status, r.Conclusion, r.StartedAt, r.CompletedAt)
	}
	for _, s := range c.Statuses {
		b.status(s.Context, s.State, s.CreatedAt)
	}
	return b.out
}

func recordsOfRollup(repo Repo, c OpenChange, now time.Time) []CheckRecord {
	if c.HeadSHA == "" {
		return nil
	}
	b := newBatch(repo, c.HeadSHA, c.Number, now)
	for _, n := range c.Rollup {
		switch {
		case n.Typename == "StatusContext", n.Typename == "" && n.Context != "":
			b.status(n.Context, n.State, n.CreatedAt)
		case n.Typename == "CheckRun", n.Typename == "" && n.Name != "":
			b.run(n.ID, n.Name, n.Status, n.Conclusion, n.StartedAt, n.CompletedAt)
		}
	}
	return b.out
}

func keepChecks(build func(now time.Time) []CheckRecord) {
	defer func() {
		if p := recover(); p != nil {
			warnChecks(fmt.Sprintf("recorder panic: %v", p))
		}
	}()
	if checksStopped {
		return
	}
	var fresh []CheckRecord
	batch := map[checkKey]bool{}
	for _, r := range build(time.Now()) {
		if k := r.key(); !keptChecks[k] && !batch[k] {
			batch[k] = true
			fresh = append(fresh, r)
		}
	}
	if len(fresh) == 0 {
		return
	}
	if err := writeChecks(fresh); err != nil {
		checksStopped = errors.Is(err, errChecksBusy)
		warnChecks(withoutDirs(err))
		return
	}
	for k := range batch {
		keptChecks[k] = true
	}
}

func writeChecks(fresh []CheckRecord) error {
	dir, err := kit.StateDir()
	if err != nil {
		return fmt.Errorf("cannot resolve the state directory: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot create the state directory: %w", err)
	}
	unlock, err := lockChecks(dir)
	if err != nil {
		return err
	}
	defer unlock()
	kit.RotateDaily(dir, checksFile, time.Now())
	path := filepath.Join(dir, checksFile)
	onDisk := map[checkKey]bool{}
	if err := ScanChecks(path, func(r CheckRecord) { onDisk[r.key()] = true }); err != nil {
		return fmt.Errorf("cannot read %s: %w", checksFile, err)
	}
	var buf bytes.Buffer
	for _, r := range fresh {
		if onDisk[r.key()] {
			continue
		}
		line, err := json.Marshal(r)
		if err != nil {
			return fmt.Errorf("cannot encode a record: %w", err)
		}
		if len(line) < maxCheckLine {
			buf.Write(append(line, '\n'))
		}
	}
	if buf.Len() == 0 {
		return nil
	}
	return appendChecks(path, buf.Bytes())
}

func appendChecks(path string, data []byte) error {
	if fi, err := os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file (mode %s); not written", checksFile, fi.Mode().Type())
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("cannot open %s: %w", checksFile, err)
	}
	err = appendLines(f, data)
	closeErr := f.Close()
	if err != nil {
		return fmt.Errorf("cannot append to %s: %w", checksFile, err)
	}
	if closeErr != nil {
		return fmt.Errorf("cannot close %s: %w", checksFile, closeErr)
	}
	return nil
}

// appendLines makes the file private and first ends a line an earlier write left open.
func appendLines(f *os.File, data []byte) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("not a regular file (mode %s)", fi.Mode().Type())
	}
	if perm := fi.Mode().Perm(); perm&0o077 != 0 {
		if err := f.Chmod(perm &^ 0o077); err != nil {
			return err
		}
	}
	if fi.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, fi.Size()-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			data = append([]byte{'\n'}, data...)
		}
	}
	_, err = f.Write(data)
	return err
}

func lockChecks(dir string) (unlock func(), err error) {
	f, err := os.OpenFile(filepath.Join(dir, "ci-checks.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open the lock file: %w", err)
	}
	for deadline := time.Now().Add(checksWait); ; time.Sleep(10 * time.Millisecond) {
		err := kit.TryLockExclusive(f)
		if err == nil {
			return func() { _ = kit.UnlockFile(f); _ = f.Close() }, nil
		}
		if !errors.Is(err, kit.ErrLockBusy) {
			err = fmt.Errorf("cannot take the lock: %w", err)
		} else if time.Now().Before(deadline) {
			continue
		} else {
			err = fmt.Errorf("%w (longer than %s); recording stops for this process", errChecksBusy, checksWait)
		}
		_ = f.Close()
		return nil, err
	}
}

// ScanChecks calls fn for each kept record. Lines that are too long or not records are passed over.
func ScanChecks(path string, fn func(CheckRecord)) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	for rd := bufio.NewReaderSize(f, 64<<10); ; {
		line, err := nextLine(rd)
		var r CheckRecord
		if json.Unmarshal(line, &r) == nil && r.Schema == checksSchema {
			fn(r)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func nextLine(rd *bufio.Reader) (line []byte, err error) {
	for over := false; ; {
		part, err := rd.ReadSlice('\n')
		if over = over || len(line)+len(part) > maxReadLine; over {
			line = nil
		} else {
			line = append(line, part...)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}
