package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

const (
	showEvery = 2 * time.Second
	showBurst = 64 << 10 // of new text between two looks; more is left out
)

// show is what the owner sees of the work while it goes on: in the pod's log, and the end of it on the board. It is for reading only;
// nothing is decided by it. Text leaves only after redaction, and only in whole lines, so that no secret is cut in two.
type show struct {
	log    io.Writer
	before func() // runs before anything is redacted: a login may have been renewed

	mu   sync.Mutex
	new  []byte
	cut  bool
	tail []byte
}

func (s *show) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.new = append(s.new, p...)
	if n := len(s.new) - showBurst; n > 0 {
		s.cut = true
		if i := bytes.IndexByte(s.new[n:], '\n'); i >= 0 {
			s.new = append([]byte(nil), s.new[n+i+1:]...)
		} else {
			s.new = nil
		}
	}
	return len(p), nil
}

// say adds a line of the worker's own.
func (s *show) say(format string, a ...any) {
	_, _ = fmt.Fprintf(s, "\n%s  %s\n", time.Now().UTC().Format("15:04:05"), fmt.Sprintf(format, a...))
}

// next returns the end of all that was said, nil if nothing was added. The last call takes an unfinished line too.
func (s *show) next(last bool) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := bytes.LastIndexByte(s.new, '\n') + 1
	if last {
		n = len(s.new)
	}
	if n == 0 {
		return nil
	}
	if s.before != nil {
		s.before()
	}
	text := redact.Bytes(readable(s.new[:n]))
	s.new = append([]byte(nil), s.new[n:]...)
	if s.cut {
		text, s.cut = append([]byte("[more was printed than is shown]\n"), text...), false
	}
	_, _ = s.log.Write(text)
	s.tail = append(s.tail, text...)
	if n := len(s.tail) - api.ShowLimit; n > 0 {
		n += max(bytes.IndexByte(s.tail[n:], '\n'), 0)
		s.tail = append([]byte(nil), s.tail[n:]...)
	}
	return bytes.Clone(s.tail)
}

// readable drops what would steer the terminal of someone who reads the log.
func readable(b []byte) []byte {
	return bytes.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' || r >= 0x7f && r < 0xa0 {
			return -1
		}
		return r
	}, bytes.ToValidUTF8(b, []byte("?")))
}

// showing sends what is new until ctx ends.
func (w *worker) showing(ctx context.Context) {
	for t := time.NewTicker(showEvery); ; {
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
			w.sendShow(ctx, false)
		}
	}
}

// sendShow is allowed to fail: the next one holds the same text.
func (w *worker) sendShow(ctx context.Context, last bool) {
	if text := w.show.next(last); text != nil {
		_, _ = w.call(ctx, http.MethodPost, "/attempt/show", "text/plain", text, 5*time.Second)
	}
}

// claudeShow reads what Claude Code prints with --output-format stream-json and shows it in words.
type claudeShow struct {
	to   *show
	line []byte
}

func (c *claudeShow) Write(p []byte) (int, error) {
	c.line = lines(c.line, p, c.event)
	return len(p), nil
}

// lines calls f with each line that p completes, and returns the start of the next one. rest is what the last call returned.
func lines(rest, p []byte, f func([]byte)) []byte {
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			break
		}
		f(append(rest, p[:i]...))
		rest, p = nil, p[i+1:]
	}
	if len(rest)+len(p) <= captureLimit {
		rest = append(rest, p...)
	}
	return rest
}

func (c *claudeShow) event(line []byte) {
	var e struct {
		Type    string `json:"type"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	var blocks []struct {
		block
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(line, &e) != nil || json.Unmarshal(e.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		switch b.Type {
		case "text":
			c.to.say("Claude: %s", strings.TrimSpace(b.Text))
		case "tool_use":
			c.to.say("%s", b.does())
		case "tool_result":
			var text string
			if json.Unmarshal(b.Content, &text) == nil && text != "" {
				_, _ = fmt.Fprintf(c.to, "%s\n", middleOut([]byte(text), 1500))
			}
		}
	}
}

// does says in one line what a call of a tool does.
func (b block) does() string {
	var in struct {
		Command, Pattern string
		File             string `json:"file_path"`
	}
	_ = json.Unmarshal(b.Input, &in)
	if in.Command != "" {
		return "$ " + in.Command
	}
	return strings.TrimSpace(b.Name + " " + in.File + in.Pattern)
}
