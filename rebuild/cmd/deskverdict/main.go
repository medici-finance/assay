// deskverdict signs verdict payloads with a role's own key, checks signed bodies, and makes keys for both.
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
	"github.com/medici-finance/assay/rebuild/internal/verdictsig"
)

func main() {
	kit.Main(kit.Command{Name: "deskverdict", Usage: usage, NoStartup: true, NoGuard: true, Report: kit.PrintError, Run: run})
}

var verbs = map[string]func(*flag.FlagSet, []string) error{"sign": sign, "verify": verify, "keygen": keygen, "pubkey": pubkey}

func run(args []string) error {
	kit.WarnIfUnpinned(os.Stderr)
	verb := args[0]
	if verbs[verb] == nil {
		return kit.Refusedf("deskverdict: unknown subcommand %q\n\n%s", verb, usage)
	}
	return verbs[verb](flag.NewFlagSet(verb, flag.ContinueOnError), args[1:])
}

// exitMismatch is verify's answer for a signature or a role that does not match.
const exitMismatch = 1

// fail names the verb in front of the message.
func fail(fs *flag.FlagSet, code int, format string, a ...any) error {
	return &kit.DeskError{Code: code, Msg: "deskverdict " + fs.Name() + ": " + fmt.Sprintf(format, a...)}
}

func refuse(fs *flag.FlagSet, format string, a ...any) error {
	return fail(fs, kit.ExitRefused, format, a...)
}

func unable(fs *flag.FlagSet, format string, a ...any) error {
	return fail(fs, kit.ExitUnverifiable, format, a...)
}

func roleFlag(fs *flag.FlagSet, what, note string) *string {
	return fs.String("key", verdictsig.Roles[0].Name,
		what+" role: "+verdictsig.Roles[0].Name+" | "+verdictsig.Roles[1].Name+note)
}

func sign(fs *flag.FlagSet, args []string) error {
	payload := fs.String("payload", "", "path to the verdict payload JSON")
	override := fs.String("pem", "", "path to the signer's private-key PEM (default: the --key role's env override, else <config-home>/<role>-app.pem)")
	key := roleFlag(fs, "signing", " (selects WHICH role's key signs; never changes WHERE a key comes from)")
	bind := bindings(fs)
	if fs.Parse(args) != nil {
		return kit.Exit(kit.ExitRefused)
	}
	fs.Visit(func(f *flag.Flag) {
		if b := bind[f.Name]; b != nil {
			b.passed = true
		}
	})
	if err := bind.parse(); err != nil {
		return refuse(fs, "%v", err)
	}
	if *payload == "" {
		return refuse(fs, "--payload <f.json> is required")
	}
	role, err := verdictsig.FindRole(*key)
	if err != nil {
		return refuse(fs, "unrecognized --key %v", err)
	}
	raw, err := readPayload(fs, *payload)
	if err != nil {
		return err
	}
	canonical, err := verdictsig.Canonical(raw)
	if err != nil {
		return refuse(fs, "%v", err)
	}
	if err := bind.check(raw); err != nil {
		return refuse(fs, "%s: %v — refusing before any key is resolved; nothing signed", *payload, err)
	}
	path, err := keyPath(role, *override)
	if err != nil {
		return unable(fs, "%v", err)
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return unable(fs, "cannot read %s key at %s: %v", role.Name, path, err)
	}
	private, err := verdictsig.PrivateKey(text)
	if err != nil {
		return unable(fs, "%v (%s)", err, path)
	}
	body, err := verdictsig.Body(canonical, private, role.Name)
	if err != nil {
		return unable(fs, "%v", err)
	}
	fmt.Print(body)
	if base, ok := strings.CutSuffix(*payload, ".json"); ok {
		return saveBeside(fs, base+".out", body)
	}
	return nil
}

func saveBeside(fs *flag.FlagSet, out, body string) error {
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return refuse(fs, "cannot create %s exclusively (%v) — the existing entry is untouched; the signed body is on stdout only", out, err)
	}
	_, err = io.WriteString(f, body)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return refuse(fs, "writing %s failed (%v) — it may be incomplete; the signed body is on stdout only", out, err)
	}
	return nil
}

func keyPath(role verdictsig.Role, override string) (string, error) {
	if override != "" {
		return kit.ExpandHome(override), nil
	}
	if v := strings.TrimSpace(os.Getenv(role.PEMEnv)); v != "" {
		return kit.ExpandHome(v), nil
	}
	path, searched, found := kit.FindConfigFile(role.PEMFile)
	if !found {
		return "", fmt.Errorf("cannot find %s — set %s=<file>, or place it in one of: %s",
			role.PEMFile, role.PEMEnv, strings.Join(searched, ", "))
	}
	return kit.ExpandHome(path), nil
}

