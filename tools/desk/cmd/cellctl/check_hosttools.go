package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// A desk that boots green can still be unable to take any work: the dispatch claim starts only from
// the installed tools directory, whatever DESK_TOOLS_BIN says, and a role worktree needs a git that
// reads an empty entry as a list reset. Both refuse at the first dispatch, long after `check` said
// that all preconditions were met, so they are read here. They warn: the desks still start, and
// everything but dispatch works.

// systemGit is the git the desk tools start, whatever PATH holds.
const systemGit = "/usr/bin/git"

var systemGitRe = regexp.MustCompile(`^git version (\d+)\.(\d+)`)

// systemGitVersion is the `git version` line of systemGit.
func systemGitVersion() (string, error) {
	out, err := exec.Command(systemGit, "version").Output()
	return strings.TrimSpace(string(out)), err
}

func hostToolRows(k *checker, goos string, installed func(string) (string, error), gitVersion func() (string, error)) {
	if goos == "windows" {
		return // the tools directory and git live elsewhere there
	}
	_, err := installed("deskclaim-ref")
	k.okOrWarn(err == nil, "host: dispatch claim tool installed%s", because(err))

	line, err := gitVersion()
	if err != nil {
		k.okOrWarn(false, "host: git 2.46 or later at %s%s", systemGit, because(err))
		return
	}
	m := systemGitRe.FindStringSubmatch(line)
	if m == nil {
		k.cnc("host: the version of %s: it says %q", systemGit, line)
		return
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	k.okOrWarn(major > 2 || major == 2 && minor >= 46, "host: git 2.46 or later at %s (role worktrees need it): %s", systemGit, line)
}

func (k *checker) okOrWarn(ok bool, format string, args ...any) {
	if ok {
		k.chk(true, format, args...)
		return
	}
	k.warn(format+" — no desk can dispatch work without it", args...)
}

func because(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf(": %v", err)
}
