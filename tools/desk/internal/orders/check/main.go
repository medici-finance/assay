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
// Exit 0: nothing holds it. Exit 5: an order does, and standard output says which. Any other exit: that
// could not be checked, so the caller must not go on.
//
// It reads GITHUB_REPOSITORY, the job's token from ORDERS_TOKEN, and the driver from ASSAY_BLESS_LOGIN.
// The token is sent to this one repository and only read with. The checkout needs its whole history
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
	err := orders.Load(orders.Options{
		Roots:  []deskkit.RootConfig{{Repo: repo, Path: "."}},
		Driver: deskkit.IsBlessAuthorityIDStrict,
		Now:    time.Now(),
		Strict: true,
		Forge: func(r deskkit.ForgeRepo) (orders.Forge, error) {
			f, _, err := deskkit.ReadOnlyForgeForCIToken(r, repo, token)
			return f, err
		},
	}).Hold("", fs.Args()...)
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
