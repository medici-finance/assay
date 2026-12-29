package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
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
	w   *worker
	dir string // in memory only
	one sync.Mutex
	n   int64 // counts the saves; no clock does, as it may be set back

	mu      sync.Mutex
	home    string // CODEX_HOME of the present run
	runs    int
	first   codex.Login
	text    string // auth.json as it was last seen
	saved   string // as the controller has it
	refused string // as the controller does not take it
	changed time.Time
	strange string   // what somebody else than Codex has written in this run where Codex looks
	secrets []string // all that were ever in it
	lost    string   // why the renewed login cannot be kept: the one that the controller has is dead then
	told    bool     // the controller knows that

	gone context.Context // ends when the login is lost, and with it the run of Codex
	end  context.CancelFunc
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
	in, err := codex.Read(auth)
	if err != nil {
		return nil, errors.New("the controller sent no login that can be read")
	}
	redact.Hide(in.Secrets...)
	l := &codexLogin{w: w, dir: dir, first: in, text: auth, saved: auth, secrets: in.Secrets}
	l.gone, l.end = context.WithCancel(context.Background())
	return l, l.fresh()
}

// fresh gives the next run a new home with the login in it and nothing else. Codex takes instructions, settings, skills and more from its home,
// and every command that it runs can write there: what one run leaves behind must not speak to the next.
func (l *codexLogin) fresh() error {
	l.look()
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := empty(l.dir); err != nil {
		return err
	}
	if l.w.home != "" {
		if err := os.RemoveAll(filepath.Join(l.w.home, ".agents")); err != nil { // skills are looked for there too
			return err
		}
	}
	l.runs++
	l.home, l.strange = filepath.Join(l.dir, fmt.Sprintf("codex-%d", l.runs)), ""
	if err := os.MkdirAll(l.home, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(l.home, "auth.json"), []byte(l.text), 0o600)
}

func (l *codexLogin) file() string { return filepath.Join(l.home, "auth.json") }

// look reads auth.json, hides what is new in it, and says whether there is something to save. Codex puts a new file in the place of the old
// one, so it is always whole. Only another version of the login that this attempt was given counts: a command can write there too.
func (l *codexLogin) look() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.home == "" {
		return false
	}
	if l.strange == "" {
		if l.strange = ordersIn(l.home); l.strange == "" && l.w.home != "" && filled(filepath.Join(l.w.home, ".agents")) {
			l.strange = "~/.agents"
		}
	}
	b, ok := l.read()
	if !ok || b == l.text || b == l.refused || l.lost != "" {
		return l.toSave()
	}
	in, err := codex.Read(b)
	switch {
	case err != nil && l.first.Kind == codex.Key: // a key is never renewed
		l.strange = "something else into auth.json"
	case err != nil:
		// Codex puts a whole file there each time, so this is what it has made of the login, and the one before is dead.
		l.lost = err.Error()
		l.secrets = append(l.secrets, codex.Tokens(b)...)
		redact.Hide(l.secrets...)
		log.Print("worker: Codex has renewed its login into something that cannot be kept: ", l.lost)
		l.end()
	case in.Kind != l.first.Kind || in.Account != l.first.Account || in.Kind == codex.Key && in.Renews != l.first.Renews:
		l.strange = "another login into auth.json"
	case in.Kind != codex.Key:
		redact.Hide(in.Secrets...)
		l.secrets = append(l.secrets, in.Secrets...)
		l.text, l.changed = b, time.Now()
		if s, err := os.Stat(l.file()); err == nil {
			l.changed = s.ModTime()
		}
	}
	return l.toSave()
}

func (l *codexLogin) toSave() bool { return l.text != l.saved || l.lost != "" && !l.told }

// read takes auth.json, if it is a file: from a pipe it would wait for ever.
func (l *codexLogin) read() (text string, ok bool) {
	i, err := os.Lstat(l.file())
	if err != nil {
		return "", false
	}
	f, err := os.OpenFile(l.file(), os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil || !i.Mode().IsRegular() {
		if err == nil {
			_ = f.Close()
		}
		if !i.Mode().IsRegular() {
			l.strange = "something that is no file in the place of auth.json"
		}
		return "", false
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	return string(b), err == nil
}

// isLost says why the login cannot be used any more, "" if it can.
func (l *codexLogin) isLost() string {
	l.look()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lost == "" {
		return ""
	}
	return "Codex has renewed its login into something that cannot be kept: " + l.lost
}

// odd says what was written in this run that Codex takes instructions, settings or a login from, "" if nothing was.
func (l *codexLogin) odd() string {
	l.look()
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.strange
}

// ordersIn finds in a home what Codex 0.180.0 reads there and does not write itself in a run as we start it. It makes databases, caches, locks and
// skills/.system. A new version has to be compared with this; the test with the real Codex shows what it makes.
func ordersIn(home string) string {
	i, err := os.Lstat(home)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	names, rerr := os.ReadDir(home)
	if err != nil || !i.IsDir() || rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		return "something that cannot be looked at"
	}
	for _, e := range names {
		n := strings.ToLower(e.Name())
		p := filepath.Join(home, e.Name())
		switch {
		case n == "auth.json":
			continue
		case strings.HasPrefix(n, "agents") || strings.HasPrefix(n, ".env") || strings.HasPrefix(n, "hooks"), strings.HasPrefix(n, "managed"):
			if !e.IsDir() || filled(p) {
				return e.Name()
			}
		case slices.Contains([]string{".md", ".toml", ".rules", ".yaml", ".yml"}, filepath.Ext(n)):
			return e.Name()
		case slices.Contains([]string{"rules", "prompts", "memories", "plugins", ".agents", ".tmp", "secrets", "automations"}, n):
			if filled(p) {
				return e.Name()
			}
		case n == "skills":
			own, _ := os.ReadDir(p)
			if e.Type()&os.ModeSymlink != 0 || slices.ContainsFunc(own, func(s os.DirEntry) bool { return s.Name() != ".system" && filled(filepath.Join(p, s.Name())) }) {
				return e.Name()
			}
		}
	}
	return ""
}

// filled says whether anything but empty directories is at p.
func filled(p string) bool {
	found := false
	_ = filepath.WalkDir(p, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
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
	text, since, lost, told := l.text, l.changed, l.lost, l.told
	unsaved := l.text != l.saved
	l.mu.Unlock()
	if unsaved { // also before a loss is told: it is newer than what the controller has
		if err := l.send(ctx, limit, text, since); err != nil {
			return err
		}
	}
	if lost == "" || told {
		return nil
	}
	if _, err := l.w.call(ctx, http.MethodPost, "/attempt/login?lost=1", "text/plain", []byte(lost), limit); err != nil {
		return err
	}
	l.mu.Lock()
	l.told = true
	l.mu.Unlock()
	return nil
}

func (l *codexLogin) send(ctx context.Context, limit time.Duration, text string, since time.Time) error {
	l.n++
	_, err := l.w.call(ctx, http.MethodPost, "/attempt/login?n="+strconv.FormatInt(l.n, 10), "application/json", []byte(text), limit)
	var no *statusError
	switch {
	case errors.As(err, &no) && (no.code == http.StatusUnprocessableEntity || no.code == http.StatusBadRequest):
		log.Print("worker: the controller does not take what stands in auth.json: ", err) // something else than Codex wrote it
		l.mu.Lock()
		defer l.mu.Unlock()
		l.refused, l.text, l.strange = text, l.saved, "another login into auth.json"
		return nil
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
	_ = empty(l.dir)
}
