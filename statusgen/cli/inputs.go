package cli

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/tree"
)

// inputs is what a clean decision gate was judged on, besides the commits, which do not change. The time is
// not in it: the gate only asks whether something is dated later than now, and later that is no more so.
type inputs struct {
	Schema  int           `json:"schema"`
	Version string        `json:"version"`
	Root    string        `json:"root"`
	Repo    string        `json:"repo"` // as the caller gave it; "" = from origin
	Origin  string        `json:"origin"`
	Roster  string        `json:"roster"`
	Clones  []tree.Beside `json:"clones"`
	Boards  []tree.Board  `json:"boards"`
	Reads   []forge.Read  `json:"reads"`
}

const inputsSchema = 1

func (c *Call) startInputs() error {
	switch {
	case c.Inputs == "":
		return errors.New("--inputs needs the name of a file")
	case c.Snapshot != "" || c.Workflow || c.Offline || len(c.PRs) > 0:
		return errors.New("--inputs is for a judgement that reads the forge itself, with the credential of the one who asks, and names no pull request")
	}
	if _, job, _ := c.jobs(); job {
		return errors.New("--inputs is not for the job of a pull request, whose text is judged too")
	}
	// What an earlier judgement left there must not pass for this one.
	if err := os.Remove(c.Inputs); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	c.receipt = &forge.Receipt{}
	return nil
}

func (c *Call) writeInputs(t *tree.Tree) error {
	reads, err := c.receipt.Reads()
	if err != nil {
		return err
	}
	in := inputs{inputsSchema, c.Version, t.Root, c.Repo, t.OriginDigest(), t.Config.Digest(), append([]tree.Beside{}, t.Beheld()...),
		append([]tree.Board{}, t.Boards()...), append([]forge.Read{}, reads...)}
	for _, b := range in.Boards {
		if b.Why != "" {
			return fmt.Errorf("the board beside this one cannot be compared later: %s", b.Why)
		}
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return os.WriteFile(c.Inputs, raw, 0o600)
}

func (c *Call) readInputs() (in inputs, err error) {
	raw, err := os.ReadFile(c.Inputs)
	if err != nil {
		return in, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return in, fmt.Errorf("%s: %w", c.Inputs, err)
	}
	if dec.More() || in.Schema != inputsSchema || in.Root == "" || in.Origin == "" || in.Roster == "" || in.Clones == nil || in.Boards == nil || in.Reads == nil {
		return in, fmt.Errorf("%s does not say what a decision gate was judged on", c.Inputs)
	}
	return in, nil
}

// gateInputs loads no board and judges nothing. What it cannot compare is never the same.
func gateInputs(c *Call) int {
	if c.Snapshot != "" || c.Workflow || len(c.Roots) > 1 || c.Inputs == "" {
		return c.fail("gate-inputs needs --inputs and one --root, and reads the forge itself")
	}
	in, err := c.readInputs()
	if err != nil {
		return c.fail("%v", err)
	}
	root, err := filepath.Abs(c.Roots[0])
	if err != nil {
		return c.fail("%v", err)
	}
	if in.Version != c.Version || in.Root != root || in.Repo != c.Repo {
		return c.fail("%s is of statusgen %s on %s %s, and this is %s on %s %s", c.Inputs, in.Version, in.Root, in.Repo, c.Version, root, c.Repo)
	}
	var changed []string
	differs := func(what string, is bool) {
		if is {
			changed = append(changed, what)
		}
	}
	roster, _ := tree.ReadConfig(nil)
	differs("the roster", roster.Digest() != in.Roster)
	if c.Repo == "" {
		origin, err := tree.OriginNow(c.Ctx, root)
		if err != nil {
			return c.fail("the origin of this repository: %v", err)
		}
		differs("the origin of this repository", origin != in.Origin)
	}
	for _, was := range in.Clones {
		differs("the clone of "+was.Repo, was.Again(c.Ctx, root, roster) != was)
	}
	for _, was := range in.Boards {
		now := tree.BoardAt(was.Dir)
		if now.Why != "" {
			return c.fail("the board beside this one: %s", now.Why)
		}
		differs("the board in "+filepath.Base(was.Dir), now != was)
	}
	answers, unread := forge.Differ(c.Ctx, in.Reads, nil)
	for _, a := range answers {
		differs("what the forge answers to "+a, true)
	}
	switch {
	case len(changed) > 0:
		c.say("CHANGED — %s", strings.Join(changed, "; "))
		return No
	case len(unread) > 0 || c.Ctx.Err() != nil:
		return c.fail("the forge could not be read again: %s", cmp.Or(strings.Join(unread, "; "), "it was stopped"))
	}
	c.say("unchanged: all that the decision was judged on is as it was")
	return Yes
}
