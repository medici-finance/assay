package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// cmdKeygen generates a fresh RSA keypair for a LOCAL adopter who does not have a
// verifier App key. It writes the PRIVATE key PEM (0600) to --priv — that half is
// the adopter's to guard and is what `deskverdict sign --pem <priv>` reads — and
// emits the PUBLIC key PEM on stdout. The public half carries no secret: the
// adopter stores it in the ASSAY_VERIFIER_PUBKEY repo/Actions variable, which
// `deskverdict verify` reads. No key material is ever committed to the tree.
//
//	deskverdict keygen --priv verifier.pem            # priv -> file, pub PEM -> stdout
//	deskverdict keygen --priv verifier.pem --pub pub.pem
//
// With --b64 the public key is ALSO printed (to stderr) as base64-of-PEM — the
// newline-safe form to paste into an Actions variable.
func cmdKeygen(args []string) int {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	privPath := fs.String("priv", "", "new path for the generated private-key PEM (required, no overwrite)")
	pubPath := fs.String("pub", "", "optional new path for the public-key PEM (also always printed on stdout)")
	bits := fs.Int("bits", 2048, "RSA modulus size in bits")
	b64 := fs.Bool("b64", false, "also print the public key as base64-of-PEM (for "+deskkit.VerifierPubkeyVar+") on stderr")
	if err := fs.Parse(args); err != nil {
		return deskkit.ExitRefused
	}
	if *privPath == "" {
		fmt.Fprintln(stderr, "deskverdict keygen: --priv <path> is required")
		return deskkit.ExitRefused
	}
	if *bits < 2048 {
		fmt.Fprintf(stderr, "deskverdict keygen: --bits %d too small; RSA keys must be at least 2048 bits\n", *bits)
		return deskkit.ExitRefused
	}

	if runtime.GOOS == "windows" {
		_, _ = fmt.Fprintln(stderr, "deskverdict keygen: Windows cannot verify private-key mode 0600. Generate the key on a host with Unix file permissions.")
		return deskkit.ExitRefused
	}

	key, err := rsa.GenerateKey(rand.Reader, *bits)
	if err != nil {
		fmt.Fprintf(stderr, "deskverdict keygen: cannot generate key: %v\n", err)
		return deskkit.ExitUnverifiable
	}

	privPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	pubPEM, err := deskkit.DeriveRSAPublicKeyPEM(privPEM)
	if err != nil {
		fmt.Fprintf(stderr, "deskverdict keygen: %v\n", err)
		return deskkit.ExitUnverifiable
	}

	// Reserve both distinct names before writing either key. The public
	// output is completed first, so a failed public write leaves no secret.
	priv, err := createKeyOutput(expandHome(*privPath), 0o600)
	if err != nil {
		fmt.Fprintf(stderr, "deskverdict keygen: cannot write private key %s: %v\n", *privPath, err)
		return keyOutputExit(err)
	}
	var pub *keyOutput
	if *pubPath != "" {
		pub, err = createKeyOutput(expandHome(*pubPath), 0o644)
		if err == nil {
			err = pub.write(pubPEM)
		}
		if err != nil {
			priv.discard()
			fmt.Fprintf(stderr, "deskverdict keygen: cannot write public key %s: %v\n", *pubPath, err)
			return keyOutputExit(err)
		}
	}
	if err := priv.write(privPEM); err != nil {
		if pub != nil {
			pub.remove()
		}
		_, _ = fmt.Fprintf(stderr, "deskverdict keygen: private key write failed: %v\n", err)
		return deskkit.ExitUnverifiable
	}

	fmt.Fprint(stdout, string(pubPEM))
	fmt.Fprintf(stderr, "deskverdict keygen: wrote private key to %s (keep it local; 0600).\n", *privPath)
	// keygen is role-agnostic (Task 1: the operator decides which role's
	// variable this keypair provisions) — the hint names BOTH variables rather
	// than defaulting to the verifier's, so an issue-loop keygen run is not
	// pointed at the wrong one.
	fmt.Fprintf(stderr, "deskverdict keygen: set the matching role's variable (%s or %s) to the public key above (a PEM string or base64-of-PEM).\n", deskkit.VerifierPubkeyVar, deskkit.IssueLoopPubkeyVar)
	if *b64 {
		fmt.Fprintf(stderr, "<%s or %s>=%s\n", deskkit.VerifierPubkeyVar, deskkit.IssueLoopPubkeyVar, base64.StdEncoding.EncodeToString(pubPEM))
	}
	return deskkit.ExitOK
}

type keyOutput struct {
	file *os.File
	info os.FileInfo
}

func createKeyOutput(path string, mode os.FileMode) (*keyOutput, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	output := &keyOutput{file: f, info: info}
	// A restrictive umask may remove permissions from a public file.
	// The private file must have exactly owner read and write access.
	if !info.Mode().IsRegular() || (mode == 0o600 && info.Mode() != mode) {
		output.discard()
		return nil, fmt.Errorf("unexpected key file mode %s (requested %04o)", info.Mode(), mode)
	}
	return output, nil
}

func (o *keyOutput) write(data []byte) error {
	_, err := o.file.Write(data)
	if err = errors.Join(err, o.file.Close()); err != nil {
		o.remove()
	}
	return err
}

func (o *keyOutput) discard() {
	_ = o.file.Close()
	o.remove()
}

// Roll back only an entry that still names the file we created.
func (o *keyOutput) remove() {
	path := o.file.Name()
	if now, err := os.Lstat(path); err == nil && os.SameFile(o.info, now) {
		_ = os.Remove(path)
	}
}

func keyOutputExit(err error) int {
	if errors.Is(err, os.ErrExist) {
		return deskkit.ExitRefused
	}
	return deskkit.ExitUnverifiable
}
