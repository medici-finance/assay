package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type checkSpec struct {
	Name               string   `json:"name"`
	Tool               string   `json:"tool"`
	Args               []string `json:"args"`
	InvertExit         bool     `json:"invertExit"`
	RequireFiles       []string `json:"requireFiles"`
	MinFiles           int      `json:"minFiles"`
	RequireOutputMatch string   `json:"requireOutputMatch"`
	output             *regexp.Regexp
}

type checkList struct {
	Version int         `json:"version"`
	Checks  []checkSpec `json:"checks"`
}

func parseChecks(raw []byte) ([]checkSpec, error) {
	var list checkList
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("invalid check list: %w", err)
	}
	if list.Version != 1 {
		return nil, fmt.Errorf("unsupported check list version %d", list.Version)
	}
	if len(list.Checks) == 0 {
		return nil, errors.New("check list contains no checks")
	}
	for i := range list.Checks {
		if err := list.Checks[i].validate(i); err != nil {
			return nil, err
		}
	}
	return list.Checks, nil
}

func (c *checkSpec) validate(i int) (err error) {
	if c.MinFiles == 0 && len(c.RequireFiles) > 0 {
		c.MinFiles = 1
	}
	switch {
	case c.Name == "":
		return fmt.Errorf("check %d has no name", i)
	case c.Tool == "":
		return fmt.Errorf("check %q has no tool", c.Name)
	case len(c.RequireFiles) == 0:
		return fmt.Errorf("check %q declares no requireFiles: a check that cannot say what it examined can pass over an empty tree", c.Name)
	case c.MinFiles < 1:
		return fmt.Errorf("check %q has minFiles %d; must be >= 1", c.Name, c.MinFiles)
	case c.InvertExit && c.RequireOutputMatch != "":
		return fmt.Errorf("check %q sets both invertExit and requireOutputMatch; "+
			"an inverted check passes with EMPTY output, so the match could never hold", c.Name)
	case c.InvertExit:
		return nil
	case c.RequireOutputMatch == "":
		return fmt.Errorf("check %q declares no requireOutputMatch: a zero exit "+
			"alone cannot distinguish 'validated the tree' from 'found nothing to validate'", c.Name)
	}
	if c.output, err = regexp.Compile(c.RequireOutputMatch); err != nil {
		return fmt.Errorf("check %q has an invalid requireOutputMatch %q: %w", c.Name, c.RequireOutputMatch, err)
	}
	return nil
}

func countFiles(path string) (n int, err error) {
	if _, err := os.Stat(path); err != nil {
		return 0, err
	}
	err = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			n++
		}
		return nil
	})
	return n, err
}

var childEnv = strings.Fields("PATH HOME USER LOGNAME SHELL TERM TMPDIR TMP TEMP LANG LANGUAGE TZ SSH_AUTH_SOCK")

func runChecks(checks []checkSpec, dir string) (coverage string, err error) {
	if len(checks) == 0 {
		return "", errors.New("check list ran zero checks")
	}
	var env, each []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); slices.Contains(childEnv, k) || strings.HasPrefix(k, "LC_") {
			env = append(env, kv)
		}
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0")
	total := 0
	for _, c := range checks {
		n, err := c.run(dir, env)
		if err != nil {
			return "", fmt.Errorf("check %q%w", c.Name, err)
		}
		total += n
		each = append(each, fmt.Sprintf("%s: %d file(s)", c.Name, n))
	}
	return fmt.Sprintf("%d check(s), %d file(s) examined [%s]", len(checks), total, strings.Join(each, "; ")), nil
}

// run returns how many files the check had to examine. Its errors continue the check's name.
func (c checkSpec) run(dir string, env []string) (files int, err error) {
	for _, p := range c.RequireFiles {
		n, err := countFiles(filepath.Join(dir, p))
		if err != nil {
			return 0, fmt.Errorf(": required path %q not usable in fetched tree: %w", p, err)
		}
		files += n
	}
	if files < c.MinFiles {
		return 0, fmt.Errorf(": required paths %v hold %d file(s), need at least %d -- "+
			"the check would have reported success having examined nothing", c.RequireFiles, files, c.MinFiles)
	}
	tool, err := exec.LookPath(c.Tool)
	if err != nil {
		return 0, fmt.Errorf(": tool %q not found on PATH (run only tools already on PATH; never execute scripts from the fetched tree)", c.Tool)
	}
	cmd := exec.Command(tool, c.Args...)
	cmd.Dir, cmd.Env = dir, env
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	err = cmd.Run()
	fmt.Fprintf(os.Stderr, "check %q (%s) over %d file(s):\n%s%s", c.Name, strings.Join(append([]string{c.Tool}, c.Args...), " "), files, &out, &errs)
	if !c.InvertExit {
		if err != nil {
			return 0, fmt.Errorf(" failed: %w", err)
		}
		if !c.output.MatchString(out.String() + errs.String()) {
			return 0, fmt.Errorf(" could not be run: tool exited 0 but its output does "+
				"not match requireOutputMatch %q, so nothing establishes that it examined the "+
				"tree rather than finding nothing to examine", c.RequireOutputMatch)
		}
		return files, nil
	}
	code := 0
	if err != nil {
		code = -1
		if exited, ok := err.(*exec.ExitError); ok {
			code = exited.ExitCode()
		}
	}
	switch code {
	case 0:
		return 0, errors.New(" failed: forbidden pattern FOUND in the tree (tool exited 0 under invertExit)")
	case 1:
		return files, nil
	}
	return 0, fmt.Errorf(" could not be run: tool exited %d, which is neither "+
		"'pattern found' (0) nor 'pattern absent' (1) -- the guard malfunctioned "+
		"and its result says nothing about the tree: %w", code, err)
}