func verify(fs *flag.FlagSet, args []string) error {
	bodyPath := fs.String("body", "", "path to the signed issue body (markdown)")
	pubPath := fs.String("pubkey", "", "path to a PUBLIC key PEM (local use); overrides the --key role's variable")
	key := roleFlag(fs, "verify", " — refuses a block whose declared role differs, before any signature arithmetic")
	if fs.Parse(args) != nil {
		return kit.Exit(kit.ExitUnverifiable)
	}
	if *bodyPath == "" {
		return unable(fs, "--body <f.md> is required")
	}
	role, err := verdictsig.FindRole(*key)
	if err != nil {
		return unable(fs, "could not check: unrecognized --key %v", err)
	}
	body, err := os.ReadFile(*bodyPath)
	if err != nil {
		return unable(fs, "could not check: cannot read body %s: %v", *bodyPath, err)
	}
	text, source, err := publicKey(role, *pubPath)
	if err != nil {
		return unable(fs, "could not check: %v", err)
	}
	pub, err := verdictsig.PublicKey(text)
	if err != nil {
		return unable(fs, "could not check: %v (from %s)", err, source)
	}
	state, msg := verdictsig.Verify(string(body), pub, role.Name)
	exits := map[verdictsig.State]int{verdictsig.Refused: exitMismatch, verdictsig.CouldNotCheck: kit.ExitUnverifiable}
	return fail(fs, exits[state], "%s", msg)
}

func publicKey(role verdictsig.Role, path string) (text []byte, source string, err error) {
	if path != "" {
		path = kit.ExpandHome(path)
		if text, err = os.ReadFile(path); err != nil {
			err = fmt.Errorf("cannot read pubkey %s: %w", path, err)
		}
		return text, path, err
	}
	if v := os.Getenv(role.PubkeyVar); v != "" {
		text, err = verdictsig.DecodeVar(v)
		return text, "$" + role.PubkeyVar, err
	}
	return nil, "", fmt.Errorf("no %s pubkey configured: pass --pubkey <file> or set %s "+
		"(a PEM string or base64-of-PEM; local adopters self-generate with `deskverdict keygen`)", role.Name, role.PubkeyVar)
}

func keygen(fs *flag.FlagSet, args []string) error {
	privPath := fs.String("priv", "", "path to WRITE the generated private-key PEM (required)")
	pubPath := fs.String("pub", "", "optional path to WRITE the public-key PEM (also always printed on stdout)")
	bits := fs.Int("bits", 2048, "RSA modulus size in bits")
	b64 := fs.Bool("b64", false, "also print the public key as base64-of-PEM (for "+verdictsig.VerifierVar+") on stderr")
	if fs.Parse(args) != nil {
		return kit.Exit(kit.ExitRefused)
	}
	if *privPath == "" {
		return refuse(fs, "--priv <path> is required")
	}
	if *bits < 2048 {
		return refuse(fs, "--bits %d too small; RSA keys must be at least 2048 bits", *bits)
	}
	key, err := rsa.GenerateKey(rand.Reader, *bits)
	if err != nil {
		return unable(fs, "cannot generate key: %v", err)
	}
	private := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(kit.ExpandHome(*privPath), private, 0o600); err != nil {
		return unable(fs, "cannot write private key %s: %v", *privPath, err)
	}
	public, err := verdictsig.PublicPEM(private)
	if err != nil {
		return unable(fs, "%v", err)
	}
	if *pubPath != "" {
		if err := os.WriteFile(kit.ExpandHome(*pubPath), public, 0o644); err != nil {
			return unable(fs, "cannot write public key %s: %v", *pubPath, err)
		}
	}
	fmt.Print(string(public))
	vars := verdictsig.Roles[0].PubkeyVar + " or " + verdictsig.Roles[1].PubkeyVar
	fmt.Fprintf(os.Stderr, "deskverdict keygen: wrote private key to %s (keep it local; 0600).\n", *privPath)
	fmt.Fprintf(os.Stderr, "deskverdict keygen: set the matching role's variable (%s) to the public key above (a PEM string or base64-of-PEM).\n", vars)
	if *b64 {
		fmt.Fprintf(os.Stderr, "<%s>=%s\n", vars, base64.StdEncoding.EncodeToString(public))
	}
	return nil
}

func pubkey(fs *flag.FlagSet, args []string) error {
	override := fs.String("pem", "", "path to the private-key PEM (default: VERIFIER_PEM, else <config-home>/verifier-app.pem)")
	if fs.Parse(args) != nil {
		return kit.Exit(kit.ExitRefused)
	}
	path, err := keyPath(verdictsig.Roles[0], *override)
	if err != nil {
		return unable(fs, "%v", err)
	}
	private, err := os.ReadFile(path)
	if err != nil {
		return unable(fs, "cannot read key at %s: %v", path, err)
	}
	public, err := verdictsig.PublicPEM(private)
	if err != nil {
		return unable(fs, "%v (%s)", err, path)
	}
	fmt.Print(string(public))
	return nil
}
