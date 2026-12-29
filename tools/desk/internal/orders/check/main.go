// Command check tells a workflow whether a standing order holds a pull request or the release of its
// repository:
//
//	go build -o "$RUNNER_TEMP/orders-check" ./internal/orders/check
//	"$RUNNER_TEMP/orders-check" --root <checkout of main> owner/repo#N
//	"$RUNNER_TEMP/orders-check" --root <checkout of main> owner/repo:release
//
// (`go run` would turn every exit into 1.) Another repository takes the program as `orders-check` from
// the linux-amd64 desk tools of a release.
//
// Exit 0: nothing holds it. Exit 5: standard output says why it is left to a person: an order holds it, or
// it may be about something that an order holds, or it names an issue or a brief in a way that can't be
// read while an order holds one, or its linked issues can't be read while an order holds an issue. Any
// other exit: that could not be checked, so the caller must not go on.
// While an order holds more than a release, the pull request is read for that, as `deskinbox merge` does.
//
// It reads GITHUB_REPOSITORY, the job's token from ORDERS_TOKEN, and the driver from ASSAY_BLESS_LOGIN.
// The token is sent to this one repository and only read with. The job has to give it `contents: read`,
// `pull-requests: read` and, for the linked issues, `issues: read`. The checkout needs its whole history
// and its origin; the command may start anywhere. It
// lives under internal/ as a main package, so it is tested with the module and is no desk verb.
//
// With exit 0, standard output is the line `free: <item>` for each item. A caller asks for that as well,
// because a program that did nothing also ends without an error.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "checkout of main, with its whole history")
	if fs.Parse(args) != nil || fs.NArg() == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: check --root <checkout> owner/repo#N|owner/repo:release ...")
		return deskkit.ExitUnverifiable
	}
	deskkit.SetToolClass(deskkit.ClassForTool(true))
	repo, token := os.Getenv("GITHUB_REPOSITORY"), os.Getenv("ORDERS_TOKEN")
	if os.Getenv("GITHUB_EVENT_NAME") == "pull_request_target" {
		_, _ = fmt.Fprintln(stderr, "could not check: this job may run for a fork, and the token is not used there")
		return deskkit.ExitUnverifiable
	}
	if _, err := strconv.ParseUint(os.Getenv("GITHUB_RUN_ID"), 10, 64); err != nil || !deskkit.InCI() || repo == "" || token == "" || deskkit.EffectiveConfig().Bless.ID == 0 {
		_, _ = fmt.Fprintln(stderr, "could not check: this runs in a workflow job, with GITHUB_REPOSITORY, ORDERS_TOKEN and ASSAY_BLESS_LOGIN (login:id) set")
		return deskkit.ExitUnverifiable
	}
	for _, item := range fs.Args() {
		if of := item[:max(0, strings.IndexAny(item, "#:"))]; !strings.EqualFold(of, repo) {
			_, _ = fmt.Fprintf(stderr, "could not check: %q is no item of %s, and no other orders are read here\n", item, repo)
			return deskkit.ExitUnverifiable
		}
	}
	// The forge of the repository is read from the origin of the working directory.
	if err := os.Chdir(*root); err != nil {
		_, _ = fmt.Fprintln(stderr, "could not check:", err)
		return deskkit.ExitUnverifiable
	}
	forge := func(r deskkit.ForgeRepo) (deskkit.Forge, error) {
		f, _, err := deskkit.ReadOnlyForgeForCIToken(r, repo, token)
		return f, err
	}
	list := orders.Load(orders.Options{
		Roots:  []deskkit.RootConfig{{Repo: repo, Path: "."}},
		Driver: deskkit.IsBlessAuthorityIDStrict,
		Now:    time.Now(),
		Strict: true,
		Forge:  func(r deskkit.ForgeRepo) (orders.Forge, error) { return forge(r) },
	})
	err := list.Hold("", fs.Args()...)
	owner, name, _ := strings.Cut(repo, "/")
	of := deskkit.ForgeRepo{Owner: owner, Name: name}
	for _, item := range fs.Args() {
		_, number, _ := strings.Cut(item, "#")
		n, _ := strconv.Atoi(number)
		if err != nil || n == 0 {
			continue
		}
		var why []string
		if why, err = list.HoldPull("", of, n, func() (deskkit.Forge, error) { return forge(of) }); len(why) > 0 {
			err = deskkit.Refused(item + " is left to a person: " + strings.Join(why, "; "))
		}
	}
	if err == nil {
		for _, item := range fs.Args() {
			_, _ = fmt.Fprintln(stdout, "free: "+item)
		}
		return deskkit.ExitOK
	}
	_, _ = fmt.Fprintln(stdout, err)
	if deskkit.IsRefused(err) {
		return deskkit.ExitRefused
	}
	return deskkit.ExitUnverifiable
}
