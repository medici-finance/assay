package kit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// OpenRegular opens path without following a link or blocking on a pipe, and refuses anything but a regular file.
func OpenRegular(path string, create bool) (*os.File, error) {
	flags := unix.O_RDONLY
	if create {
		flags = unix.O_RDWR | unix.O_CREAT
	}
	fd, err := unix.Open(path, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, &os.PathError{Op: "open roster file", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("roster file must be regular")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// replaceFile writes data beside path and renames it into place.
func replaceFile(path, pattern string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Names Windows reserves, so that a session file can be shared with one.
var reservedName = regexp.MustCompile(`^(CON|PRN|AUX|NUL|CONIN\$|CONOUT\$|(COM|LPT)[1-9¹²³])$`)

// BeaconPath is where a session's beacon lives.
func BeaconPath(session string) (string, error) {
	base, _, _ := strings.Cut(strings.ToUpper(session), ".")
	bad := strings.ContainsFunc(session, func(r rune) bool { return r < 32 || strings.ContainsRune(`<>:"|?*`, r) })
	if bad || !ValidSessionSegment(session) || strings.HasSuffix(session, ".") || strings.HasSuffix(session, " ") ||
		reservedName.MatchString(strings.TrimRight(base, " ")) {
		return "", Refused("roster session must be a safe filename segment")
	}
	dir, err := StateDir()
	return filepath.Join(dir, "roster", session+".json"), err
}

// Beacon is a session's shared JSON object; each tool owns some of its fields.
type Beacon map[string]json.RawMessage

// ReadBeacon returns nil when the session has none.
func ReadBeacon(session string) (Beacon, error) {
	path, err := BeaconPath(session)
	if err != nil {
		return nil, err
	}
	return readBeacon(path)
}

func readBeacon(path string) (Beacon, error) {
	f, err := OpenRegular(path, false)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, Unverifiable("cannot read the roster beacon at "+path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, Unverifiable("cannot read the roster beacon at "+path, err)
	}
	b, err := decodeBeacon(data)
	if err != nil {
		return nil, Unverifiable("cannot parse the roster beacon at "+path+
			" — refusing to overwrite it or treat corruption as missing state", err)
	}
	return b, nil
}

// decodeBeacon refuses what encoding/json lets pass: a repeated key and trailing data.
func decodeBeacon(data []byte) (Beacon, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if token != json.Delim('{') {
		return nil, errors.New("beacon must contain a JSON object")
	}
	b := Beacon{}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		if _, dup := b[key]; dup {
			return nil, fmt.Errorf("duplicate beacon field %q", key)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		b[key] = value
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("beacon contains trailing data")
	}
	return b, nil
}

type BeaconAction int

const (
	BeaconKeep BeaconAction = iota
	BeaconWrite
	BeaconDelete
)

// MutateBeacon runs fn on a session's beacon under its lock and then does what fn asks.
func MutateBeacon(session string, fn func(Beacon) (BeaconAction, error)) (path string, err error) {
	path, err = BeaconPath(session)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return path, Unverifiable("cannot create the roster directory", err)
	}
	lock, err := OpenRegular(path+".lock", true)
	if err != nil {
		return path, Unverifiable("cannot open the roster beacon lock", err)
	}
	defer lock.Close()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		err := TryLockExclusive(lock)
		if err == nil {
			break
		}
		if !errors.Is(err, ErrLockBusy) {
			return path, Unverifiable("cannot lock the roster beacon", err)
		}
		if !time.Now().Before(deadline) {
			return path, Unverifiable("timed out waiting for the roster beacon lock; retry after the active writer finishes", err)
		}
	}
	defer UnlockFile(lock)
	b, err := readBeacon(path)
	if err != nil {
		return path, err
	}
	if b == nil {
		b = Beacon{}
	}
	action, err := fn(b)
	if err != nil {
		return path, err
	}
	switch action {
	case BeaconDelete:
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return path, Unverifiable("cannot remove the roster beacon", err)
		}
	case BeaconWrite:
		out, err := json.MarshalIndent(b, "", "  ")
		if err != nil {
			return path, Unverifiable("cannot encode the roster beacon", err)
		}
		if err := replaceFile(path, ".roster-beacon-*", append(out, '\n')); err != nil {
			return path, Unverifiable("cannot atomically write the roster beacon", err)
		}
	}
	return path, nil
}

// AckRecord is a session's statement of the role and rules it read.
type AckRecord struct {
	TS          string `json:"ts"`
	Role        string `json:"role"`
	Repo        string `json:"repo,omitempty"`
	Restatement string `json:"restatement"`
}

func (r AckRecord) Line() string {
	if r.Repo != "" {
		return "ack " + r.Role + "@" + r.Repo + ": " + r.Restatement
	}
	return "ack " + r.Role + ": " + r.Restatement
}

// LastAckWithin returns the session's newest acknowledgement if it is no older than window.
func LastAckWithin(session string, window time.Duration, now time.Time) (*AckRecord, error) {
	path, err := BeaconPath(session)
	if err != nil {
		return nil, err
	}
	b, err := readBeacon(path)
	if err != nil || len(b["acks"]) == 0 {
		return nil, err
	}
	var acks []AckRecord
	if err := json.Unmarshal(b["acks"], &acks); err != nil {
		return nil, Unverifiable("cannot parse the acks array in the roster beacon at "+path, OldNames(err, "type kit.", "type deskkit."))
	}
	if len(acks) == 0 {
		return nil, nil
	}
	last := acks[len(acks)-1]
	ts, err := time.Parse(time.RFC3339, last.TS)
	if err != nil {
		return nil, Unverifiable("the newest receipt on the beacon at "+path+" has an unparseable ts "+strconv.Quote(last.TS), err)
	}
	if now.Sub(ts) > window {
		return nil, nil
	}
	return &last, nil
}

func AppendAck(session string, rec AckRecord) (path string, err error) {
	rec.TS = or(rec.TS, time.Now().UTC().Format(time.RFC3339))
	return MutateBeacon(session, func(b Beacon) (BeaconAction, error) {
		var acks []AckRecord
		if raw, ok := b["acks"]; ok {
			if err := json.Unmarshal(raw, &acks); err != nil {
				return BeaconKeep, Unverifiable("cannot parse the acks array in the roster beacon", OldNames(err, "type kit.", "type deskkit."))
			}
		}
		b["acks"], err = json.Marshal(append(acks, rec))
		if _, ok := b["session"]; !ok && err == nil {
			b["session"], err = json.Marshal(session)
		}
		return BeaconWrite, err
	})
}
