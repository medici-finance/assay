package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

const (
	loginLook = 50 * time.Millisecond // between two looks at auth.json, which is a small file in memory
	loginLast = 2 * time.Second       // for the last save of an attempt that has been stopped
)

// loginWait is how long finished work waits for a renewed login to be saved, when OpenBao is away. A variable for the tests.
var loginWait = 10 * time.Minute

// codexLogin is the login of Codex that this attempt has. Codex renews it by itself: it writes a new auth.json, and from then on the old one is
// dead. So a new one is sent to the controller at once. If this worker dies in between, the login is lost.
type codexLogin struct {
	w    *worker
	home string // CODEX_HOME, in memory only
	one  sync.Mutex

	mu      sync.Mutex
	text    string // auth.json as it was last seen
	saved   string // as the controller has it, or as it has refused it
	changed time.Time
	secrets []string // all that were ever in it
}

// newLogin writes the login where Codex looks for it. A login may not touch a disk.
func (w *worker) newLogin(auth string) (*codexLogin, error) {
	dir := w.cfg.LoginDir
	if dir == "" {
		return nil, errors.New("FLEET_LOGIN_DIR is not set, so there is no place for the login of Codex")
	}
	if err := inMemory(dir); err != nil {
		if os.Getenv("FLEET_WORKER_ALLOW_UNSAFE") != "1" {
			return nil, fmt.Errorf("refusing to write a login to %s: %w", dir, err)
		}
		log.Print("worker: UNSAFE: ", err)
	}
	if err := empty(dir); err != nil {
		return nil, err
	}
	l := &codexLogin{w: w, home: filepath.Join(dir, "codex")}
	if err := os.MkdirAll(l.home, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(l.file(), []byte(auth), 0o600); err != nil {
		return nil, err
	}
	if !l.look() {
		return nil, errors.New("the controller sent no login that can be read")
	}
	l.saved = l.text
	return l, nil
}

func (l *codexLogin) file() string { return filepath.Join(l.home, "auth.json") }

// look reads auth.json, hides what is new in it, and says whether there is something to save. Codex puts a new file in the place of the old
// one, so it is always whole.
func (l *codexLogin) look() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b, err := os.ReadFile(l.file())
	if err == nil && string(b) != l.text {
		if in, err := codex.Read(string(b)); err == nil {
			redact.Hide(in.Secrets...)
			l.secrets = append(l.secrets, in.Secrets...)
			l.text, l.changed = string(b), time.Now()
			if s, err := os.Stat(l.file()); err == nil {
				l.changed = s.ModTime()
			}
		}
	}
	return l.text != l.saved
}

// all is every secret that this login has had, for a search in what is to be sent on.
func (l *codexLogin) all() []string {
	if l == nil {
		return nil
	}
	l.look()
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.secrets...)
}

// save sends a renewed login to the controller, once. Nil also means that there is nothing to do.
func (l *codexLogin) save(ctx context.Context, limit time.Duration) error {
	l.one.Lock()
	defer l.one.Unlock()
	if !l.look() {
		return nil
	}
	l.mu.Lock()
	text, since := l.text, l.changed
	l.mu.Unlock()
	_, err := l.w.call(ctx, http.MethodPost, "/attempt/login?n="+strconv.FormatInt(time.Now().UnixNano(), 10), "application/json", []byte(text), limit)
	var no *statusError
	switch {
	case errors.As(err, &no) && (no.code == http.StatusUnprocessableEntity || no.code == http.StatusBadRequest):
		log.Print("worker: the controller does not take what stands in auth.json: ", err) // something else than Codex wrote it
	case err != nil:
		return err
	default:
		log.Printf("worker: a renewed login is saved, %d ms after Codex wrote it", time.Since(since).Milliseconds())
	}
	l.mu.Lock()
	l.saved = text
	l.mu.Unlock()
	return nil
}

// watch saves each renewal as soon as it is there, until ctx ends.
func (l *codexLogin) watch(ctx context.Context) {
	pause := l.w.cfg.Backoff
	for ctx.Err() == nil {
		wait := loginLook
		if err := l.save(ctx, 40*time.Second); err != nil && ctx.Err() == nil {
			log.Print("worker: a renewed login is not saved yet: ", err)
			wait, pause = pause, min(2*pause, 10*time.Second)
		} else {
			pause = l.w.cfg.Backoff
		}
		sleep(ctx, wait)
	}
}

// finish sees to it that nothing is lost when Codex has ended, and forgets the login. After a stop there is only a moment for that.
func (l *codexLogin) finish(life context.Context) {
	if l == nil {
		return
	}
	for end := time.Now().Add(loginWait); life.Err() == nil && l.look() && time.Now().Before(end); sleep(life, l.w.cfg.Backoff) {
		if l.save(life, 40*time.Second) == nil {
			break
		}
	}
	if l.look() {
		last, cancel := context.WithTimeout(context.WithoutCancel(life), loginLast)
		defer cancel()
		if err := l.save(last, loginLast); err != nil {
			log.Print("worker: a renewed login is LOST: ", err)
		}
	}
	_ = os.RemoveAll(l.home)
}
