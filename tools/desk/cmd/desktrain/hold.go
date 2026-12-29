package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// held asks the driver's standing orders whether one holds the release, and returns why. It runs the
// program that every workflow asks (internal/orders/check), so there is one reader of the orders, and
// this command never learns from its environment who the driver is. That nothing holds the release has to
// be said as well: a program that ends well and says nothing has read nothing.
func held(program, root, token string) (string, error) {
	release := deskkit.DefaultReleaseHome + ":release"
	c := exec.Command(program, "--root", root, release) //nolint:gosec // the workflow has just built it
	c.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, tokenEnv+"=") }), "ORDERS_TOKEN="+token)
	var out, errs bytes.Buffer
	c.Stdout, c.Stderr = &out, &errs
	err := c.Run()
	if err == nil && strings.TrimSpace(out.String()) == "free: "+release {
		return "", nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == deskkit.ExitRefused && out.Len() > 0 {
		return strings.TrimSpace(out.String()), nil
	}
	if err == nil {
		err = errors.New("the program does not say that nothing holds it")
	}
	return "", fmt.Errorf("the standing orders could not be read (%w): %s%s", err, &out, &errs)
}
