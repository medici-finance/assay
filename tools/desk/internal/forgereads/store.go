package forgereads

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// BodyMax caps one stored body. A larger one (a huge diff) is handed on and not stored.
	BodyMax = 4 << 20
	// schema versions the file shape; any other value is a miss.
	schema = 2
	// metaMax caps the first line of a file.
	metaMax = 64 << 10
	// keepValidated prunes entries not used for this long (the reads of merged changes).
	keepValidated = 7 * 24 * time.Hour
	// keepPlain prunes what can only serve processes running now: answers without a validator,
	// recorded failures and lock files of either.
	keepPlain = time.Hour
	// pruneEvery spaces the prunes of one root.
	pruneEvery = 6 * time.Hour
)

// maxValidators bounds the tokens one entry remembers a validator for.
const maxValidators = 8

// Validator is what the forge gave ONE token for a body. GitHub accepts it from that token only:
// from any other it answers 200 and charges for it. So it is kept with a digest of its token
// (never the token) and sent with no other.
type Validator struct {
	Token        string `json:"token"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
}

// Entry is one stored 200: the headers a replay needs, the body with its checksum, and the
// validators this very body was given. On disk it is one line of JSON and then the body as it came.
type Entry struct {
	Schema     int               `json:"schema"`
	Key        string            `json:"key"`
	URL        string            `json:"url"`
	Accept     string            `json:"accept"`
	Validators []Validator       `json:"validators,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	// Boot, Started and Ended say when the request that produced or last confirmed this answer
	// was sent and when all of the answer had come, by the host clock. An empty Boot is never
	// joined, only revalidated.
	Boot       string `json:"boot,omitempty"`
	Started    int64  `json:"started,omitempty"`
	Ended      int64  `json:"ended,omitempty"`
	BodySHA256 string `json:"bodySha256"`
	Body       []byte `json:"-"`
}

