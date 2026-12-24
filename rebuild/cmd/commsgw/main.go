// commsgw is a cell's message gateway. Desks reach it on a local socket, other cells over mutual TLS; what it admits waits
// in the queue directory for commsloop.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	envEnable = "ASSAY_COMMS_GATEWAY_ENABLE"
	envCell   = "ASSAY_COMMS_CELL"
	envQueue  = "ASSAY_COMMS_QUEUE_DIR"
	envSocket = "ASSAY_COMMS_SOCKET"
	envListen = "ASSAY_COMMS_LISTEN"
	envCert   = "ASSAY_COMMS_TLS_CERT"
	envKey    = "ASSAY_COMMS_TLS_KEY"
	envCA     = "ASSAY_COMMS_CLIENT_CA"
	envTrust  = "ASSAY_COMMS_TRUST_STORE"
)

func main() {
	kit.Main(kit.Command{Name: "commsgw", NoStartup: true, NoGuard: true, Run: run,
		Report: func(w io.Writer, err error) { fmt.Fprintln(w, err) }})
}

// configured refuses to start unless every key is set; a gateway for its own cell alone needs no TLS keys.
func configured() (localOnly bool, err error) {
	local := os.Getenv("ASSAY_COMMS_LOCAL_ONLY")
	if local != "" && local != "1" {
		return false, kit.Refused("commsgw: ASSAY_COMMS_LOCAL_ONLY must be unset or 1")
	}
	required := []string{envEnable, envCell, envQueue, envSocket, envListen, envCert, envKey, envCA, envTrust}
	if local == "1" {
		required = []string{envEnable, envCell, envQueue, envSocket, envTrust}
	}
	var missing []string
	for _, k := range required {
		if strings.TrimSpace(os.Getenv(k)) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return false, kit.Refusedf("commsgw: inert — missing enable key(s) %s (config-off default: every ASSAY_COMMS_* "+
			"key is required, absent is refused, never a partial start)", strings.Join(missing, ", "))
	}
	if v := os.Getenv(envEnable); v != "1" {
		return false, kit.Refusedf("commsgw: inert — %s=%q, want \"1\" (config-off default: an unrecognised enable "+
			"value is refused, never treated as \"enabled because everything else is set\")", envEnable, v)
	}
	return local == "1", nil
}

func run([]string) error {
	signalled, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	localOnly, err := configured()
	if err != nil {
		return err
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	g, err := newGateway(os.Getenv(envCell), os.Getenv(envQueue), os.Getenv(envTrust),
		cmp.Or(os.Getenv("ASSAY_COMMS_REPO"), "medici-finance/assay"))
	if err != nil {
		return err
	}
	g.localOnly = localOnly

	ctx, cancel := context.WithCancel(signalled)
	defer cancel()
	local, peer := make(chan error, 1), make(chan error, 1)
	go func() { local <- g.serveSocket(ctx, os.Getenv(envSocket)) }()
	if !localOnly {
		go func() { peer <- g.servePeers(ctx, os.Getenv(envListen)) }()
	}
	select {
	case <-ctx.Done():
		<-local
		return nil
	case err = <-local:
	case err = <-peer:
		cancel()
		<-local
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
		return kit.Exit(1)
	}
	return nil
}
