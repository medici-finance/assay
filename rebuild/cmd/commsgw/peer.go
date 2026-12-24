package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"iter"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/medici-finance/assay/rebuild/internal/comms"
)

// servePeers answers other cells over the A2A protocol. TLS admits only clients whose certificate the client CA signed.
func (g *gateway) servePeers(ctx context.Context, listen string) error {
	conf, err := mutualTLS(os.Getenv(envCert), os.Getenv(envKey), os.Getenv(envCA))
	if err != nil {
		return err
	}
	card := &a2a.AgentCard{
		Name:        "commsgw@" + g.cell,
		Description: "House cell-gateway inbound: deterministic pre-checks + drain consumer. Not a conversational agent.",
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface("https://"+listen+"/invoke", a2a.TransportProtocolJSONRPC),
		},
		DefaultInputModes:  []string{"application/json"},
		DefaultOutputModes: []string{"application/json"},
	}
	mux := http.NewServeMux()
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(peerAgent{g})))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	srv := &http.Server{Addr: listen, Handler: mux, TLSConfig: conf, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("commsgw: cannot bind A2A listen address %s: %w", listen, err)
	}
	defer context.AfterFunc(ctx, func() { srv.Close() })()
	err = srv.Serve(tls.NewListener(ln, conf))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func mutualTLS(cert, key, ca string) (*tls.Config, error) {
	own, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return nil, fmt.Errorf("commsgw: cannot load gateway TLS identity (%s, %s): %w", cert, key, err)
	}
	pem, err := os.ReadFile(ca)
	if err != nil {
		return nil, fmt.Errorf("commsgw: cannot read client CA trust store %s: %w", ca, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("commsgw: client CA trust store %s contains no usable certificates", ca)
	}
	return &tls.Config{Certificates: []tls.Certificate{own}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool,
		MinVersion: tls.VersionTLS12}, nil
}

type peerAgent struct{ *gateway }

func (g peerAgent) Execute(_ context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
	return func(yield func(a2a.Event, error) bool) {
		var r comms.Receipt
		if raw, err := envelopeOf(ec); err != nil {
			r = g.refuse(raw, &refusal{"carrier-malformed", err}, time.Now().UTC())
		} else {
			r = g.send(caller{peer: true, authenticated: true}, raw)
		}
		reply, _ := json.Marshal(struct {
			ID       string `json:"id,omitempty"`
			Accepted bool   `json:"accepted"`
			Detail   string `json:"detail,omitempty"`
		}(r))
		yield(a2a.NewMessage(a2a.MessageRoleAgent, a2a.NewRawPart(reply)), nil)
	}
}

func (peerAgent) Cancel(context.Context, *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
	return func(func(a2a.Event, error) bool) {}
}

// envelopeOf takes the message from the first part, as bytes or as JSON.
func envelopeOf(ec *a2asrv.ExecutorContext) ([]byte, error) {
	if ec == nil || ec.Message == nil || len(ec.Message.Parts) == 0 {
		return nil, fmt.Errorf("commsgw: A2A message carries no parts")
	}
	p := ec.Message.Parts[0]
	if raw := p.Raw(); len(raw) > 0 {
		return raw, nil
	}
	if d := p.Data(); d != nil {
		raw, err := json.Marshal(d)
		if err != nil {
			return nil, fmt.Errorf("commsgw: A2A data part does not re-encode: %w", err)
		}
		return raw, nil
	}
	return nil, fmt.Errorf("commsgw: A2A message's first part carries neither raw nor data content")
}
