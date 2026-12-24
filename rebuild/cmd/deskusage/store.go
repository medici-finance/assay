package main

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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/dispatch"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const schema = "usage-v1"

var (
	reItem     = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9-]*/[0-9]{2,}|issue-[1-9][0-9]*)$`)
	countNames = []string{"cost_micros", "input_tokens", "output_tokens", "total_tokens", "wall_seconds"}
)

// count is a reported number. A count nobody reported is a nil *count.
type count struct {
	n         int64
	unchecked bool // the reporter tried to read it and failed
}

func (c *count) MarshalJSON() ([]byte, error) {
	if c.unchecked {
		return []byte(`"could-not-check"`), nil
	}
	return json.Marshal(c.n)
}

func parseCount(s string) (*count, error) {
	if s == "could-not-check" {
		return &count{unchecked: true}, nil
	}
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return nil, kit.Refused("usage count must be a nonnegative integer or could-not-check")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, kit.Refused("usage count exceeds int64")
	}
	return &count{n: n}, nil
}

type record struct {
	Schema       string `json:"schema"`
	TS           string `json:"ts"`
	DispatchRef  string `json:"dispatch_ref"`
	Repo         string `json:"repo"`
	Item         string `json:"item"`
	Tier         string `json:"tier"`
	InputTokens  *count `json:"input_tokens"`
	OutputTokens *count `json:"output_tokens"`
	TotalTokens  *count `json:"total_tokens"`
	CostMicros   *count `json:"cost_micros"`
	WallSeconds  *count `json:"wall_seconds"`
}

func (r *record) count(name string) **count {
	return map[string]**count{"input_tokens": &r.InputTokens, "output_tokens": &r.OutputTokens, "total_tokens": &r.TotalTokens,
		"cost_micros": &r.CostMicros, "wall_seconds": &r.WallSeconds}[name]
}

func (r *record) validate() error {
	t, err := time.Parse(time.RFC3339, r.TS)
	key, _, _ := strings.Cut(r.DispatchRef, "@")
	switch {
	case r.Schema != schema:
		return kit.Refused("unsupported usage schema")
	case err != nil || t.Location() != time.UTC:
		return kit.Refused("usage timestamp must be RFC3339 UTC")
	case !dispatch.ValidRef(key, r.DispatchRef):
		return kit.Refused("invalid usage dispatch_ref")
	case !dispatch.ValidField("repo", r.Repo):
		return kit.Refused("invalid usage repo")
	case len(r.Item) > 256 || !reItem.MatchString(r.Item):
		return kit.Refused("invalid usage item")
	case !slices.Contains(dispatch.Tiers, r.Tier):
		return kit.Refused("invalid usage tier")
	}
	for _, name := range countNames {
		if c := *r.count(name); c != nil && c.unchecked && c.n != 0 {
			return kit.Refused("ambiguous usage count")
		} else if c != nil && c.n < 0 {
			return kit.Refused("invalid measured usage count")
		}
	}
	return nil
}

// UnmarshalJSON accepts exactly the eleven fields, each once.
func (r *record) UnmarshalJSON(b []byte) error {
	fields := map[string]json.RawMessage{}
	dec := json.NewDecoder(bytes.NewReader(b))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errors.New("usage record must be an object")
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := tok.(string)
		if !ok {
			return errors.New("invalid usage key")
		}
		var raw json.RawMessage
		if _, twice := fields[key]; twice {
			return errors.New("duplicate usage field")
		}
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		fields[key] = raw
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("invalid usage record suffix")
	}
	if len(fields) != 11 {
		return errors.New("usage-v1 requires exactly its eleven fields")
	}
	*r = record{}
	for name, p := range map[string]*string{"schema": &r.Schema, "ts": &r.TS, "dispatch_ref": &r.DispatchRef, "repo": &r.Repo, "item": &r.Item, "tier": &r.Tier} {
		raw := fields[name]
		if raw == nil || string(raw) == "null" {
			return fmt.Errorf("missing usage %s", name)
		}
		if err := json.Unmarshal(raw, p); err != nil {
			return err
		}
	}
	for _, name := range countNames {
		s := string(fields[name])
		if s == "" {
			return fmt.Errorf("missing usage %s", name)
		}
		if s == "null" {
			continue
		}
		if s[0] == '"' {
			if err := json.Unmarshal(fields[name], &s); err != nil {
				return err
			}
			if s != "could-not-check" {
				return errors.New("invalid string usage count")
			}
		}
		c, err := parseCount(s)
		if err != nil {
			return err
		}
		*r.count(name) = c
	}
	return r.validate()
}

// storeDir resolves the store before anything is written, links included, and refuses one inside a working tree.
func storeDir() (string, error) {
	raw, env := os.LookupEnv(kit.EnvUsageDir)
	if !env {
		raw = kit.EffectiveConfig().UsageDir
	}
	if raw == "" {
		if env {
			return "", kit.Refused("ASSAY_USAGE_DIR is empty")
		}
		state, err := kit.StateDir()
		if err != nil {
			return "", err
		}
		raw = filepath.Join(state, "usage")
	}
	if !filepath.IsAbs(raw) || strings.ContainsAny(raw, ",;\t\n\r\x00") {
		return "", kit.Refused("ASSAY_USAGE_DIR must be one absolute path")
	}
	missing, there := "", filepath.Clean(raw)
	for {
		_, err := os.Lstat(there)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", kit.Refused("cannot inspect usage directory")
		}
		if filepath.Dir(there) == there {
			return "", kit.Refused("cannot resolve usage directory")
		}
		missing, there = filepath.Join(filepath.Base(there), missing), filepath.Dir(there)
	}
	real, err := filepath.EvalSymlinks(there)
	if err != nil {
		return "", kit.Refused("cannot resolve usage directory symlinks")
	}
	real = filepath.Join(real, missing)
	for dir := real; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return "", kit.Refused("usage store must be outside every git working tree")
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", kit.Refused("cannot inspect git working tree boundary")
		}
		if filepath.Dir(dir) == dir {
			return real, nil
		}
	}
}

func openStore(create bool) (*os.File, error) {
	dir, err := storeDir()
	if err != nil {
		return nil, err
	}
	if create {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(dir, "usage.jsonl")
	if st, err := os.Lstat(path); err == nil && !st.Mode().IsRegular() {
		return nil, kit.Refused("usage store must be a regular, non-symlink file")
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return kit.OpenRegular(path, create)
}

func appendRecord(r *record) error {
	r.Schema, r.TS = schema, time.Now().UTC().Format(time.RFC3339)
	if err := r.validate(); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := openStore(true)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := kit.TryLockExclusive(f); err != nil {
		return fmt.Errorf("usage store lock: %w", err)
	}
	defer kit.UnlockFile(f)
	if err := f.Chmod(0o600); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return err
}

func readRecords() (out []*record, err error) {
	f, err := openStore(false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := kit.TryLockExclusive(f); err != nil {
		return nil, err
	}
	defer kit.UnlockFile(f)
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 64<<10)
	for sc.Scan() {
		r := new(record)
		if err := json.Unmarshal(sc.Bytes(), r); err != nil {
			return nil, fmt.Errorf("usage line %d: %w", len(out)+1, err)
		}
		out = append(out, r)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("usage line %d: %w", len(out)+1, err)
	}
	return out, nil
}
