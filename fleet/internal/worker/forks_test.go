//go:build linux

package worker

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
)

// The end of a check ends every process of the pod at once, and not only those that a list of the worker's descendants shows: a program
// that forks as fast as it can is another process each moment, and slips through any list. Here a process stands for it that is in no
// such list at all, as nobody in the pod is its parent.
func TestTheWholePodIsKilled(t *testing.T) {
	if os.Getenv("FLEET_TEST_IMAGE") != "" {
		t.Skip("gets into its own namespaces only")
	}
	c := newController(t, "check")
	const look = `cat /proc/[0-9]*/comm 2>/dev/null | grep -cx stranger`
	c.spec.Checks = []api.Check{ck("before", `touch /mnt/began; for i in $(seq 500); do [ $(`+look+`) = 0 ] || break; sleep .02; done; `+look), ck("after", look, "exit == 1")}
	pod := c.asPID1()
	for range 1000 { // not sooner: the worker also begins with an empty pod
		if _, err := os.Stat(filepath.Join(c.dir, "began")); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	stranger := exec.Command("nsenter", fmt.Sprintf("--pid=/proc/%d/ns/pid_for_children", pod.Process.Pid), "setpriv", "--reuid", "65534", "bash", "-c", `echo -n stranger > /proc/self/comm; while :; do sleep 1; done`)
	if err := stranger.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stranger.Process.Kill(); _ = stranger.Wait() }()
	c.wait(pod, 0)
	var r api.Result
	if err := json.Unmarshal(c.results[0], &r); err != nil || len(r.Rows) != 2 || r.Rows[0].Output != "1\n" || r.Rows[1].Output != "0\n" {
		t.Errorf("%v %+v", err, r)
	}
}

// With the time of the job a model call ends too, before the result is sent: nobody would read the answer, and it would cost all the same.
func TestTheTimeLimitEndsTheModelCall(t *testing.T) {
	c := newController(t, "build")
	c.spec.LimitSecs = 2
	ended, asked := make(chan struct{}), time.Time{}
	c.srv.Config.Handler = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/model/v1/messages":
			_, _ = io.Copy(io.Discard, r.Body) // or the end of the request is not seen
			<-r.Context().Done()
			close(ended)
			return
		case "/attempt/result":
			select {
			case <-ended:
			default:
				if asked.IsZero() {
					asked = time.Now()
				}
				if time.Since(asked) < 5*time.Second {
					rw.WriteHeader(http.StatusBadGateway)
					return
				}
				t.Error("the model call goes on")
			}
		}
		c.ServeHTTP(rw, r)
	})
	if r := c.finish(); r.Detail != "time limit" {
		t.Errorf("%+v", r)
	}
}
