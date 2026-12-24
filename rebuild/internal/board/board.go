package board

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// board computes the generated view of a repository whose sources are clean, and says what its next-up list lacks.
func (v *View) board(notices []string) int {
	code, told := 0, false
	v.try("board-view", func() {
		v.applyHolds(false)
		v.applyFindings()
		for _, s := range v.streams {
			s.LastTouch = v.lastTouched("docs/streams/" + filepath.Base(s.Dir))
		}
		stamps := v.criticalStamps()
		stale := v.staleImplemented(v.lastMoves())
		next := v.nextUp()
		more, unclaimed := v.nextUpNotices(next)
		for _, r := range []report{stamps, stale, {N: v.drives().warnings}, more} {
			notices = append(notices, r.N...)
		}
		refusal := ""
		if next.boosted() && v.driveBanner() == "" {
			refusal = "a boosted Next-up pick is shown without the active-drive banner — the drive term must always be displayed decomposed and attributed, never as a merged number (methodology-metrics/45)"
		} else if unclaimed != "" && v.RequireClaims {
			refusal = "claim filtering could not be established and --require-claims is set: " + next.claims.reason
		}
		if refusal != "" {
			rep := v.printNotices(notices)
			told = true
			printProblems([]string{refusal})
			code = v.failed(rep, 1)
			return
		}
		rep := v.printNotices(notices)
		told = true
		if v.Mode == "lint" {
			v.verdict(rep, 0)
			return
		}
		if v.Mode == "record" || v.Mode == "write-and-record" {
			gap("recording status changes")
		}
		text := v.render(next)
		if len(v.unbuilt) > 0 {
			return
		}
		if v.Mode == "check" {
			code = v.compareViews(text)
		} else {
			code = v.writeViews(text)
		}
	})
	if !told {
		v.printNotices(notices)
	}
	return code
}

const (
	statusFile = "STATUS.md"
	viewDir    = "docs/streams/"
)

// views are the register views to keep in step, in the order they are written.
func (v *View) views() [][2]string {
	return slices.DeleteFunc([][2]string{{"INTAKE.md", v.intakeView()}, {"FINDINGS.md", v.findingsView()}}, func(f [2]string) bool { return f[1] == "" })
}

// compareViews reports each generated file that differs from what its sources now give.
func (v *View) compareViews(text string) int {
	drift := 0
	stale := func(prefix, name string) {
		drift++
		fmt.Fprintf(os.Stderr, "%s%s is out of date — run: %s\n", prefix, name, v.regenerate())
	}
	if now, _ := os.ReadFile(v.path(statusFile)); string(now) != text {
		stale("", statusFile)
	}
	for _, f := range v.views() {
		now, err := os.ReadFile(v.path(viewDir + f[0]))
		if err != nil {
			fmt.Fprintf(os.Stderr, "PROBLEM: register view check: cannot read %s: %v\n", f[0], err)
			drift++
			break
		}
		if string(now) != f[1] {
			stale("PROBLEM: ", f[0])
		}
	}
	if drift > 0 {
		fmt.Fprintln(os.Stderr, provenance(drift))
	}
	v.verdict(nil, drift)
	return min(drift, 1)
}

// regenerate is the command that brings the views up to date from where the caller stands.
func (v *View) regenerate() string {
	for _, own := range [][2]string{{"statusgen/main.go", "go run ./statusgen"}, {"main.go", "go run ."}} {
		if info, err := os.Stat(own[0]); err == nil && !info.IsDir() && Version == devVersion {
			return own[1] + " --root " + v.root
		}
	}
	if Version != devVersion {
		return "statusgen --root " + v.root
	}
	return "statusgen --root " + v.root + " (see " + pinSpec + " for how to obtain it)"
}

func (v *View) writeViews(text string) int {
	failed := func(err error) int {
		fmt.Fprintln(os.Stderr, "statusgen:", err)
		return 1
	}
	at := v.path(statusFile)
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		return failed(err)
	}
	fmt.Println("wrote", at)
	for _, f := range v.views() {
		if err := v.replaceView(f[0], []byte(f[1])); err != nil {
			return failed(fmt.Errorf("writing %s: %w", f[0], err))
		}
	}
	fmt.Println("wrote register views (INTAKE.md, FINDINGS.md)")
	return 0
}

// replaceView swaps in a register view whole, going through no symbolic link on the way.
func (v *View) replaceView(name string, body []byte) error {
	dir, err := os.OpenRoot(v.root)
	if err != nil {
		return err
	}
	defer func() { dir.Close() }()
	for part := range strings.SplitSeq(strings.Trim(viewDir, "/"), "/") {
		was, err := dir.Lstat(part)
		if err != nil {
			return err
		}
		if !was.IsDir() {
			return errors.New("output parent must contain only real directories")
		}
		next, err := dir.OpenRoot(part)
		if err != nil {
			return err
		}
		dir.Close()
		dir = next
		if now, err := dir.Stat("."); err != nil || !os.SameFile(was, now) {
			return errors.New("output parent changed while opening")
		}
	}
	mode := os.FileMode(0o644)
	was, err := dir.Lstat(name)
	switch {
	case err == nil && !was.Mode().IsRegular():
		return fmt.Errorf("output %q is not a regular file", v.path(viewDir+name))
	case err == nil:
		mode = was.Mode().Perm()
	case !os.IsNotExist(err):
		return err
	}
	fresh := ".statusgen-" + rand.Text()
	f, err := dir.OpenFile(fresh, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if was != nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		_, err = f.Write(body)
	}
	if err = cmp.Or(err, f.Close()); err == nil {
		err = dir.Rename(fresh, name)
	}
	if err != nil {
		_ = dir.Remove(fresh)
	}
	return err
}
