package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// errIsLink means the payload became a link between the check and the open.
var errIsLink = errors.New("payload path is a link")

// readPayload reads a regular file that nobody but the signer could have put there or can swap while it is read.
func readPayload(fs *flag.FlagSet, path string) ([]byte, error) {
	refused := func(why string) error { return refuse(fs, "refusing payload %s: %s", path, why) }
	unread := func(err error) error { return unable(fs, "cannot read payload %s: %v", path, err) }
	dir, err := openOwnDir(filepath.Dir(path))
	if err != nil {
		return nil, refused(err.Error())
	}
	defer dir.Close()
	before, err := os.Lstat(path)
	if err != nil {
		return nil, unread(err)
	}
	if !before.Mode().IsRegular() {
		return nil, refused(fmt.Sprintf("not a regular file (%s) — links, FIFOs, devices and directories are never read", before.Mode().Type()))
	}
	f, err := openIn(dir, path)
	if errors.Is(err, errIsLink) {
		return nil, refused(fmt.Sprintf("it became a link after it was checked (%v)", err))
	}
	if err != nil {
		return nil, unread(err)
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, unread(err)
	}
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return nil, refused("the opened entry is not the regular file that was checked")
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, unread(err)
	}
	return raw, nil
}

// binding is one thing the caller says the payload must hold.
type binding struct {
	passed bool
	val    string
	at     time.Time
}

type bindingSet map[string]*binding

func bindings(fs *flag.FlagSet) bindingSet {
	set := bindingSet{}
	for name, usage := range map[string]string{
		"expect-sha256": "refuse unless the payload file's bytes have this sha256 (64 hex), the digest the composer printed",
		"expect-repo":   "refuse unless the payload's top-level repo equals this owner/name, from the host's own dispatch record",
		"expect-head":   "refuse unless the payload's top-level head equals this sha, from the host's own dispatch record",
		"not-before":    "refuse unless the payload's top-level ts (RFC3339) is not earlier than this RFC3339 time",
		"not-after":     "refuse unless the payload's top-level ts (RFC3339) is not later than this RFC3339 time",
	} {
		set[name] = &binding{}
		fs.StringVar(&set[name].val, name, "", usage)
	}
	return set
}

func (s bindingSet) parse() error {
	if b := s["expect-sha256"]; b.passed {
		if raw, err := hex.DecodeString(b.val); err != nil || len(raw) != 32 {
			return fmt.Errorf("--expect-sha256 %q is not a 64-hex sha256", b.val)
		}
	}
	for _, name := range []string{"expect-repo", "expect-head"} {
		if b := s[name]; b.passed && b.val == "" {
			return errors.New("--" + name + " was passed empty")
		}
	}
	for _, name := range []string{"not-before", "not-after"} {
		b := s[name]
		if !b.passed {
			continue
		}
		var err error
		if b.at, err = time.Parse(time.RFC3339, b.val); err != nil {
			return fmt.Errorf("--%s %q is not an RFC3339 time", name, b.val)
		}
	}
	return nil
}

func (s bindingSet) check(raw []byte) error {
	if b := s["expect-sha256"]; b.passed {
		if got, want := kit.Sha256Hex(raw), strings.ToLower(b.val); got != want {
			return fmt.Errorf("sha256 %s does not match --expect-sha256 %s", got, want)
		}
	}
	before, after := s["not-before"], s["not-after"]
	timed := before.passed || after.passed
	if !timed && !s["expect-repo"].passed && !s["expect-head"].passed {
		return nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return errors.New("payload is not a JSON object, so its repo/head/ts cannot be checked")
	}
	field := func(key string) (v string, err error) {
		if top[key] == nil {
			return "", fmt.Errorf("payload has no top-level %q", key)
		}
		if err := json.Unmarshal(top[key], &v); err != nil {
			return "", fmt.Errorf("payload's top-level %q is not a string", key)
		}
		return v, nil
	}
	for _, key := range []string{"repo", "head"} {
		want := s["expect-"+key]
		if !want.passed {
			continue
		}
		got, err := field(key)
		if err != nil {
			return err
		}
		if got != want.val {
			return fmt.Errorf("payload %s %q does not match --expect-%s %q", key, got, key, want.val)
		}
	}
	if !timed {
		return nil
	}
	text, err := field("ts")
	if err != nil {
		return err
	}
	ts, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return fmt.Errorf("payload ts %q is not an RFC3339 time", text)
	}
	if before.passed && ts.Before(before.at) {
		return fmt.Errorf("payload ts %s is earlier than --not-before %s", text, before.at.Format(time.RFC3339))
	}
	if after.passed && ts.After(after.at) {
		return fmt.Errorf("payload ts %s is later than --not-after %s", text, after.at.Format(time.RFC3339))
	}
	return nil
}
