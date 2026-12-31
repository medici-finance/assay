package servetest

import (
	"io"
	"net"
	"sync"
	"testing"
)

// link is the only way the server reaches its database, so a test can take the
// database away and give it back without touching the PostgreSQL it shares.
type link struct {
	ln     net.Listener
	target string
	mu     sync.Mutex
	cut    bool
	open   map[net.Conn]bool
}

// CutDatabase breaks every connection from the server to its database and refuses new
// ones until RestoreDatabase.
func (s *Stack) CutDatabase()     { s.database.set(true) }
func (s *Stack) RestoreDatabase() { s.database.set(false) }

func newLink(t *testing.T, target string) *link {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &link{ln: ln, target: target, open: map[net.Conn]bool{}}
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			go l.carry(in)
		}
	}()
	t.Cleanup(func() { _ = ln.Close(); l.set(true) })
	return l
}

func (l *link) port() uint16 { return uint16(l.ln.Addr().(*net.TCPAddr).Port) }

func (l *link) set(cut bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cut = cut
	if cut {
		for c := range l.open {
			_ = c.Close()
		}
	}
}

func (l *link) hold(c net.Conn) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.cut {
		l.open[c] = true
	}
	return !l.cut
}

func (l *link) carry(in net.Conn) {
	defer func() { _ = in.Close() }()
	out, err := net.Dial("tcp", l.target)
	if err != nil {
		return
	}
	defer func() { _ = out.Close() }()
	if !l.hold(in) || !l.hold(out) {
		return
	}
	done := make(chan bool, 2)
	go func() { _, _ = io.Copy(out, in); done <- true }()
	go func() { _, _ = io.Copy(in, out); done <- true }()
	<-done
	l.mu.Lock()
	delete(l.open, in)
	delete(l.open, out)
	l.mu.Unlock()
}