// outcome is what became of an attempt that left no entry, for those who waited for it.
type outcome struct {
	Schema int    `json:"schema"`
	ID     string `json:"id"`
	Boot   string `json:"boot"`
	// Started and Ended are when the attempt began and was over, and Until when nobody may take
	// it any more, by the host clock.
	Started int64 `json:"started"`
	Ended   int64 `json:"ended"`
	Until   int64 `json:"until"`
	// Status is the forge's status, 0 when no answer came (Err says why). A plain outcome is
	// an answer that is not shared: whoever waited reads for itself, without queueing.
	Plain      bool              `json:"plain,omitempty"`
	Status     int               `json:"status,omitempty"`
	Err        string            `json:"err,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	BodySHA256 string            `json:"bodySha256"`
	Body       []byte            `json:"-"`
}

// replayHeaders are the response headers a stored 200 is replayed with, besides the validators of
// the token that asks.
var replayHeaders = []string{"Content-Type", "Link"}

// failureHeaders are the ones a recorded failure is replayed with.
var failureHeaders = []string{"Content-Type", "Retry-After", "X-RateLimit-Limit", "X-RateLimit-Remaining",
	"X-RateLimit-Used", "X-RateLimit-Reset", "X-RateLimit-Resource", "X-GitHub-Request-Id"}

func pickHeaders(h http.Header, names []string) map[string]string {
	out := map[string]string{}
	for _, k := range names {
		if v := h.Get(k); v != "" {
			out[k] = v
		}
	}
	return out
}

func sumHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// readFile splits a file into its first line, decoded into meta, and the rest. withBody=false
// stops after the line. False is any problem at all.
func readFile(path string, meta any, withBody bool) ([]byte, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 4096)
	line, err := readLine(r)
	if err != nil || json.Unmarshal(line, meta) != nil {
		return nil, false
	}
	if !withBody {
		return nil, true
	}
	body, err := io.ReadAll(io.LimitReader(r, BodyMax+1))
	if err != nil || len(body) > BodyMax {
		return nil, false
	}
	return body, true
}

func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, err := r.ReadSlice('\n')
		line = append(line, part...)
		if err == nil {
			return line, nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) || len(line) > metaMax {
			return nil, errors.New("no whole first line")
		}
	}
}

func writeFile(path string, meta any, body []byte) error {
	line, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(append(line, '\n'), body...))
}

// LoadEntry returns the entry at path for this URL and Accept, or nil for ANY problem: missing,
// unreadable, unparseable, another schema, another question, or a body that does not match its
// checksum.
func LoadEntry(path, url, accept string) *Entry {
	var e Entry
	if path == "" {
		return nil
	}
	body, ok := readFile(path, &e, true)
	if !ok || !e.about(path, url, accept) || sumHex(body) != e.BodySHA256 {
		return nil
	}
	e.Body = body
	return &e
}

// Validator returns what the forge gave the token with this digest.
func (e *Entry) Validator(token string) (Validator, bool) {
	for _, v := range e.Validators {
		if v.Token == token {
			return v, true
		}
	}
	return Validator{}, false
}

// SetValidator puts v first, in place of an older one of the same token. One that says nothing
// only removes.
func (e *Entry) SetValidator(v Validator) {
	kept := []Validator{}
	if v.ETag != "" || v.LastModified != "" {
		kept = append(kept, v)
	}
	for _, old := range e.Validators {
		if old.Token != v.Token && len(kept) < maxValidators {
			kept = append(kept, old)
		}
	}
	e.Validators = kept
}

func (e *Entry) about(path, url, accept string) bool {
	return e.Schema == schema && e.Key == filepath.Base(path) && e.URL == url && e.Accept == accept
}

// StoreEntry writes e, whole or not at all.
func StoreEntry(path string, e *Entry) error {
	e.Schema, e.Key, e.BodySHA256 = schema, filepath.Base(path), sumHex(e.Body)
	return writeFile(path, e, e.Body)
}

func loadOutcome(path string) *outcome {
	var o outcome
	body, ok := readFile(path, &o, true)
	if !ok || o.Schema != schema || o.ID == "" || sumHex(body) != o.BodySHA256 {
		return nil
	}
	o.Body = body
	return &o
}

func storeOutcome(path string, o *outcome) {
	o.Schema, o.BodySHA256 = schema, sumHex(o.Body)
	_ = writeFile(path, o, o.Body)
}

// WriteFileAtomic writes data to path via a uniquely named temp file in the same directory and a
// rename, so a concurrent reader sees the old whole file or the new whole file. Concurrent
// writers are last-writer-wins on the whole file. File and directory are the user's alone.
func WriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(name)
		return errors.Join(werr, cerr)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// Prune removes what has not been used for a while from everything under root, whatever it is
// about: a repository nobody reads any more is one whose answers must go. It looks at most once in
// pruneEvery. Best effort: what stays only costs disk. A lock file somebody still holds costs one
// request that is not joined.
func Prune(root string, now time.Time) {
	mark := filepath.Join(root, ".pruned")
	if fi, err := os.Stat(mark); err == nil {
		if age := now.Sub(fi.ModTime()); age >= 0 && age < pruneEvery {
			return
		}
	}
	if os.MkdirAll(root, 0o700) != nil || os.WriteFile(mark, nil, 0o600) != nil || os.Chtimes(mark, now, now) != nil {
		return
	}
	pruneDir(root, now, mark)
}

func pruneDir(dir string, now time.Time, but string) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, f := range files {
		path := filepath.Join(dir, f.Name())
		fi, err := f.Info()
		if err != nil || path == but {
			continue
		}
		if f.IsDir() {
			pruneDir(path, now, but)
			if now.Sub(fi.ModTime()) > keepPlain {
				_ = os.Remove(path) // an empty one only: its name says what was read
			}
			continue
		}
		keep := keepPlain
		if name := strings.TrimSuffix(f.Name(), ".lock"); strings.HasSuffix(name, restSuffix) || strings.HasSuffix(name, ".json") {
			keep = keepValidated
		}
		if now.Sub(fi.ModTime()) > keep {
			_ = os.Remove(path)
		}
	}
}

// --- the log of writes ---

// writeLogSpan is how long one log file is added to. A new file per span needs no trimming, which
// could lose a line another process adds meanwhile; prune drops the old ones.
const writeLogSpan = int64(time.Hour)

func writeLogPath(root, name, boot string, at int64) string {
	return filepath.Join(root, "writes", sumHex([]byte(boot + "\n" + name))[:32]+"-"+strconv.FormatInt(at/writeLogSpan, 10))
}

// noteWrite records that a write to name was sent, or answered, at `at`. Lines are appended and a
// reader takes the latest, so two writers cannot put each other's time back.
func noteWrite(root, name, boot string, at int64) {
	path := writeLogPath(root, name, boot, at)
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(strconv.FormatInt(at, 10) + "\n")
	_ = f.Close()
	Prune(root, time.Now())
}

// lastWrite is the latest write to name in this boot that an answer as old as maxShareAge could
// predate, 0 when there is none. ok is false when a log cannot be read as one: then no answer can
// be shown to be younger than the last write.
func lastWrite(root, name, boot string, now int64) (last int64, ok bool) {
	for _, at := range []int64{now, max(now-int64(maxShareAge), 0)} {
		raw, err := os.ReadFile(writeLogPath(root, name, boot, at))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, false
		}
		for line := range bytes.Lines(raw) {
			n, err := strconv.ParseInt(strings.TrimSuffix(string(line), "\n"), 10, 64)
			if err != nil || line[len(line)-1] != '\n' {
				return 0, false
			}
			last = max(last, n)
		}
	}
	return last, true
}
