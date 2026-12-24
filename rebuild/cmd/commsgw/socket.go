package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/comms"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// serveSocket answers this cell's desks, one JSON line each, until ctx ends.
func (g *gateway) serveSocket(ctx context.Context, path string) error {
	if !g.localOnly {
		if err := comms.RemoveStale(path); err != nil {
			return fmt.Errorf("commsgw: cannot reclaim socket %s: %w", path, err)
		}
	}
	ln, err := comms.Listen(path)
	if err != nil {
		return fmt.Errorf("commsgw: cannot bind socket %s: %w", path, err)
	}
	defer context.AfterFunc(ctx, func() { ln.Close() })()
	defer ln.Close()
	for {
		conn, err := ln.Accept()
		if ctx.Err() != nil {
			return nil
		} else if err != nil {
			return err
		}
		go func() {
			defer conn.Close()
			sc := bufio.NewScanner(conn)
			sc.Buffer(make([]byte, 0, 64*1024), comms.MaxEnvelopeBytes+4096)
			if sc.Scan() {
				raw, _ := json.Marshal(g.answer(sc.Bytes()))
				_, _ = conn.Write(append(raw, '\n'))
			}
		}()
	}
}

func (g *gateway) answer(line []byte) (r comms.Response) {
	var req comms.Request
	if err := json.Unmarshal(line, &req); err != nil {
		err = kit.OldNames(err, "struct field Request.", "struct field gwRequest.", "comms.Request", "main.gwRequest")
		r.Error = g.journal(line, refuse("carrier-malformed", "commsgw: undecodable request: %w", err), time.Now().UTC())
		return r
	}
	c, box := caller{cell: g.cell, authenticated: true}, comms.Lane{Cell: req.Cell, Role: req.Role}
	if req.Op == "submit" {
		receipt := g.submit(c, req.Message)
		return comms.Response{Receipt: &receipt}
	}
	var err error
	switch req.Op {
	case "poll":
		if err = g.mailbox(c, box, box.Role != "", "commsgw: poll needs cell and role"); err == nil {
			r.Notices, err = g.queue.Poll(box)
		}
	case "ack":
		if err = g.mailbox(c, box, box.Role != "" && req.ID != "", "commsgw: ack needs cell, role and id"); err == nil {
			err = g.queue.Ack(box, req.ID)
		}
	default:
		err = fmt.Errorf("commsgw: unknown op %q", req.Op)
	}
	if err != nil {
		return comms.Response{Error: err.Error()}
	}
	return r
}

func (g *gateway) submit(c caller, raw []byte) comms.Receipt {
	if g.localOnly {
		if e, err := comms.Parse(raw); err == nil && (e.From.Cell != g.cell || e.To.Cell != g.cell) {
			return g.refuse(raw, refuse("cross-cell-pair", crossPair+": local-only gateway accepts its own cell only"), time.Now().UTC())
		}
	}
	return g.send(c, raw)
}

// mailbox refuses a desk any mailbox but its own cell's.
func (g *gateway) mailbox(c caller, box comms.Lane, complete bool, incomplete string) error {
	if g.localOnly && box.Cell != g.cell {
		return errors.New("commsgw: local-only gateway refuses another cell's mailbox")
	}
	if r := g.authenticate(c); r != nil {
		return r
	}
	if box.Cell == "" || !complete {
		return errors.New(incomplete)
	}
	if c.cell == "" || box.Cell != c.cell {
		return errors.New("commsgw: gateway refuses another cell's mailbox")
	}
	return nil
}
