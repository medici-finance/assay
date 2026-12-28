package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The install notice tells the operator, once per release, that main pins a release this machine
// does not have, with the command that installs it. deskboot and deskboard say the same, but to
// the agent that ran them. The process that says it here is the one that already supervises each
// desk window for as long as it is open; it reads the pin main had at the desks' last fetch, so
// it needs no network of its own.
var (
	installNoticeEvery = 10 * time.Minute
	installNoticeOS    = runtime.GOOS
	installedRelease   = func(ctx context.Context) (string, error) {
		out, err := exec.CommandContext(ctx, installer, "--version").Output()
		if m := reInstalledRelease.FindSubmatch(out); err == nil && m != nil {
			return string(m[1]), nil
		}
		return "", errors.Join(err, errors.New("the installed deskinstall names no release"))
	}
	showNotice = func(ctx context.Context, title, text string) error {
		// The words are arguments, never part of the script.
		return exec.CommandContext(ctx, "/usr/bin/osascript", "-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run", title, text).Run()
	}
)

// installer is the program the notice asks for, and the one whose release counts as installed.
// It is deskkit.DefaultDeskToolsBin's, written out so that the forge-CLI check can read it.
const installer = "/opt/desk-tools/bin/deskinstall"

var reInstalledRelease = regexp.MustCompile(`releaseTag=(v\S+)`)

// startInstallNotice looks now and then at the pin until stop is called. Anything it cannot read
// means no notice this time; it never stops or delays the desk.
func (c *Cell) startInstallNotice(parent context.Context) (stop func()) {
	if installNoticeOS != "darwin" || c.Repo == "" || c.Root == "" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_ = c.installNotice(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(installNoticeEvery):
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (c *Cell) installNotice(ctx context.Context) error {
	repo, err := gitcore.Open(c.Repo)
	if err != nil {
		return err
	}
	raw, err := repo.FileAt("refs/remotes/origin/main", deskkit.AssayVersionsFile)
	if err != nil {
		return err
	}
	pinned := ""
	for _, component := range []string{"desk-tools", "statusgen", "qualgen"} {
		// Only a repository that pins the whole install is one `deskinstall --pinned` accepts.
		tag, _, found, err := deskkit.ArtifactPinFrom([]byte(raw), deskkit.AssayVersionsFile, component+"-"+runtime.GOOS+"-"+runtime.GOARCH)
		if err != nil || !found || pinned != "" && tag != pinned {
			return err
		}
		pinned = tag
	}
	installed, err := installedRelease(ctx)
	if err != nil {
		return err
	}
	if order, ok := deskkit.CompareReleaseTags(pinned, installed); !ok || order <= 0 {
		return nil
	}
	// One file per release, shared by every desk of every cell: whoever creates it says it.
	told := filepath.Join(c.Root, ".install-notice-"+pinned)
	f, err := os.OpenFile(told, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_ = f.Close()
	command := "sudo " + installer + " --pinned " + deskkit.ShellQuote(strings.TrimSuffix(c.Repo, "/"))
	if err := showNotice(ctx, "Desk tools "+pinned+" can be installed", "In a terminal: "+command); err != nil {
		return errors.Join(err, os.Remove(told)) // nobody was told
	}
	return nil
}
