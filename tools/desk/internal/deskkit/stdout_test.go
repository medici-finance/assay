package deskkit

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestStdoutOf(t *testing.T) {
	out, err := StdoutOf(exec.Command("sh", "-c", `echo NOTICE: old >&2; echo '{}'; echo more >&2`))
	if err != nil || out != "{}\n" {
		t.Errorf("%q, %v", out, err)
	}
	out, err = StdoutOf(exec.Command("sh", "-c", `echo half; echo why >&2; exit 3`))
	var exit *exec.ExitError
	if out != "half\n" || !errors.As(err, &exit) || exit.ExitCode() != 3 || !strings.Contains(err.Error(), "why\nhalf") {
		t.Errorf("%q, %v", out, err)
	}
}
