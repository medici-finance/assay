// fleet-fakes runs a fake GitHub or GitLab and a fake Anthropic API for the test cluster. Never give it a real credential.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
)

const usage = `usage:
  fleet-fakes forge --addr :8081 --dir DIR --token TOKEN [--as gitlab]
  fleet-fakes model --addr :8082 --scripts DIR --key KEY [--latency 0s --overloaded 0 --broken 0]
  fleet-fakes seed  --dir DIR --repo owner/name --from REPO_OR_BUNDLE [--ref HEAD]`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "fleet-fakes:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	fs := flag.NewFlagSet(args[0], flag.ExitOnError)
	switch args[0] {
	case "forge":
		addr := fs.String("addr", ":8081", "listen address")
		dir := fs.String("dir", "", "directory of the bare repositories and the state")
		token := fs.String("token", os.Getenv("FAKE_FORGE_TOKEN"), "accepted token (or FAKE_FORGE_TOKEN)")
		conc := fs.Int("max-concurrent", 16, "requests at once before the secondary rate limit")
		writes := fs.Int("writes-per-hour", 500, "writes in an hour before the secondary rate limit")
		as := fs.String("as", "github", "github or gitlab")
		behind := fs.Duration("behind", time.Second, "how long a merge request takes to hear of a push, only with gitlab")
		_ = fs.Parse(args[1:])
		if *dir == "" {
			return errors.New("--dir is required")
		}
		f, err := fakes.NewForge(*dir, *token)
		if err != nil {
			return err
		}
		f.SetLimits(*conc, *writes)
		if *as == "gitlab" {
			if err := f.AsGitLab(*behind); err != nil {
				return err
			}
		} else if *as != "github" {
			return fmt.Errorf("--as is github or gitlab, not %q", *as)
		}
		return serve(*addr, f)
	case "model":
		m := &fakes.Model{}
		addr := fs.String("addr", ":8082", "listen address")
		fs.StringVar(&m.Scripts, "scripts", "", "directory of job scripts")
		fs.StringVar(&m.Key, "key", os.Getenv("FAKE_MODEL_KEY"), "accepted x-api-key (or FAKE_MODEL_KEY)")
		fs.DurationVar(&m.Latency, "latency", 0, "delay of every call")
		fs.Float64Var(&m.Overloaded, "overloaded", 0, "probability of 529")
		fs.Float64Var(&m.Broken, "broken", 0, "probability of 500")
		_ = fs.Parse(args[1:])
		if m.Key == "" {
			return errors.New("--key is required")
		}
		return serve(*addr, m)
	case "seed":
		dir := fs.String("dir", "", "directory of the bare repositories")
		repo := fs.String("repo", "", "owner/name")
		from := fs.String("from", "", "local repository or bundle")
		ref := fs.String("ref", "HEAD", "what becomes main")
		_ = fs.Parse(args[1:])
		if *dir == "" || *repo == "" || *from == "" {
			return errors.New("--dir, --repo and --from are required")
		}
		made, err := fakes.SeedRepo(*dir, *repo, *from, *ref)
		if err == nil && !made {
			fmt.Println(*repo, "already has a main branch; left alone")
		}
		return err
	}
	return errors.New(usage)
}

func serve(addr string, h http.Handler) error {
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(end)
	}()
	log.Printf("listening on %s", addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
