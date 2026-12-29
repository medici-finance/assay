package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bao"
	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/codex"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// poolConfig reads where the logins of Codex are. Only what belongs to Kubernetes or to our own manifests has a default.
func poolConfig() bao.Config {
	return bao.Config{Addr: os.Getenv("CODEX_POOL_ADDR"), CAFile: os.Getenv("CODEX_POOL_CA_FILE"), Role: os.Getenv("CODEX_POOL_ROLE"), Auth: env("CODEX_POOL_AUTH", "kubernetes"),
		Mount: os.Getenv("CODEX_POOL_MOUNT"), Path: os.Getenv("CODEX_POOL_PATH"), TokenFile: env("CODEX_POOL_TOKEN_FILE", "/var/run/secrets/openbao/token")}
}

const codexUsage = `fleet codex add NAME [--replace] < auth.json | add NAME [--replace] --ask=chatgpt|key | renew NAME < auth.json | list | remove NAME | release [--force] NAME`

// codexCommand is `fleet codex ...`. A login comes in on stdin only: an argument could be read by everyone on the machine.
func codexCommand(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	replace := slices.Contains(args, "--replace")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--replace" })
	ask := ""
	args = slices.DeleteFunc(args, func(a string) bool {
		kind, ok := strings.CutPrefix(a, "--ask=")
		if ok {
			ask = kind
		}
		return ok
	})
	if ask != "" && (len(args) != 2 || args[0] != "add" && args[0] != "renew" || ask != codex.ChatGPT && ask != codex.Key) {
		return errors.New(codexUsage)
	}
	force := slices.Contains(args, "--force")
	args = slices.DeleteFunc(args, func(a string) bool { return a == "--force" })
	if len(args) == 1 && args[0] == "list" && !replace && !force {
		b, err := request(ctx, "GET", "/api/codex", nil)
		if err != nil {
			return err
		}
		return codexTable(b, out)
	}
	if len(args) != 2 || replace && args[0] != "add" && args[0] != "renew" || force && args[0] != "release" {
		return errors.New(codexUsage)
	}
	act, name := args[0], args[1]
	body := map[string]any{}
	switch act {
	case "add", "renew":
		if ask != "" { // before anybody signs in
			body["ask"], body["replace"] = ask, replace
			break
		}
		b, err := bodycap.ReadForgeBodyUpTo(in, "the login on stdin", 256<<10)
		if err != nil {
			return err
		}
		l, err := codex.Read(string(b))
		if err != nil {
			return err
		}
		redact.Hide(l.Secrets...)
		body["auth"], body["replace"] = string(b), replace
	case "remove":
	case "release":
		body["force"] = force
	default:
		return errors.New(codexUsage)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if strings.Contains(name, "/") || name == "" || name == "." || name == ".." { // others may be in OpenBao, and can be removed
		return errors.New("a name has up to 40 small letters, digits and dashes")
	}
	if b, err = request(ctx, "POST", "/api/codex/"+url.PathEscape(name)+"/"+act, b); err != nil {
		return err
	}
	if ask != "" {
		_, err := fmt.Fprintf(out, "%s: can be stored\n", name)
		return err
	}
	_, _ = fmt.Fprintf(out, "%s: %s\n\n", name, map[string]string{"add": "stored", "renew": "stored", "remove": "removed", "release": "free"}[act])
	if force {
		_, _ = fmt.Fprintf(out, "OpenBao was not asked. If the last worker had renewed the login and OpenBao does not have that, the login is dead and needs a new one.\n"+
			"The fleet uses it again only when OpenBao answers; until then the list says that it needs a new login.\n\n")
	}
	return codexTable(b, out)
}

// loginStates are the words of the list. The board has the same.
var loginStates = map[string]string{"ok": "free", "used": "in use", "returning": "being given back", "waiting": "waiting for OpenBao", "resting": "resting", "refused": "needs a new login", "elsewhere": "reserved by somebody else"}

func codexTable(b []byte, out io.Writer) error {
	var l struct {
		On     bool
		Note   string
		Logins []struct {
			Name, Kind, State, Note, Key, Work string
			Since                              time.Time
			Until                              *time.Time
			Job                                int64
		}
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return err
	}
	if !l.On {
		_, err := fmt.Fprintln(out, "This fleet does not run Codex. That needs MODEL_LOGIN=codex.")
		return err
	}
	if l.Note != "" {
		_, _ = fmt.Fprintln(out, l.Note)
	}
	if len(l.Logins) == 0 {
		_, err := fmt.Fprintln(out, "The pool is empty.")
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tKIND\tSTATE\tSINCE\tUSED BY\tNOTE")
	const at = "2006-01-02 15:04 UTC"
	for _, e := range l.Logins {
		state := loginStates[e.State]
		if e.State == "resting" && e.Until != nil {
			state += " until " + e.Until.UTC().Format(at)
		}
		by := ""
		if e.Job != 0 {
			by = fmt.Sprintf("%s of %s (job %d)", e.Work, e.Key, e.Job)
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", e.Name, map[string]string{codex.ChatGPT: "ChatGPT", codex.Key: "API key"}[e.Kind], state, e.Since.UTC().Format(at), by, e.Note)
	}
	return w.Flush()
}
